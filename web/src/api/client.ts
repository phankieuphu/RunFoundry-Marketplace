// Typed client for the RunFoundry Marketplace Go backend (/api/*).

export type RunState = 'running' | 'succeeded' | 'failed' | 'canceled' | 'interrupted'

export const GITHUB = 'github'
export const JIRA = 'jira'

export type GitHubAction =
  | 'read_pull_request'
  | 'create_issue'
  | 'create_pull_request'
  | 'close_issue'
  | 'close_pull_request'

export type JiraAction = 'read_issue' | 'create_issue' | 'add_comment'

export const GITHUB_ACTIONS: { id: GitHubAction; label: string; short: string; writes: boolean }[] = [
  { id: 'read_pull_request', label: 'Read pull request', short: 'Read PR', writes: false },
  { id: 'create_issue', label: 'Create issue', short: 'Create issue', writes: true },
  { id: 'create_pull_request', label: 'Create pull request', short: 'Create PR', writes: true },
  { id: 'close_issue', label: 'Close issue', short: 'Close issue', writes: true },
  { id: 'close_pull_request', label: 'Close pull request', short: 'Close PR', writes: true },
]

export const JIRA_ACTIONS: { id: JiraAction; label: string; short: string; writes: boolean }[] = [
  { id: 'read_issue', label: 'Read issue', short: 'Read issue', writes: false },
  { id: 'create_issue', label: 'Create issue', short: 'Create issue', writes: true },
  { id: 'add_comment', label: 'Add comment', short: 'Comment', writes: true },
]

export interface Step {
  id: string
  provider: string
  prompt?: string
  timeout?: string
  needs: string[]
  action?: string
  repo?: string
  number?: number
  title?: string
  body?: string
  labels?: string[]
  head?: string
  base?: string
  draft?: boolean
  reason?: string
  project?: string
  issue?: string
  uses?: string
}

export function closesOnGitHub(action: string | undefined): boolean {
  return action === 'close_issue' || action === 'close_pull_request'
}

export function isGitHubStep(step: Pick<Step, 'provider'>): boolean {
  return step.provider === GITHUB
}

export function isJiraStep(step: Pick<Step, 'provider'>): boolean {
  return step.provider === JIRA
}

export function githubActionLabel(step: Pick<Step, 'action'>): string {
  return GITHUB_ACTIONS.find((a) => a.id === step.action)?.short ?? step.action ?? 'GitHub'
}

export function jiraActionLabel(step: Pick<Step, 'action'>): string {
  return JIRA_ACTIONS.find((a) => a.id === step.action)?.short ?? step.action ?? 'Jira'
}

export function writesToGitHub(step: Step): boolean {
  return isGitHubStep(step) && Boolean(GITHUB_ACTIONS.find((a) => a.id === step.action)?.writes)
}

export function writesToJira(step: Step): boolean {
  return isJiraStep(step) && Boolean(JIRA_ACTIONS.find((a) => a.id === step.action)?.writes)
}

export interface IndexEntry {
  id: string
  name: string
  description: string
  author: string
  version: string
  tags: string[]
  minAppVersion: string
  url: string
  sha256: string
}

export type MarketplaceStatus =
  | 'available'
  | 'installed'
  | 'update-available'
  | 'conflict'
  | 'incompatible'
  | 'quarantined'

export type WorkflowOrigin = 'bundled' | 'user' | 'installed' | 'quarantined'

export interface AnalyzedProvider {
  name: string
  unverified: boolean
  missing: boolean
}

export interface AnalyzedAction {
  stepId: string
  provider: 'github' | 'jira' | string
  action: string
  capabilityKey: string
  label: string
  writes: boolean
  target: string
  literalTarget: boolean
}

export interface Rejection {
  code: string
  stepId: string
  message: string
}

export interface Capabilities {
  providers: AnalyzedProvider[]
  readsFiles: boolean
  readsFilesReasons: string[]
  reads: AnalyzedAction[]
  writes: AnalyzedAction[]
  warnings: string[]
  rejections: Rejection[]
  flat: string[]
  summary: string
}

