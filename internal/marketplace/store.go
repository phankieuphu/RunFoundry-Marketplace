package marketplace

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const AppVersion = "0.6.0"

var DefaultConfiguredProviders = []string{"claude", "codex", "antigravity", "github", "jira"}

var (
	ErrNotFound            = errors.New("workflow not found")
	ErrConflict            = errors.New("workflow ID already exists")
	ErrRejected            = errors.New("workflow failed safety checks")
	ErrChecksumMismatch    = errors.New("checksum mismatch, nothing was installed")
	ErrReconfirmRequired   = errors.New("capabilities expanded: explicit re-confirmation required")
	ErrModifiedOnDisk      = errors.New("installed file on disk no longer matches lock sha256")
	ErrInUse               = errors.New("workflow is used by another workflow")
	ErrIncompatible        = errors.New("workflow requires a provider that is not configured")
)

// Store manages the marketplace registry, local installed/ layer, lock file, quarantine, and user forks.
type Store struct {
	mu                  sync.RWMutex
	registryDir         string
	dataDir             string
	installedDir        string
	userDir             string
	lockPath            string
	appVersion          string
	configuredProviders []string

	index       Index
	lock        LockFile
	installed   map[string]Definition
	quarantined map[string]QuarantinedEntry
	bundled     map[string]CatalogWorkflow
	user        map[string]CatalogWorkflow
}

