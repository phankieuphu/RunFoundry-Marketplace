package marketplace

// Index mirrors the remote index.json schema (v1).
type Index struct {
	Schema    int          `json:"schema"`
	Workflows []IndexEntry `json:"workflows"`
}

// IndexEntry describes one workflow published in the marketplace index.
type IndexEntry struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Author        string   `json:"author"`
	Version       string   `json:"version"`
	Tags          []string `json:"tags"`
	MinAppVersion string   `json:"minAppVersion"`
	URL           string   `json:"url"`
	SHA256        string   `json:"sha256"`
}

// LockEntry is stored in installed.json (the atomic commit point for installs).
type LockEntry struct {
	Source       string   `json:"source"`
	Version      string   `json:"version"`
	SHA256       string   `json:"sha256"`
	Capabilities []string `json:"capabilities"`
	InstalledAt  string   `json:"installedAt"`
}

// LockFile maps workflow ID -> LockEntry.
type LockFile map[string]LockEntry

// Definition is the decoded workflow YAML document.
type Definition struct {
	Version int    `yaml:"version" json:"version"`
	ID      string `yaml:"id" json:"id"`
	Retries int    `yaml:"retries,omitempty" json:"retries,omitempty"`
	Steps   []Step `yaml:"steps" json:"steps"`
}

// Step is one step inside a workflow YAML file.
type Step struct {
	ID      string   `yaml:"id" json:"id"`
	Provider string  `yaml:"provider,omitempty" json:"provider"`
	Prompt  string   `yaml:"prompt,omitempty" json:"prompt"`
	Timeout string   `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	Needs   []string `yaml:"needs,omitempty" json:"needs"`
	Action  string   `yaml:"action,omitempty" json:"action,omitempty"`
	Repo    string   `yaml:"repo,omitempty" json:"repo,omitempty"`
	Number  int      `yaml:"number,omitempty" json:"number,omitempty"`
	Title   string   `yaml:"title,omitempty" json:"title,omitempty"`
	Body    string   `yaml:"body,omitempty" json:"body,omitempty"`
	Labels  []string `yaml:"labels,omitempty" json:"labels,omitempty"`
	Head    string   `yaml:"head,omitempty" json:"head,omitempty"`
	Base    string   `yaml:"base,omitempty" json:"base,omitempty"`
	Draft   bool     `yaml:"draft,omitempty" json:"draft,omitempty"`
	Reason  string   `yaml:"reason,omitempty" json:"reason,omitempty"`
	Project string   `yaml:"project,omitempty" json:"project,omitempty"`
	Issue   string   `yaml:"issue,omitempty" json:"issue,omitempty"`
	Uses    string   `yaml:"uses,omitempty" json:"uses,omitempty"`
}

type Status string

const (
	StatusAvailable       Status = "available"
	StatusInstalled       Status = "installed"
	StatusUpdateAvailable Status = "update-available"
	StatusConflict        Status = "conflict"
	StatusIncompatible    Status = "incompatible"
	StatusQuarantined     Status = "quarantined"
)

type Origin string

const (
	OriginBundled     Origin = "bundled"
	OriginUser        Origin = "user"
	OriginInstalled   Origin = "installed"
	OriginQuarantined Origin = "quarantined"
)

type AnalyzedProvider struct {
	Name       string `json:"name"`
	Unverified bool   `json:"unverified"`
	Missing    bool   `json:"missing"`
}

type AnalyzedAction struct {
	StepID        string `json:"stepId"`
	Provider      string `json:"provider"`
	Action        string `json:"action"`
	CapabilityKey string `json:"capabilityKey"`
	Label         string `json:"label"`
	Writes        bool   `json:"writes"`
	Target        string `json:"target"`
	LiteralTarget bool   `json:"literalTarget"`
}

type Rejection struct {
	Code    string `json:"code"`
	StepID  string `json:"stepId"`
	Message string `json:"message"`
}

type Capabilities struct {
	Providers         []AnalyzedProvider `json:"providers"`
	ReadsFiles        bool               `json:"readsFiles"`
	ReadsFilesReasons []string           `json:"readsFilesReasons"`
	Reads             []AnalyzedAction   `json:"reads"`
	Writes            []AnalyzedAction   `json:"writes"`
	Warnings          []string           `json:"warnings"`
	Rejections        []Rejection        `json:"rejections"`
	Flat              []string           `json:"flat"`
	Summary           string             `json:"summary"`
}

type QuarantinedEntry struct {
	ID             string `json:"id"`
	Version        string `json:"version"`
	ReasonCode     string `json:"reasonCode"`
	ReasonLabel    string `json:"reasonLabel"`
	Detail         string `json:"detail"`
	SHA256         string `json:"sha256,omitempty"`
	ExpectedSHA256 string `json:"expectedSha256,omitempty"`
	MinAppVersion  string `json:"minAppVersion,omitempty"`
	CanReinstall   bool   `json:"canReinstall"`
}

type PreviousVersion struct {
	Version      string   `json:"version"`
	YAML         string   `json:"yaml"`
	Steps        []Step   `json:"steps"`
	Capabilities []string `json:"capabilities"`
}

// MarketplaceItem is returned in GET /api/marketplace and GET /api/marketplace/{id}.
type MarketplaceItem struct {
	Entry            IndexEntry        `json:"entry"`
	Status           Status            `json:"status"`
	InstalledVersion string            `json:"installedVersion,omitempty"`
	ConflictWith     string            `json:"conflictWith,omitempty"`
	Capabilities     Capabilities      `json:"capabilities"`
	Steps            []Step            `json:"steps"`
	YAML             string            `json:"yaml,omitempty"`
	PreviousVersion  *PreviousVersion  `json:"previousVersion,omitempty"`
	Quarantine       *QuarantinedEntry `json:"quarantine,omitempty"`
}

type MarketplaceListResponse struct {
	AppVersion          string             `json:"appVersion"`
	ConfiguredProviders []string           `json:"configuredProviders"`
	Workflows           []MarketplaceItem  `json:"workflows"`
	Quarantined         []QuarantinedEntry `json:"quarantined"`
}

type CatalogWorkflow struct {
	ID               string   `json:"id"`
	Version          string   `json:"version"`
	Origin           Origin   `json:"origin"`
	Description      string   `json:"description"`
	Steps            []Step   `json:"steps"`
	UsedBy           []string `json:"usedBy,omitempty"`
	UpdateAvailable  string   `json:"updateAvailable,omitempty"`
	QuarantineReason string   `json:"quarantineReason,omitempty"`
}

type RunPreviewRequest struct {
	WorkflowID  string `json:"workflowId"`
	GitHubRepo  string `json:"githubRepo"`
	JiraIssue   string `json:"jiraIssue"`
	Brief       string `json:"brief"`
	AllowWrites bool   `json:"allowWrites"`
}

type RunPreviewResponse struct {
	AllowWrites   bool   `json:"allowWrites"`
	WorkflowID    string `json:"workflowId"`
	Version       string `json:"version"`
	Target        string `json:"target"`
	Action        string `json:"action"`
	Headline      string `json:"headline"`
	RenderedTitle string `json:"renderedTitle"`
	RenderedBody  string `json:"renderedBody"`
	AuditLog      string `json:"auditLog,omitempty"`
}
