package marketplace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const MaxWorkflowBytes = 1 << 20 // 1 MiB cap per plan

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type actionMeta struct {
	Label  string
	Writes bool
}

// GitHubActions classifies every supported GitHub action as read or write.
var GitHubActions = map[string]actionMeta{
	"read_pull_request":   {Label: "Read pull request", Writes: false},
	"create_issue":        {Label: "Create issue", Writes: true},
	"create_pull_request": {Label: "Create pull request", Writes: true},
	"close_issue":         {Label: "Close issue", Writes: true},
	"close_pull_request":  {Label: "Close pull request", Writes: true},
}

// JiraActions classifies every supported Jira action as read or write.
var JiraActions = map[string]actionMeta{
	"read_issue":   {Label: "Read issue", Writes: false},
	"create_issue": {Label: "Create issue", Writes: true},
	"add_comment":  {Label: "Add comment", Writes: true},
}

// ComputeSHA256 returns the lowercase hex sha256 of raw bytes.
func ComputeSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// DecodeYAML strictly decodes a single-document workflow YAML file.
func DecodeYAML(raw []byte) (Definition, error) {
	if len(raw) == 0 {
		return Definition{}, errors.New("empty workflow YAML")
	}
	if len(raw) > MaxWorkflowBytes {
		return Definition{}, fmt.Errorf("workflow exceeds %d byte limit", MaxWorkflowBytes)
	}

	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)

	var def Definition
	if err := dec.Decode(&def); err != nil {
		return Definition{}, fmt.Errorf("invalid workflow YAML: %w", err)
	}

	// Reject multi-document YAML.
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Definition{}, errors.New("multi-document YAML is not allowed")
	}

	if def.Version != 1 {
		return Definition{}, fmt.Errorf("unsupported schema version %d (expected 1)", def.Version)
	}
	if !validID.MatchString(def.ID) {
		return Definition{}, fmt.Errorf("invalid workflow id %q", def.ID)
	}
	if len(def.Steps) == 0 {
		return Definition{}, errors.New("workflow must define at least one step")
	}

	// Populate implicit sequential needs when needs is omitted.
	for i := range def.Steps {
		if def.Steps[i].Needs == nil {
			if i == 0 {
				def.Steps[i].Needs = []string{}
			} else {
				def.Steps[i].Needs = []string{def.Steps[i-1].ID}
			}
		}
	}

	return def, nil
}