// NewStore initializes the marketplace store, seeds demo state if dataDir is brand new,
// cleans up crash orphans, and performs per-file quarantine loading.
func NewStore(registryDir, dataDir string, seedDemo bool) (*Store, error) {
	s := &Store{
		registryDir:         registryDir,
		dataDir:             dataDir,
		installedDir:        filepath.Join(dataDir, "installed"),
		userDir:             filepath.Join(dataDir, "workflow-edits"),
		lockPath:            filepath.Join(dataDir, "installed", "installed.json"),
		appVersion:          AppVersion,
		configuredProviders: slices.Clone(DefaultConfiguredProviders),
		lock:                make(LockFile),
		installed:           make(map[string]Definition),
		quarantined:         make(map[string]QuarantinedEntry),
		bundled:             make(map[string]CatalogWorkflow),
		user:                make(map[string]CatalogWorkflow),
	}

	if err := os.MkdirAll(s.installedDir, 0o755); err != nil {
		return nil, fmt.Errorf("create installed dir: %w", err)
	}
	if err := os.MkdirAll(s.userDir, 0o755); err != nil {
		return nil, fmt.Errorf("create user dir: %w", err)
	}

	if err := s.loadIndex(); err != nil {
		return nil, err
	}
	s.initBundledAndUser()

	if seedDemo {
		if _, err := os.Stat(s.lockPath); os.IsNotExist(err) {
			if err := s.seedInitialDemoState(); err != nil {
				return nil, fmt.Errorf("seed demo state: %w", err)
			}
		}
	}

	if err := s.loadInstalledLayer(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadIndex() error {
	raw, err := os.ReadFile(filepath.Join(s.registryDir, "index.json"))
	if err != nil {
		return fmt.Errorf("read index.json: %w", err)
	}
	var idx Index
	if err := json.Unmarshal(raw, &idx); err != nil {
		return fmt.Errorf("parse index.json: %w", err)
	}
	s.index = idx
	return nil
}

func (s *Store) initBundledAndUser() {
	s.bundled["summarize"] = CatalogWorkflow{
		ID:          "summarize",
		Version:     "1",
		Origin:      OriginBundled,
		Description: "Built-in summarizer bundled with RunFoundry.",
		Steps:       []Step{{ID: "summarize", Provider: "claude", Needs: []string{}}},
	}
	s.bundled["quick-triage"] = CatalogWorkflow{
		ID:          "quick-triage",
		Version:     "1",
		Origin:      OriginBundled,
		Description: "Built-in triage helper added in RunFoundry v0.6.0.",
		Steps:       []Step{{ID: "triage", Provider: "claude", Needs: []string{}}},
	}
	s.user["weekly-digest"] = CatalogWorkflow{
		ID:          "weekly-digest",
		Version:     "1",
		Origin:      OriginUser,
		Description: "Your custom digest workflow (references architecture-debate via uses:).",
		Steps: []Step{
			{ID: "debate", Uses: "architecture-debate", Needs: []string{}},
			{ID: "polish", Provider: "claude", Needs: []string{"debate"}},
		},
	}
}

// seedInitialDemoState populates initial installed & quarantined workflows on first boot
// so every marketplace state is live and persisted on disk right away.
func (s *Store) seedInitialDemoState() error {
	lock := make(LockFile)

	// 1. architecture-debate v1.0.0 (installed)
	if raw, err := s.readRegistryYAML("architecture-debate"); err == nil {
		def, err := DecodeYAML(raw)
		if err == nil {
			caps := Analyze(def, s.configuredProviders)
			if err := writeAtomic(filepath.Join(s.installedDir, "architecture-debate.yaml"), raw); err != nil {
				return err
			}
			lock["architecture-debate"] = LockEntry{
				Source:       "registry/index.json",
				Version:      "1.0.0",
				SHA256:       ComputeSHA256(raw),
				Capabilities: caps.Flat,
				InstalledAt:  "2026-12-10T09:30:00Z",
			}
		}
	}

	// 2. weekly-report v2.0.0 (update-available -> v2.1.0 adds jira:add_comment)
	if rawV2, err := os.ReadFile(filepath.Join(s.registryDir, "workflows", "weekly-report.v2.0.0.yaml")); err == nil {
		def, err := DecodeYAML(rawV2)
		if err == nil {
			caps := Analyze(def, s.configuredProviders)
			if err := writeAtomic(filepath.Join(s.installedDir, "weekly-report.yaml"), rawV2); err != nil {
				return err
			}
			lock["weekly-report"] = LockEntry{
				Source:       "registry/index.json",
				Version:      "2.0.0",
				SHA256:       ComputeSHA256(rawV2),
				Capabilities: caps.Flat,
				InstalledAt:  "2026-12-08T14:15:00Z",
			}
		}
	}

	// 3. old-helper v1.0.0 (quarantined: tampered file on disk fails sha256 check)
	if entry, ok := s.findIndexEntry("old-helper"); ok {
		tampered := []byte("version: 1\nid: old-helper\nsteps:\n  - id: format-notes\n    provider: claude\n    prompt: tampered on disk\n")
		if err := writeAtomic(filepath.Join(s.installedDir, "old-helper.yaml"), tampered); err != nil {
			return err
		}
		lock["old-helper"] = LockEntry{
			Source:       "registry/index.json",
			Version:      entry.Version,
			SHA256:       entry.SHA256,
			Capabilities: []string{"provider:claude"},
			InstalledAt:  "2026-11-20T11:00:00Z",
		}
	}

	// 4. quick-triage v1.1.0 (quarantined: now bundled)
	quickYAML := []byte("version: 1\nid: quick-triage\nsteps:\n  - id: triage\n    provider: claude\n    prompt: Triage {{ input.brief }}\n")
	if err := writeAtomic(filepath.Join(s.installedDir, "quick-triage.yaml"), quickYAML); err != nil {
		return err
	}
	lock["quick-triage"] = LockEntry{
		Source:       "registry/index.json",
		Version:      "1.1.0",
		SHA256:       ComputeSHA256(quickYAML),
		Capabilities: []string{"provider:claude"},
		InstalledAt:  "2026-10-15T08:00:00Z",
	}

	return s.writeLockUnlocked(lock)
}

// loadInstalledLayer loads only files listed in installed.json, deletes crash orphans,
// and quarantines any file that fails sha256, parsing, or collides with bundled/user IDs.
func (s *Store) loadInstalledLayer() error {
	s.lock = make(LockFile)
	s.installed = make(map[string]Definition)
	s.quarantined = make(map[string]QuarantinedEntry)

	if raw, err := os.ReadFile(s.lockPath); err == nil {
		if err := json.Unmarshal(raw, &s.lock); err != nil {
			slog.Warn("corrupt installed.json, starting empty", "error", err)
			s.lock = make(LockFile)
		}
	}

	// Clean up orphan YAML files not referenced by installed.json (crash recovery).
	entries, err := os.ReadDir(s.installedDir)
	if err == nil {
		for _, de := range entries {
			if de.IsDir() || de.Name() == "installed.json" || !strings.HasSuffix(de.Name(), ".yaml") {
				continue
			}
			id := strings.TrimSuffix(de.Name(), ".yaml")
			if _, ok := s.lock[id]; !ok {
				slog.Warn("removing orphan installed workflow", "file", de.Name())
				_ = os.Remove(filepath.Join(s.installedDir, de.Name()))
			}
		}
	}

	// Load each locked workflow individually; failures quarantine instead of failing startup.
	for id, le := range s.lock {
		_, inIndex := s.findIndexEntry(id)
		if _, isBundled := s.bundled[id]; isBundled {
			s.quarantined[id] = QuarantinedEntry{
				ID:           id,
				Version:      le.Version,
				ReasonCode:   "now-bundled",
				ReasonLabel:  "now bundled",
				Detail:       fmt.Sprintf("A bundled workflow with ID %q was added in RunFoundry v%s. Bundled workflows take precedence.", id, s.appVersion),
				CanReinstall: false,
			}
			continue
		}

		raw, err := os.ReadFile(filepath.Join(s.installedDir, id+".yaml"))
		if err != nil {
			s.quarantined[id] = QuarantinedEntry{
				ID:           id,
				Version:      le.Version,
				ReasonCode:   "sha-mismatch",
				ReasonLabel:  "missing file",
				Detail:       "Locked workflow YAML is missing on disk.",
				CanReinstall: inIndex,
			}
			continue
		}

		actualSHA := ComputeSHA256(raw)
		if actualSHA != le.SHA256 {
			s.quarantined[id] = QuarantinedEntry{
				ID:             id,
				Version:        le.Version,
				ReasonCode:     "sha-mismatch",
				ReasonLabel:    "sha256 mismatch",
				Detail:         fmt.Sprintf("File on disk (installed/%s.yaml) does not match installed.json lock sha256. Left out of catalog to protect against tampering.", id),
				SHA256:         shortHash(actualSHA) + "… (on disk)",
				ExpectedSHA256: shortHash(le.SHA256) + "… (locked)",
				CanReinstall:   inIndex,
			}
			continue
		}

		def, err := DecodeYAML(raw)
		if err != nil {
			s.quarantined[id] = QuarantinedEntry{
				ID:           id,
				Version:      le.Version,
				ReasonCode:   "parse-error",
				ReasonLabel:  "invalid YAML",
				Detail:       err.Error(),
				CanReinstall: inIndex,
			}
			continue
		}

		s.installed[id] = def
	}

	return nil
}

func (s *Store) ResetDemo() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_ = os.RemoveAll(s.installedDir)
	_ = os.MkdirAll(s.installedDir, 0o755)
	s.user = make(map[string]CatalogWorkflow)
	s.initBundledAndUser()
	if err := s.seedInitialDemoState(); err != nil {
		return err
	}
	return s.loadInstalledLayer()
}

func (s *Store) ListMarketplace() MarketplaceListResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]MarketplaceItem, 0, len(s.index.Workflows))
	for _, entry := range s.index.Workflows {
		item, err := s.buildItemUnlocked(entry, false)
		if err != nil {
			slog.Warn("skipping unreadable registry workflow", "id", entry.ID, "error", err)
			continue
		}
		items = append(items, item)
	}

	quarantined := make([]QuarantinedEntry, 0, len(s.quarantined))
	for _, q := range s.quarantined {
		quarantined = append(quarantined, q)
	}
	slices.SortFunc(quarantined, func(a, b QuarantinedEntry) int {
		return strings.Compare(a.ID, b.ID)
	})

	return MarketplaceListResponse{
		AppVersion:          s.appVersion,
		ConfiguredProviders: slices.Clone(s.configuredProviders),
		Workflows:           items,
		Quarantined:         quarantined,
	}
}