export interface QuarantinedEntry {
  id: string
  version: string
  reasonCode: string
  reasonLabel: string
  detail: string
  sha256?: string
  expectedSha256?: string
  minAppVersion?: string
  canReinstall: boolean
}

export interface PreviousVersion {
  version: string
  yaml: string
  steps: Step[]
  capabilities: string[]
}

export interface MarketplaceItem {
  entry: IndexEntry
  status: MarketplaceStatus
  installedVersion?: string
  conflictWith?: string
  capabilities: Capabilities
  steps: Step[]
  yaml?: string
  previousVersion?: PreviousVersion
  quarantine?: QuarantinedEntry
}

export interface MarketplaceListResponse {
  appVersion: string
  configuredProviders: string[]
  workflows: MarketplaceItem[]
  quarantined: QuarantinedEntry[]
}

export interface CatalogWorkflow {
  id: string
  version: string
  origin: WorkflowOrigin
  description: string
  steps: Step[]
  usedBy?: string[]
  updateAvailable?: string
  quarantineReason?: string
}

export interface RunPreviewRequest {
  workflowId: string
  githubRepo: string
  jiraIssue: string
  brief: string
  allowWrites: boolean
}

export interface RunPreviewResponse {
  allowWrites: boolean
  workflowId: string
  version: string
  target: string
  action: string
  headline: string
  renderedTitle: string
  renderedBody: string
  auditLog?: string
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json', ...(init?.headers ?? {}) },
    ...init,
  })
  const text = await res.text()
  const data = text ? JSON.parse(text) : undefined
  if (!res.ok) {
    throw new Error(data?.error ?? `Request failed (${res.status})`)
  }
  return data as T
}

