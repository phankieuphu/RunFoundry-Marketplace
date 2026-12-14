package marketplace

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
)

// Handler exposes the Marketplace REST API and static registry endpoints.
type Handler struct {
	store       *Store
	registryDir string
}

func NewHandler(store *Store, registryDir string) *Handler {
	return &Handler{store: store, registryDir: registryDir}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/marketplace", h.handleListMarketplace)
	mux.HandleFunc("GET /api/marketplace/{id}", h.handleGetMarketplace)
	mux.HandleFunc("POST /api/marketplace/{id}/install", h.handleInstall)
	mux.HandleFunc("POST /api/marketplace/{id}/update", h.handleUpdate)
	mux.HandleFunc("DELETE /api/marketplace/{id}", h.handleUninstall)
	mux.HandleFunc("POST /api/marketplace/{id}/fork", h.handleFork)
	mux.HandleFunc("POST /api/marketplace/reset", h.handleReset)
	mux.HandleFunc("GET /api/catalog", h.handleListCatalog)
	mux.HandleFunc("POST /api/runs/preview", h.handleRunPreview)

	// Static registry endpoints so RunFoundry can also consume this server directly.
	mux.HandleFunc("GET /index.json", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(h.registryDir, "index.json"))
	})
	mux.Handle("GET /workflows/", http.StripPrefix("/workflows/", http.FileServer(http.Dir(filepath.Join(h.registryDir, "workflows")))))
}

func (h *Handler) handleListMarketplace(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.store.ListMarketplace())
}

func (h *Handler) handleGetMarketplace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, err := h.store.GetMarketplaceItem(id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleInstall(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		SimulateChecksumError bool `json:"simulateChecksumError"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	item, err := h.store.Install(id, req.SimulateChecksumError)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Confirmed bool `json:"confirmed"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	item, err := h.store.Update(id, req.Confirmed)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleUninstall(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.store.Uninstall(id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "uninstalled", "id": id})
}

func (h *Handler) handleFork(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	forked, err := h.store.Fork(id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, forked)
}

func (h *Handler) handleReset(w http.ResponseWriter, _ *http.Request) {
	if err := h.store.ResetDemo(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, h.store.ListMarketplace())
}

func (h *Handler) handleListCatalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.store.ListCatalog())
}

func (h *Handler) handleRunPreview(w http.ResponseWriter, r *http.Request) {
	var req RunPreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	item, err := h.store.GetMarketplaceItem(req.WorkflowID)
	if err != nil {
		writeError(w, err)
		return
	}

	brief := strings.TrimSpace(req.Brief)
	if brief == "" {
		brief = "PR #248: retry backoff & idempotency key validation"
	}

	action := "github:create_issue"
	stepID := "file-issue"
	target := strings.TrimSpace(req.GitHubRepo)
	if target == "" {
		target = "acme/payments-service"
	}

	if len(item.Capabilities.Writes) > 0 {
		first := item.Capabilities.Writes[0]
		action = first.CapabilityKey
		stepID = first.StepID
		if first.Provider == "jira" {
			target = strings.TrimSpace(req.JiraIssue)
			if target == "" {
				target = "ENG-412"
			}
		}
	}

	var renderedTitle, renderedBody, headline string
	switch action {
	case "jira:add_comment":
		renderedBody = "h3. Weekly Status Update\n\n* Shipped: Retry backoff + idempotency checks for checkout webhooks.\n* In Progress: Load testing on staging cluster.\n* Risks & Blockers: None.\n* Next Week: Roll out to 25% of production traffic."
		headline = fmt.Sprintf("Would have added comment on %s", target)
	case "github:create_pull_request":
		renderedTitle = "feat: " + brief
		renderedBody = "## Summary\n- Implemented changes described in brief.\n- Verified workspace conventions and unit tests.\n\n## Test Plan\n- `go test ./...`"
		headline = fmt.Sprintf("Would have created pull request in %s", target)
	default:
		renderedTitle = "PR Review Findings: " + brief
		renderedBody = "## Logic Review\n- `internal/retry/backoff.go:42`: Jitter window can exceed maxDelay when attempt > 6.\n- `internal/api/idempotency.go:88`: Missing TTL cleanup on 4xx responses.\n\n## Security Audit\n- No secret leaks or unsafe SQL interpolation detected.\n- Verified webhook signature check runs before JSON decoding."
		headline = fmt.Sprintf("Would have created issue in %s", target)
	}

	resp := RunPreviewResponse{
		AllowWrites:   req.AllowWrites,
		WorkflowID:    item.Entry.ID,
		Version:       item.Entry.Version,
		Target:        target,
		Action:        action,
		Headline:      headline,
		RenderedTitle: renderedTitle,
		RenderedBody:  renderedBody,
	}

	if req.AllowWrites {
		bodyHash := shortHash(ComputeSHA256([]byte(renderedBody)))
		wfRef := fmt.Sprintf("%s@%s", item.Entry.ID, shortHash(item.Entry.SHA256))
		slog.Info("external write",
			"run", "run_preview_42",
			"step", stepID,
			"workflow", wfRef,
			"action", action,
			"target", target,
			"body_sha256", bodyHash,
		)
		resp.Headline = fmt.Sprintf("Executed %s in %s", action, target)
		resp.AuditLog = fmt.Sprintf("level=INFO msg=\"external write\" run=run_preview_42 step=%s workflow=%s action=%s target=%s body_sha256=%s",
			stepID, wfRef, action, target, bodyHash)
	}

	writeJSON(w, http.StatusOK, resp)
}

func writeError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrNotFound):
		code = http.StatusNotFound
	case errors.Is(err, ErrConflict), errors.Is(err, ErrInUse), errors.Is(err, ErrReconfirmRequired), errors.Is(err, ErrModifiedOnDisk):
		code = http.StatusConflict
	case errors.Is(err, ErrRejected), errors.Is(err, ErrIncompatible):
		code = http.StatusUnprocessableEntity
	case errors.Is(err, ErrChecksumMismatch):
		code = http.StatusBadRequest
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