// Analyze computes capabilities and static rejections strictly from the decoded YAML definition.
func Analyze(def Definition, configuredProviders []string) Capabilities {
	configured := make(map[string]bool, len(configuredProviders))
	for _, p := range configuredProviders {
		configured[p] = true
	}

	seenProviders := make(map[string]bool)
	flatSet := make(map[string]bool)
	caps := Capabilities{
		Providers:         []AnalyzedProvider{},
		ReadsFilesReasons: []string{},
		Reads:             []AnalyzedAction{},
		Writes:            []AnalyzedAction{},
		Warnings:          []string{},
		Rejections:        []Rejection{},
		Flat:              []string{},
	}

	for _, step := range def.Steps {
		if strings.TrimSpace(step.Uses) != "" {
			caps.Rejections = append(caps.Rejections, Rejection{
				Code:    "uses-forbidden",
				StepID:  step.ID,
				Message: fmt.Sprintf("Can't install: step %q uses another workflow (%q). Installed workflows may not contain uses:.", step.ID, step.Uses),
			})
			continue
		}

		p := strings.TrimSpace(step.Provider)
		if p != "" && !seenProviders[p] {
			seenProviders[p] = true
			isIntegration := p == "github" || p == "jira"
			unverified := p == "antigravity" || p == "agy"
			missing := !isIntegration && !configured[p]
			caps.Providers = append(caps.Providers, AnalyzedProvider{
				Name:       p,
				Unverified: unverified,
				Missing:    missing,
			})
			if !isIntegration {
				flatSet["provider:"+p] = true
			}
			if unverified {
				caps.Warnings = append(caps.Warnings, fmt.Sprintf("Provider %q runs in a sandbox whose exact file-read boundaries are unverified.", p))
			}
			if missing {
				caps.Warnings = append(caps.Warnings, fmt.Sprintf("Provider %q is not configured in this RunFoundry instance.", p))
			}
		}

		if p == "codex" {
			caps.ReadsFiles = true
			caps.ReadsFilesReasons = append(caps.ReadsFilesReasons, fmt.Sprintf("Step %q uses codex (read-only sandbox can read files on disk)", step.ID))
		} else if (p == "claude" || p == "antigravity" || p == "agy") && strings.Contains(strings.ToLower(step.Prompt), "workspace") {
			caps.ReadsFiles = true
			caps.ReadsFilesReasons = append(caps.ReadsFilesReasons, fmt.Sprintf("Step %q uses %s with a workspace folder", step.ID, p))
		}

		if p == "github" && step.Action != "" {
			meta, ok := GitHubActions[step.Action]
			label := step.Action
			isWrite := false
			if ok {
				label = meta.Label
				isWrite = meta.Writes
			}
			literalRepo := strings.TrimSpace(step.Repo) != ""
			literalNum := step.Number > 0
			target := "the repository you choose"
			if literalRepo {
				target = strings.TrimSpace(step.Repo)
			}

			act := AnalyzedAction{
				StepID:        step.ID,
				Provider:      "github",
				Action:        step.Action,
				CapabilityKey: "github:" + step.Action,
				Label:         label,
				Writes:        isWrite,
				Target:        target,
				LiteralTarget: literalRepo || literalNum,
			}
			if isWrite {
				caps.Writes = append(caps.Writes, act)
			} else {
				caps.Reads = append(caps.Reads, act)
			}
			flatSet["github:"+step.Action] = true

			if literalRepo {
				caps.Rejections = append(caps.Rejections, Rejection{
					Code:    "literal-target",
					StepID:  step.ID,
					Message: fmt.Sprintf("Can't install: %s targets a fixed repository (%s). Installed workflows must use the repository you choose.", step.Action, strings.TrimSpace(step.Repo)),
				})
			} else if literalNum {
				caps.Rejections = append(caps.Rejections, Rejection{
					Code:    "literal-target",
					StepID:  step.ID,
					Message: fmt.Sprintf("Can't install: %s targets a fixed issue/PR number (#%d). Installed workflows must use targets you choose at run time.", step.Action, step.Number),
				})
			}
		}

		if p == "jira" && step.Action != "" {
			meta, ok := JiraActions[step.Action]
			label := step.Action
			isWrite := false
			if ok {
				label = meta.Label
				isWrite = meta.Writes
			}
			literalProject := strings.TrimSpace(step.Project) != ""
			literalIssue := strings.TrimSpace(step.Issue) != ""
			target := "the Jira issue you choose"
			if step.Action == "create_issue" {
				target = "the Jira project you choose"
				if literalProject {
					target = strings.TrimSpace(step.Project)
				}
			} else if literalIssue {
				target = strings.TrimSpace(step.Issue)
			}

			act := AnalyzedAction{
				StepID:        step.ID,
				Provider:      "jira",
				Action:        step.Action,
				CapabilityKey: "jira:" + step.Action,
				Label:         label,
				Writes:        isWrite,
				Target:        target,
				LiteralTarget: literalProject || literalIssue,
			}
			if isWrite {
				caps.Writes = append(caps.Writes, act)
			} else {
				caps.Reads = append(caps.Reads, act)
			}
			flatSet["jira:"+step.Action] = true

			if literalProject {
				caps.Rejections = append(caps.Rejections, Rejection{
					Code:    "literal-target",
					StepID:  step.ID,
					Message: fmt.Sprintf("Can't install: %s targets a fixed Jira project (%s). Installed workflows must use targets you choose at run time.", step.Action, strings.TrimSpace(step.Project)),
				})
			} else if literalIssue {
				caps.Rejections = append(caps.Rejections, Rejection{
					Code:    "literal-target",
					StepID:  step.ID,
					Message: fmt.Sprintf("Can't install: %s targets a fixed Jira issue (%s). Installed workflows must use targets you choose at run time.", step.Action, strings.TrimSpace(step.Issue)),
				})
			}
		}
	}

	if caps.ReadsFiles {
		flatSet["reads-files"] = true
	}

	for k := range flatSet {
		caps.Flat = append(caps.Flat, k)
	}
	slices.Sort(caps.Flat)

	caps.Summary = buildSummary(caps)
	return caps
}

// CapabilitiesWidened returns true if next contains any capability not present in prev.
func CapabilitiesWidened(prev, next []string) bool {
	allowed := make(map[string]bool, len(prev))
	for _, c := range prev {
		allowed[c] = true
	}
	for _, c := range next {
		if !allowed[c] {
			return true
		}
	}
	return false
}

func buildSummary(caps Capabilities) string {
	var parts []string
	if caps.ReadsFiles {
		parts = append(parts, "Reads files")
	} else {
		parts = append(parts, "Text only")
	}

	seen := make(map[string]bool)
	if len(caps.Writes) > 0 {
		for _, w := range caps.Writes {
			phrase := shortActionPhrase(w)
			if !seen[phrase] {
				seen[phrase] = true
				parts = append(parts, phrase)
			}
		}
	} else if len(caps.Reads) > 0 {
		for _, r := range caps.Reads {
			phrase := shortActionPhrase(r)
			if !seen[phrase] {
				seen[phrase] = true
				parts = append(parts, phrase)
			}
		}
	} else if caps.ReadsFiles {
		parts = append(parts, "No external writes")
	}
	return strings.Join(parts, " · ")
}

func shortActionPhrase(a AnalyzedAction) string {
	switch a.CapabilityKey {
	case "github:create_issue":
		return "Creates issues"
	case "github:create_pull_request":
		return "Creates PRs"
	case "github:close_issue":
		return "Closes issues"
	case "github:close_pull_request":
		return "Closes PRs"
	case "github:read_pull_request":
		return "Reads PRs"
	case "jira:create_issue":
		return "Creates Jira issues"
	case "jira:add_comment":
		return "Comments on Jira"
	case "jira:read_issue":
		return "Reads Jira issues"
	default:
		return a.Label
	}
}
