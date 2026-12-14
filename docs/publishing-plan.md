# Plan: Sharing & Publishing Workflows to RunFoundry Marketplace

Status: planned.

This document describes how a RunFoundry user publishes a workflow to
`RunFoundry-Marketplace` and how RunFoundry consumes published workflows without
requiring a custom accounts, upload, or moderation backend.

## Architecture Overview

`RunFoundry-Marketplace` is the read-only registry (`registry/index.json` +
`registry/workflows/*.yaml`). GitHub Pull Requests provide author identity,
review, rate limiting, and audit history. **RunFoundry** owns all install-time
verification, locking, quarantine, and dry-run execution locally.

### End-to-End Publishing Flow

```mermaid
sequenceDiagram
    actor Author as Author (in RunFoundry)
    participant RF as RunFoundry (ai-workflow-runner)
    participant GH as GitHub (RunFoundry-Marketplace)
    participant CI as GitHub Actions (cmd/validate)
    actor Maintainer

    Author->>RF: 1. Click "Share to Marketplace" on a user workflow
    RF->>RF: 2. Local preflight: Decode + Validate + Analyze(def)
    Author->>RF: 3. Fill metadata (name, description, tags, semver)
    RF->>GH: 4. Open PR (via gh CLI fork+branch+PR, or web fallback)
    GH->>CI: 5. Run `go run ./cmd/validate` on PR
    CI->>GH: 6. Post Capability Card + Prompt Diff comment on PR
    Maintainer->>GH: 7. Review prompts & capabilities → Merge PR
    GH->>CI: 8. On merge to main: pin commit SHA in index.json + sha256
```

## Delivery Slices

### 1. Validator & Index CLI (`cmd/validate`)

Reuses `internal/marketplace` (`DecodeYAML` + `Analyze`):

- Validates every `registry/workflows/<id>.yaml`:
  - Strict single-document YAML, `version: 1`, valid flat ID (`^[a-zA-Z0-9_-]+$`), `<= 1 MiB`.
  - Rejects `uses:` in published workflows.
  - Rejects literal `repo`, `project`, `issue`, or `number` on GitHub/Jira steps.
  - Rejects unverified providers (`antigravity` / `agy`) until sandbox boundaries are verified.
- Validates `registry/index.json`:
  - Schema `1`, unique IDs, valid semver `version` and `minAppVersion`, non-empty `name`, `description`, and `tags`.
  - Exact `sha256` match against `registry/workflows/<id>.yaml`.
- Includes an index-update mode (`--fix-index`) that computes `sha256` and pins `url` to an immutable commit SHA.

### 2. GitHub Actions PR Gate (`.github/workflows/validate-pr.yml`)

- **On every Pull Request**:
  - Runs `go run ./cmd/validate` (blocks merge on any schema, checksum, or safety failure).
  - Enforces update authorship: if `<id>` already exists in `index.json`, the PR author must match `entry.author` (or be a repository maintainer) and bump semver.
  - Posts a PR comment containing:
    - The computed **Capability Card** (providers, `reads-files`, red external writes).
    - For updates: a **Capability Diff** banner whenever permissions widen (e.g. adding `jira:add_comment`).
    - A reviewer checklist to inspect prompts for secret-exfiltration instructions.
- **On merge to `main`**:
  - Pins `url` in `registry/index.json` to the exact merge commit SHA and final `sha256`.

### 3. "Share to Marketplace" Flow in RunFoundry (`ai-workflow-runner`)

- Adds **Share to Marketplace** to the `⋯` menu of user workflows (`Origin: user`) in `CatalogView.vue`.
- Opens a Share drawer/modal:
  1. **Local preflight**: runs `Analyze(def)` and shows the exact Capability Card users will see. If the workflow contains literal targets (`repo:`, `issue:`, `project:`), highlights the offending step and offers a one-click **"Strip fixed targets in exported copy"** option without modifying the local workflow.
  2. **Listing metadata**: name, short description, tags, semver (`1.0.0`), `minAppVersion`.
  3. **Submit**:
     - If `gh` CLI is authenticated: forks `RunFoundry-Marketplace` if needed, pushes branch `publish/<id>-v<version>`, and opens the PR automatically.
     - Fallback (no `gh`): downloads the cleaned YAML and copies the `index.json` entry with a direct link to open a PR on GitHub.

### 4. Updates, Versioning & Takedown

- **Updating a published workflow**: Author submits a PR bumping semver, updating the YAML, and updating `sha256`. Existing RunFoundry users see **Update available** and must re-confirm if capabilities widened.
- **Yank / Takedown**: Removing an entry from `index.json` stops new installs. Adding an optional `"yanked": true` with `"yankReason"` lets RunFoundry warn or quarantine already-installed copies if a vulnerability is discovered.

## Security & Trust Properties

- **No custom auth or upload server**: GitHub handles identity, rate limiting, and history.
- **Immutable artifacts**: Commit-pinned URL + `sha256` prevents post-review tampering.
- **Defense in depth**: Static safety checks run three times — at Share preflight (RunFoundry), in PR CI (`RunFoundry-Marketplace`), and again on every user's machine at install time.