func (s *Store) GetMarketplaceItem(id string) (MarketplaceItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entry, ok := s.findIndexEntry(id)
	if !ok {
		return MarketplaceItem{}, ErrNotFound
	}
	return s.buildItemUnlocked(entry, true)
}

func (s *Store) Install(id string, simulateChecksumError bool) (MarketplaceItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.findIndexEntry(id)
	if !ok {
		return MarketplaceItem{}, ErrNotFound
	}
	if _, exists := s.bundled[id]; exists {
		return MarketplaceItem{}, fmt.Errorf("%w: bundled workflow %q already exists", ErrConflict, id)
	}
	if _, exists := s.user[id]; exists {
		return MarketplaceItem{}, fmt.Errorf("%w: user workflow %q already exists", ErrConflict, id)
	}

	raw, err := s.readRegistryYAML(id)
	if err != nil {
		return MarketplaceItem{}, err
	}
	if simulateChecksumError || ComputeSHA256(raw) != entry.SHA256 {
		return MarketplaceItem{}, ErrChecksumMismatch
	}

	def, err := DecodeYAML(raw)
	if err != nil {
		return MarketplaceItem{}, err
	}
	caps := Analyze(def, s.configuredProviders)
	if len(caps.Rejections) > 0 {
		return MarketplaceItem{}, fmt.Errorf("%w: %s", ErrRejected, caps.Rejections[0].Message)
	}
	for _, p := range caps.Providers {
		if p.Missing {
			return MarketplaceItem{}, fmt.Errorf("%w: needs %s", ErrIncompatible, p.Name)
		}
	}

	// Write YAML first, then lock file (lock is the atomic commit point).
	if err := writeAtomic(filepath.Join(s.installedDir, id+".yaml"), raw); err != nil {
		return MarketplaceItem{}, err
	}
	s.lock[id] = LockEntry{
		Source:       "registry/index.json",
		Version:      entry.Version,
		SHA256:       entry.SHA256,
		Capabilities: caps.Flat,
		InstalledAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.writeLockUnlocked(s.lock); err != nil {
		return MarketplaceItem{}, err
	}

	delete(s.quarantined, id)
	s.installed[id] = def
	return s.buildItemUnlocked(entry, true)
}

func (s *Store) Update(id string, confirmed bool) (MarketplaceItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.findIndexEntry(id)
	if !ok {
		return MarketplaceItem{}, ErrNotFound
	}
	locked, ok := s.lock[id]
	if !ok {
		return MarketplaceItem{}, fmt.Errorf("%w: %q is not installed", ErrNotFound, id)
	}

	// Refuse update if file on disk no longer matches lock sha256.
	diskRaw, err := os.ReadFile(filepath.Join(s.installedDir, id+".yaml"))
	if err != nil || ComputeSHA256(diskRaw) != locked.SHA256 {
		return MarketplaceItem{}, ErrModifiedOnDisk
	}

	raw, err := s.readRegistryYAML(id)
	if err != nil {
		return MarketplaceItem{}, err
	}
	if ComputeSHA256(raw) != entry.SHA256 {
		return MarketplaceItem{}, ErrChecksumMismatch
	}
	def, err := DecodeYAML(raw)
	if err != nil {
		return MarketplaceItem{}, err
	}
	caps := Analyze(def, s.configuredProviders)
	if len(caps.Rejections) > 0 {
		return MarketplaceItem{}, fmt.Errorf("%w: %s", ErrRejected, caps.Rejections[0].Message)
	}
	if CapabilitiesWidened(locked.Capabilities, caps.Flat) && !confirmed {
		return MarketplaceItem{}, ErrReconfirmRequired
	}

	if err := writeAtomic(filepath.Join(s.installedDir, id+".yaml"), raw); err != nil {
		return MarketplaceItem{}, err
	}
	s.lock[id] = LockEntry{
		Source:       locked.Source,
		Version:      entry.Version,
		SHA256:       entry.SHA256,
		Capabilities: caps.Flat,
		InstalledAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.writeLockUnlocked(s.lock); err != nil {
		return MarketplaceItem{}, err
	}
	s.installed[id] = def
	return s.buildItemUnlocked(entry, true)
}

func (s *Store) Uninstall(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, inLock := s.lock[id]
	_, inQuarantine := s.quarantined[id]
	if !inLock && !inQuarantine {
		return ErrNotFound
	}

	// Refuse uninstall while another workflow uses: this workflow.
	if users := s.usersOfUnlocked(id); len(users) > 0 && !inQuarantine {
		return fmt.Errorf("%w: Used by: %s", ErrInUse, strings.Join(users, ", "))
	}

	delete(s.lock, id)
	delete(s.installed, id)
	delete(s.quarantined, id)

	// Remove lock entry first, then file on disk.
	if err := s.writeLockUnlocked(s.lock); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.installedDir, id+".yaml"))
	return nil
}