export const api = {
  listMarketplace: () => request<MarketplaceListResponse>('/api/marketplace'),
  getMarketplaceItem: (id: string) =>
    request<MarketplaceItem>(`/api/marketplace/${encodeURIComponent(id)}`),
  install: (id: string, simulateChecksumError = false) =>
    request<MarketplaceItem>(`/api/marketplace/${encodeURIComponent(id)}/install`, {
      method: 'POST',
      body: JSON.stringify({ simulateChecksumError }),
    }),
  update: (id: string, confirmed: boolean) =>
    request<MarketplaceItem>(`/api/marketplace/${encodeURIComponent(id)}/update`, {
      method: 'POST',
      body: JSON.stringify({ confirmed }),
    }),
  uninstall: (id: string) =>
    request<{ status: string; id: string }>(`/api/marketplace/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  fork: (id: string) =>
    request<CatalogWorkflow>(`/api/marketplace/${encodeURIComponent(id)}/fork`, {
      method: 'POST',
    }),
  resetDemo: () =>
    request<MarketplaceListResponse>('/api/marketplace/reset', {
      method: 'POST',
    }),
  listCatalog: () => request<CatalogWorkflow[]>('/api/catalog'),
  previewRun: (payload: RunPreviewRequest) =>
    request<RunPreviewResponse>('/api/runs/preview', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
}

// --- Pure display & diff helpers ---

export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : String(e)
}

export function shortSourceUrl(url: string): string {
  try {
    const parsed = new URL(url)
    const parts = parsed.pathname.split('/').filter(Boolean)
    if (parsed.hostname === 'raw.githubusercontent.com' && parts.length >= 2) {
      return `github.com/${parts[0]}/${parts[1]}`
    }
    return `${parsed.hostname}/${parts.slice(0, 2).join('/')}`
  } catch {
    return url
  }
}

export function shortSha(sha: string): string {
  return sha.length > 12 ? sha.slice(0, 12) : sha
}

export function capabilityLabel(key: string): string {
  if (key === 'reads-files') return 'Reads files on your machine'
  if (key.startsWith('provider:')) return `Provider: ${key.slice('provider:'.length)}`
  if (key.startsWith('github:')) {
    const act = key.slice('github:'.length)
    const meta = GITHUB_ACTIONS.find((a) => a.id === act)
    return `GitHub: ${meta?.label ?? act}`
  }
  if (key.startsWith('jira:')) {
    const act = key.slice('jira:'.length)
    const meta = JIRA_ACTIONS.find((a) => a.id === act)
    return `Jira: ${meta?.label ?? act}`
  }
  return key
}

export function isWriteCapabilityKey(key: string): boolean {
  if (key.startsWith('github:')) {
    const act = key.slice('github:'.length)
    return Boolean(GITHUB_ACTIONS.find((a) => a.id === act)?.writes)
  }
  if (key.startsWith('jira:')) {
    const act = key.slice('jira:'.length)
    return Boolean(JIRA_ACTIONS.find((a) => a.id === act)?.writes)
  }
  return false
}

export interface CapabilityDiff {
  added: string[]
  removed: string[]
  unchanged: string[]
  widened: boolean
}

export function diffCapabilities(
  previous: readonly string[],
  next: readonly string[],
): CapabilityDiff {
  const prevSet = new Set(previous)
  const nextSet = new Set(next)
  const added = next.filter((c) => !prevSet.has(c))
  const removed = previous.filter((c) => !nextSet.has(c))
  const unchanged = next.filter((c) => prevSet.has(c))
  return { added, removed, unchanged, widened: added.length > 0 }
}

export interface StepPromptDiff {
  stepId: string
  status: 'added' | 'removed' | 'changed' | 'unchanged'
  provider: string
  lines: { kind: 'context' | 'add' | 'del'; text: string }[]
}

export function diffStepPrompts(
  prevSteps: readonly Step[],
  nextSteps: readonly Step[],
): StepPromptDiff[] {
  const prevById = new Map(prevSteps.map((s) => [s.id, s]))
  const nextById = new Map(nextSteps.map((s) => [s.id, s]))
  const result: StepPromptDiff[] = []

  for (const next of nextSteps) {
    const prev = prevById.get(next.id)
    const nextText = stepInspectText(next)
    if (!prev) {
      result.push({
        stepId: next.id,
        status: 'added',
        provider: next.provider,
        lines: nextText.split('\n').map((text) => ({ kind: 'add' as const, text })),
      })
      continue
    }
    const prevText = stepInspectText(prev)
    if (prevText === nextText && prev.provider === next.provider) {
      result.push({
        stepId: next.id,
        status: 'unchanged',
        provider: next.provider,
        lines: nextText.split('\n').map((text) => ({ kind: 'context' as const, text })),
      })
    } else {
      result.push({
        stepId: next.id,
        status: 'changed',
        provider: next.provider,
        lines: simpleLineDiff(prevText.split('\n'), nextText.split('\n')),
      })
    }
  }

  for (const prev of prevSteps) {
    if (!nextById.has(prev.id)) {
      result.push({
        stepId: prev.id,
        status: 'removed',
        provider: prev.provider,
        lines: stepInspectText(prev)
          .split('\n')
          .map((text) => ({ kind: 'del' as const, text })),
      })
    }
  }

  return result
}

function stepInspectText(step: Step): string {
  if (step.prompt) return step.prompt.trimEnd()
  const lines: string[] = []
  if (step.action) lines.push(`action: ${step.action}`)
  if (step.repo) lines.push(`repo: ${step.repo}`)
  if (step.title) lines.push(`title: ${step.title}`)
  if (step.body) lines.push(`body: ${step.body.trimEnd()}`)
  if (step.head) lines.push(`head: ${step.head}`)
  if (step.base) lines.push(`base: ${step.base}`)
  return lines.join('\n') || '(no prompt)'
}

function simpleLineDiff(
  a: string[],
  b: string[],
): { kind: 'context' | 'add' | 'del'; text: string }[] {
  const out: { kind: 'context' | 'add' | 'del'; text: string }[] = []
  let i = 0
  let j = 0
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      out.push({ kind: 'context', text: a[i]! })
      i++
      j++
    } else if (j < b.length && (i >= a.length || !a.slice(i).includes(b[j]!))) {
      out.push({ kind: 'add', text: b[j]! })
      j++
    } else if (i < a.length) {
      out.push({ kind: 'del', text: a[i]! })
      i++
    }
  }
  return out
}
