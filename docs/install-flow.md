# Install Flow: RunFoundry ↔ RunFoundry Marketplace

This document describes how **RunFoundry** (`ai-workflow-runner`) browses,
previews, verifies, installs, updates, and runs workflows hosted in
`RunFoundry-Marketplace`.

## End-to-End Sequence

```mermaid
sequenceDiagram
    actor User
    participant RF as RunFoundry (UI + Go Server)
    participant MP as RunFoundry-Marketplace (GitHub raw or HTTP server)
    participant Disk as $UserConfigDir/ai-workflow-runner/installed/

    User->>RF: 1. Open Marketplace tab
    RF->>MP: GET index.json (read-only)
    MP-->>RF: Workflow list (id, version, url, sha256)
    RF->>Disk: Read installed.json + local catalog
    RF-->>User: Merged cards (available / installed / update / conflict / incompatible / quarantined)

    User->>RF: 2. Click card to Preview
    RF->>MP: GET <entry.url> (<= 1 MiB, 10s timeout, no cross-host redirects)
    MP-->>RF: Raw workflow YAML
    RF->>RF: Verify sha256 -> Decode -> Validate -> Analyze(def)
    RF-->>User: Capability card (computed from YAML) + steps + prompts (nothing saved)

    User->>RF: 3. Click Install (+ confirm if write-capable)
    RF->>RF: Re-run all checks server-side (reject literal repo/issue/project, uses:, ID conflicts)
    RF->>Disk: Write <id>.yaml (temp + rename)
    RF->>Disk: Update installed.json lock (temp + rename = commit point)
    RF-->>User: Added to Workflows catalog (read-only, Origin: installed)

    User->>RF: 4. Start Run (Allow writes = OFF by default)
    RF->>RF: Execute AI steps (stripped env: no GH_TOKEN / JIRA_*) + DryRun write clients
    RF-->>User: Show rendered title/body ("Would have created issue in owner/repo")
    User->>RF: 5. Inspect payload -> Rerun with Allow writes = ON
    RF->>RF: Execute live write + log slog audit line
```

## How the Two Repositories Connect

`RunFoundry-Marketplace` is the **read-only registry**; **RunFoundry** owns all
security checks, installation, locking, quarantine, and execution locally.

### 1. Registry Source URL

RunFoundry points to a single `index.json` URL (overridable via env var for local testing):

- **GitHub-hosted (no server needed):**  
  `https://raw.githubusercontent.com/phankieuphu/RunFoundry-Marketplace/main/registry/index.json`
- **Self-hosted (running this repo's Go server):**  
  `http://127.0.0.1:7450/index.json` (and `/workflows/<id>.yaml`)

For production safety, each `url` in `index.json` should be pinned to an
immutable **commit SHA** rather than `main` so the YAML cannot silently change
under its `sha256`.

### 2. Local Verification & Static Rejections

`index.json` is treated as untrusted metadata. Before showing a preview or
writing anything to disk, RunFoundry:

1. Fetches the YAML over HTTPS (`10 s` timeout, `1 MiB` size cap, no cross-host redirects).
2. Verifies the file bytes match `entry.sha256`.
3. Decodes strict single-document YAML (`version: 1`, valid flat ID).
4. Runs `Analyze(def)` locally to compute providers, `reads-files`, and external write actions.
5. **Rejects** any installed workflow containing:
   - a literal `repo`, `project`, `issue`, or `number` on GitHub/Jira steps (targets must come from the run form),
   - any `uses:` reference,
   - an ID that collides with an existing bundled or user workflow (`409`).

### 3. Atomic Local Storage & Quarantine

```text
$UserConfigDir/ai-workflow-runner/
  workflow-edits/              # user workflows (editable)
  installed/
    pr-review-to-issue.yaml    # read-only installed workflow
    installed.json             # atomic commit point (lock file)
```

- **Lock is the commit point**: write `<id>.yaml` (temp + rename), then write `installed.json` (temp + rename).
- **Crash recovery**: on startup, any `.yaml` in `installed/` not listed in `installed.json` is deleted as an orphan.
- **Quarantine**: installed files are loaded one by one. A file that fails its `sha256`, fails to parse, collides with a newly bundled workflow (`now bundled`), or requires a newer app version is **quarantined** (shown in the **Problems** list with Uninstall/Reinstall) rather than blocking startup.
- **Read-only + Fork**: installed workflows cannot be edited in place; **Fork to edit** saves a copy in `workflow-edits/` under a new ID.

### 4. Updates & Per-Run Dry-Run Writes

- **Updates**: RunFoundry compares the new version's computed capabilities against the consented `capabilities` stored in `installed.json`. If capabilities widened (not a subset), the UI displays the capability diff and per-step prompt diff and requires fresh confirmation. Never auto-updates.
- **Runs**: Runs containing an installed workflow start with **Allow writes** unchecked (per run, never remembered). GitHub and Jira write steps run through `DryRun` clients so the user sees the exact rendered title and body first, then reruns with **Allow writes** enabled.