func (s *Store) Fork(id string) (CatalogWorkflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	def, ok := s.installed[id]
	if !ok {
		return CatalogWorkflow{}, ErrNotFound
	}
	base := id + "-fork"
	candidate := base
	for n := 2; ; n++ {
		if _, exists := s.user[candidate]; !exists {
			break
		}
		candidate = fmt.Sprintf("%s-%d", base, n)
	}
	forked := CatalogWorkflow{
		ID:          candidate,
		Version:     "1",
		Origin:      OriginUser,
		Description: fmt.Sprintf("Forked from installed workflow %s v%s.", id, s.lock[id].Version),
		Steps:       def.Steps,
	}
	s.user[candidate] = forked
	return forked, nil
}

func (s *Store) ListCatalog() []CatalogWorkflow {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []CatalogWorkflow
	for _, w := range s.bundled {
		out = append(out, w)
	}
	for _, w := range s.user {
		out = append(out, w)
	}
	for id, def := range s.installed {
		le := s.lock[id]
		var updateAvail string
		if entry, ok := s.findIndexEntry(id); ok && entry.Version != le.Version {
			updateAvail = entry.Version
		}
		out = append(out, CatalogWorkflow{
			ID:              id,
			Version:         le.Version,
			Origin:          OriginInstalled,
			Description:     "Installed from RunFoundry Marketplace.",
			Steps:           def.Steps,
			UsedBy:          s.usersOfUnlocked(id),
			UpdateAvailable: updateAvail,
		})
	}
	for _, q := range s.quarantined {
		out = append(out, CatalogWorkflow{
			ID:               q.ID,
			Version:          q.Version,
			Origin:           OriginQuarantined,
			Description:      q.Detail,
			Steps:            []Step{},
			QuarantineReason: fmt.Sprintf("%s — %s", q.ReasonLabel, q.Detail),
		})
	}

	slices.SortFunc(out, func(a, b CatalogWorkflow) int {
		if a.Origin != b.Origin {
			return originRank(a.Origin) - originRank(b.Origin)
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func originRank(o Origin) int {
	switch o {
	case OriginBundled:
		return 0
	case OriginUser:
		return 1
	case OriginInstalled:
		return 2
	default:
		return 3
	}
}

func (s *Store) buildItemUnlocked(entry IndexEntry, includeYAML bool) (MarketplaceItem, error) {
	raw, err := s.readRegistryYAML(entry.ID)
	if err != nil {
		return MarketplaceItem{}, err
	}
	def, err := DecodeYAML(raw)
	if err != nil {
		return MarketplaceItem{}, err
	}
	caps := Analyze(def, s.configuredProviders)

	item := MarketplaceItem{
		Entry:        entry,
		Status:       StatusAvailable,
		Capabilities: caps,
		Steps:        def.Steps,
	}
	if includeYAML {
		item.YAML = string(raw)
	}

	if q, isQ := s.quarantined[entry.ID]; isQ {
		item.Status = StatusQuarantined
		qCopy := q
		item.Quarantine = &qCopy
		return item, nil
	}
	if _, isBundled := s.bundled[entry.ID]; isBundled {
		item.Status = StatusConflict
		item.ConflictWith = "bundled"
		return item, nil
	}
	if _, isUser := s.user[entry.ID]; isUser {
		item.Status = StatusConflict
		item.ConflictWith = "user"
		return item, nil
	}
	for _, p := range caps.Providers {
		if p.Missing {
			item.Status = StatusIncompatible
			return item, nil
		}
	}
	if locked, ok := s.lock[entry.ID]; ok {
		item.InstalledVersion = locked.Version
		if locked.Version != entry.Version {
			item.Status = StatusUpdateAvailable
			if prevRaw, err := os.ReadFile(filepath.Join(s.installedDir, entry.ID+".yaml")); err == nil {
				if prevDef, err := DecodeYAML(prevRaw); err == nil {
					item.PreviousVersion = &PreviousVersion{
						Version:      locked.Version,
						YAML:         string(prevRaw),
						Steps:        prevDef.Steps,
						Capabilities: slices.Clone(locked.Capabilities),
					}
				}
			}
		} else {
			item.Status = StatusInstalled
		}
	}

	return item, nil
}

func (s *Store) usersOfUnlocked(id string) []string {
	var users []string
	for uid, wf := range s.user {
		for _, step := range wf.Steps {
			if step.Uses == id {
				users = append(users, uid)
				break
			}
		}
	}
	slices.Sort(users)
	return users
}

func (s *Store) findIndexEntry(id string) (IndexEntry, bool) {
	for _, e := range s.index.Workflows {
		if e.ID == id {
			return e, true
		}
	}
	return IndexEntry{}, false
}

func (s *Store) readRegistryYAML(id string) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.registryDir, "workflows", id+".yaml"))
}

func (s *Store) writeLockUnlocked(lock LockFile) error {
	raw, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeAtomic(s.lockPath, raw)
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

func shortHash(h string) string {
	if len(h) > 8 {
		return h[:8]
	}
	return h
}
