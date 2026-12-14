# RunFoundry Marketplace

Standalone **Workflow Marketplace** backend (Go) + Web UI (Vue 3 + TypeScript) + workflow registry (`registry/index.json` and `registry/workflows/*.yaml`) for [RunFoundry](https://github.com/phankieuphu/ai-workflow-runner).

## Features

- **YAML-Computed Capability Analyzer** (`internal/marketplace/analyzer.go`): computes providers, local file access (`reads-files`), external reads, and external writes directly from decoded YAML—never from untrusted index claims. Rejects installed workflows with literal `repo` / `project` / `issue` / `number` targets or `uses:` references.
- **Atomic Installed Layer & Quarantine** (`internal/marketplace/store.go`): writes YAML then `installed.json` via temp file + rename (lock is the commit point), cleans up crash orphans on startup, and quarantines corrupted/colliding/incompatible installs instead of failing startup.
- **Update Safety**: computes capability diffs and per-step unified prompt diffs; requires explicit re-confirmation when an update widens capabilities.
- **Read-Only Installed Workflows & Forking**: installed workflows are read-only; **Fork to edit** creates an editable user copy, and uninstall is blocked while another workflow `uses:` it.
- **Per-Run Dry-Run Writes**: `Allow writes` defaults to **off** on every run so GitHub/Jira write payloads are rendered and inspected before any live write.
- **Static Registry Serving**: serves `/index.json` and `/workflows/*.yaml` directly so RunFoundry can point to this server as a marketplace index.

## Docs

- [Install Flow](docs/install-flow.md) — how RunFoundry browses, verifies, installs, updates, quarantines, and runs workflows from this marketplace.
- [Publishing & Sharing Plan](docs/publishing-plan.md) — how users share workflows from RunFoundry to this marketplace via PR validation and CI.

## Quick Start

### 1. Run tests
```bash
go test -v ./...
npm --prefix web run typecheck
```

### 2. Development (API + Vite HMR)
```bash
# Terminal 1: Go API server (http://127.0.0.1:7450)
make dev-api

# Terminal 2: Vue 3 dev server (http://localhost:5173)
npm --prefix web install
make dev-web
```

### 3. Production Build (single binary serving API + built UI)
```bash
make build
./bin/marketplace-server -addr 127.0.0.1:7450 -registry ./registry -data ./data -web ./web/dist
```

## API Endpoints

| Method & Path | Purpose |
| --- | --- |
| `GET /api/marketplace` | Merge index + lock + catalog + quarantine into statuses & computed capabilities |
| `GET /api/marketplace/{id}` | Verify sha256, decode YAML, analyze capabilities, return full detail & YAML |
| `POST /api/marketplace/{id}/install` | Re-run all checks server-side, refuse rejections/conflicts, write YAML + lock |
| `POST /api/marketplace/{id}/update` | Verify lock sha256, check capability subset (require `confirmed: true` if widened), update YAML + lock |
| `DELETE /api/marketplace/{id}` | Uninstall an installed or quarantined workflow (refused if `usersOf` is non-empty) |
| `POST /api/marketplace/{id}/fork` | Fork a read-only installed workflow into an editable user workflow |
| `GET /api/catalog` | List bundled, user, installed, and quarantined workflows |
| `POST /api/runs/preview` | Dry-run (default) or live-simulated write step preview with structured audit log |
| `GET /index.json`, `GET /workflows/{file}` | Raw marketplace index & workflow YAML files |
