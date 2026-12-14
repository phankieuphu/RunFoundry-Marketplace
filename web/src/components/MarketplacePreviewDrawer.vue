<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  githubActionLabel,
  isGitHubStep,
  isJiraStep,
  jiraActionLabel,
  shortSha,
  shortSourceUrl,
  type MarketplaceItem,
  type Step,
} from '@/api/client'
import ProviderIcon from '@/components/ProviderIcon.vue'
import { parallelGroups } from '@/lib/parallel'

export type InstallPhase =
  | 'idle'
  | 'downloading'
  | 'verifying'
  | 'checking'
  | 'installed'
  | 'checksum-failed'

const props = defineProps<{
  open: boolean
  item: MarketplaceItem | null
  installPhase: InstallPhase
  installError: string
  simulateChecksumError: boolean
}>()

const emit = defineEmits<{
  close: []
  install: [id: string]
  openUpdate: [id: string]
  openInWorkflows: [id: string]
  uninstall: [id: string]
  'update:simulateChecksumError': [value: boolean]
}>()

const drawerEl = ref<HTMLElement>()
const closeBtnEl = ref<HTMLButtonElement>()
const confirmDialogEl = ref<HTMLDialogElement>()
const viewYaml = ref(false)
const expandedPrompts = ref<Record<string, boolean>>({})
const writeConfirmOpen = ref(false)
const writeConsentChecked = ref(false)
let previouslyFocused: HTMLElement | null = null

const stepGroups = computed(() => {
  if (!props.item) return []
  return parallelGroups(props.item.steps, (step) => step.needs ?? [])
})

const isBlocked = computed(() => (props.item?.capabilities.rejections.length ?? 0) > 0)
const hasWrites = computed(() => (props.item?.capabilities.writes.length ?? 0) > 0)
const isBusy = computed(
  () =>
    props.installPhase === 'downloading' ||
    props.installPhase === 'verifying' ||
    props.installPhase === 'checking',
)

const canInstall = computed(() => {
  if (!props.item) return false
  if (props.item.status !== 'available') return false
  return !isBlocked.value
})

const installSteps = [
  { key: 'downloading', label: 'Downloading' },
  { key: 'verifying', label: 'Verifying sha256' },
  { key: 'checking', label: 'Checking' },
  { key: 'installed', label: 'Installed' },
] as const

function phaseIndex(phase: InstallPhase): number {
  if (phase === 'downloading') return 0
  if (phase === 'verifying') return 1
  if (phase === 'checking') return 2
  if (phase === 'installed') return 3
  if (phase === 'checksum-failed') return 1
  return -1
}

function togglePrompt(stepId: string) {
  expandedPrompts.value = {
    ...expandedPrompts.value,
    [stepId]: !expandedPrompts.value[stepId],
  }
}

function stepPromptPreview(step: Step): string {
  if (step.prompt) return step.prompt.trimEnd()
  const lines: string[] = []
  if (step.repo) lines.push(`repo: ${step.repo}`)
  if (step.title) lines.push(`title: ${step.title}`)
  if (step.body) lines.push(`body:\n${step.body.trimEnd()}`)
  if (step.head) lines.push(`head: ${step.head}${step.draft ? ' (draft)' : ''}`)
  return lines.join('\n')
}

function onInstallClick() {
  if (!props.item || !canInstall.value || isBusy.value) return
  if (hasWrites.value) {
    writeConsentChecked.value = false
    writeConfirmOpen.value = true
  } else {
    emit('install', props.item.entry.id)
  }
}

function confirmWriteInstall() {
  if (!props.item || !writeConsentChecked.value) return
  writeConfirmOpen.value = false
  emit('install', props.item.entry.id)
}

function closeWriteConfirm() {
  writeConfirmOpen.value = false
}

watch(
  writeConfirmOpen,
  (open) => {
    const el = confirmDialogEl.value
    if (!el) return
    if (open && !el.open) el.showModal()
    if (!open && el.open) el.close()
  },
  { flush: 'post' },
)

watch(
  () => props.item?.entry.id,
  () => {
    viewYaml.value = false
    expandedPrompts.value = {}
    writeConfirmOpen.value = false
    writeConsentChecked.value = false
  },
)

function focusableElements(): HTMLElement[] {
  if (!drawerEl.value) return []
  return Array.from(
    drawerEl.value.querySelectorAll<HTMLElement>(
      'a[href], button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])',
    ),
  ).filter((el) => el.offsetParent !== null)
}

function onKeydown(event: KeyboardEvent) {
  if (!props.open || writeConfirmOpen.value) return
  if (event.key === 'Escape') {
    if (!isBusy.value) {
      event.preventDefault()
      emit('close')
    }
    return
  }
  if (event.key === 'Tab') {
    const items = focusableElements()
    if (items.length === 0) return
    const first = items[0]!
    const last = items[items.length - 1]!
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault()
      last.focus()
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault()
      first.focus()
    }
  }
}

watch(
  () => props.open,
  async (open) => {
    if (open) {
      previouslyFocused = document.activeElement as HTMLElement | null
      document.addEventListener('keydown', onKeydown)
      await nextTick()
      closeBtnEl.value?.focus()
    } else {
      document.removeEventListener('keydown', onKeydown)
      writeConfirmOpen.value = false
      previouslyFocused?.focus()
      previouslyFocused = null
    }
  },
)

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open && item"
      class="drawer-backdrop"
      @click.self="!isBusy && emit('close')"
    >
      <aside
        ref="drawerEl"
        class="drawer-panel"
        role="dialog"
        aria-modal="true"
        :aria-labelledby="`drawer-title-${item.entry.id}`"
      >
        <header class="drawer-head">
          <div class="drawer-head-main">
            <div class="drawer-title-row">
              <h2 :id="`drawer-title-${item.entry.id}`">{{ item.entry.name }}</h2>
              <span class="version-pill">v{{ item.entry.version }}</span>
              <span class="sha-badge" :title="`sha256: ${item.entry.sha256}`">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z" />
                  <path d="m9 12 2 2 4-4" />
                </svg>
                sha256 verified · {{ shortSha(item.entry.sha256) }}
              </span>
            </div>
            <div class="drawer-meta">
              <span>by <strong>{{ item.entry.author }}</strong></span>
              <span aria-hidden="true">·</span>
              <code class="meta-id">{{ item.entry.id }}</code>
              <span aria-hidden="true">·</span>
              <a
                :href="item.entry.url"
                target="_blank"
                rel="noopener noreferrer"
                class="source-link"
                :title="item.entry.url"
              >
                {{ shortSourceUrl(item.entry.url) }}
              </a>
            </div>
          </div>
          <button
            ref="closeBtnEl"
            type="button"
            class="icon-button"
            aria-label="Close preview drawer"
            title="Close (Esc)"
            :disabled="isBusy"
            @click="emit('close')"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </header>

        <div class="drawer-body">
          <p class="drawer-desc">{{ item.entry.description }}</p>

          <section v-if="isBlocked" class="blocking-panel" role="alert">
            <div class="blocking-icon" aria-hidden="true">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="10" />
                <path d="m15 9-6 6M9 9l6 6" />
              </svg>
            </div>
            <div class="blocking-text">
              <strong>Install blocked by safety check</strong>
              <ul>
                <li v-for="rej in item.capabilities.rejections" :key="`${rej.code}-${rej.stepId}`">
                  {{ rej.message }}
                </li>
              </ul>
            </div>
          </section>

          <section v-else-if="item.status === 'conflict'" class="notice-panel warning" role="note">
            <strong>ID conflict:</strong> A {{ item.conflictWith ?? 'bundled' }} workflow already uses the ID
            <code>{{ item.entry.id }}</code>. Flat IDs cannot collide; bundled workflows take precedence.
          </section>
          <section v-else-if="item.status === 'incompatible'" class="notice-panel warning" role="note">
            <strong>Incompatible:</strong> This workflow requires a provider that is not configured
            ({{ item.capabilities.providers.filter((p) => p.missing).map((p) => p.name).join(', ') }}).
          </section>
          <section v-else-if="item.status === 'quarantined' && item.quarantine" class="notice-panel danger" role="alert">
            <strong>Quarantined ({{ item.quarantine.reasonLabel }}):</strong>
            {{ item.quarantine.detail }}
          </section>

          <!-- Capability Card -->
          <section class="capability-card" aria-label="Computed capabilities">
            <div class="cap-head">
              <h3>Capabilities</h3>
              <span class="cap-source-note">Computed from YAML</span>
            </div>

            <div class="cap-rows">
              <div class="cap-row">
                <span class="cap-label">Providers</span>
                <div class="cap-chips">
                  <span
                    v-for="p in item.capabilities.providers"
                    :key="p.name"
                    :class="['cap-chip', { warn: p.unverified, danger: p.missing }]"
                  >
                    <ProviderIcon :provider="p.name" size="sm" />
                    <span>{{ p.name }}</span>
                    <span v-if="p.unverified" class="mini-tag warn">unverified</span>
                    <span v-if="p.missing" class="mini-tag danger">not set up</span>
                  </span>
                </div>
              </div>

              <div class="cap-row">
                <span class="cap-label">File access</span>
                <div class="cap-value">
                  <span v-if="item.capabilities.readsFiles" class="cap-chip warn">
                    Reads files on your machine
                  </span>
                  <span v-else class="cap-chip neutral">Text only (no local file reads)</span>
                  <ul v-if="item.capabilities.readsFilesReasons.length" class="cap-reasons">
                    <li v-for="reason in item.capabilities.readsFilesReasons" :key="reason">{{ reason }}</li>
                  </ul>
                </div>
              </div>

              <div v-if="item.capabilities.reads.length" class="cap-row">
                <span class="cap-label">External reads</span>
                <div class="cap-chips">
                  <span v-for="r in item.capabilities.reads" :key="`${r.stepId}-${r.action}`" class="cap-chip neutral">
                    <ProviderIcon :provider="r.provider" size="sm" />
                    <span>{{ r.label }}</span>
                    <span class="cap-target">in {{ r.target }}</span>
                  </span>
                </div>
              </div>

              <div class="cap-row">
                <span class="cap-label">External writes</span>
                <div v-if="item.capabilities.writes.length" class="cap-write-list">
                  <div v-for="w in item.capabilities.writes" :key="`${w.stepId}-${w.action}`" class="write-chip">
                    <div>
                      <strong>{{ w.capabilityKey }}</strong>
                      <span> — {{ w.label }} in </span>
                      <code :class="{ 'literal-target': w.literalTarget }">{{ w.target }}</code>
                      <span v-if="w.literalTarget" class="mini-tag danger">fixed target · rejected</span>
                    </div>
                  </div>
                </div>
                <span v-else class="cap-chip neutral">No external writes</span>
              </div>
            </div>

            <div v-if="item.capabilities.warnings.length" class="cap-warnings" role="note">
              <div v-for="warn in item.capabilities.warnings" :key="warn" class="cap-warning-item">
                <span>{{ warn }}</span>
              </div>
            </div>
          </section>

          <!-- Steps / YAML -->
          <section class="steps-section">
            <div class="steps-bar">
              <h3>Steps ({{ item.steps.length }})</h3>
              <button
                type="button"
                class="yaml-toggle-btn"
                :aria-pressed="viewYaml"
                @click="viewYaml = !viewYaml"
              >
                {{ viewYaml ? 'View steps' : 'View YAML' }}
              </button>
            </div>

            <pre v-if="viewYaml" class="yaml-code">{{ item.yaml || '(loading YAML…)' }}</pre>

            <ol v-else class="step-timeline">
              <li
                v-for="(group, stage) in stepGroups"
                :key="item.steps[group[0]!]!.id"
                class="timeline-item"
              >
                <div class="rail" aria-hidden="true">
                  <span class="node-marker">{{ stage + 1 }}</span>
                  <span v-if="stage < stepGroups.length - 1" class="rail-line"></span>
                </div>

                <div :class="group.length > 1 ? 'parallel-group' : 'single-step'">
                  <p v-if="group.length > 1" class="parallel-label">
                    Parallel · {{ group.length }} steps
                  </p>
                  <div :class="{ 'parallel-grid': group.length > 1 }">
                    <article
                      v-for="idx in group"
                      :key="item.steps[idx]!.id"
                      class="step-card"
                    >
                      <template v-for="step in [item.steps[idx]!]" :key="step.id">
                        <header class="step-header">
                          <div class="step-head-left">
                            <ProviderIcon :provider="step.provider" size="sm" />
                            <strong class="step-id">{{ step.id }}</strong>
                            <span class="provider-pill">{{ step.provider }}</span>
                            <span v-if="isGitHubStep(step)" class="provider-pill">{{ githubActionLabel(step) }}</span>
                            <span v-else-if="isJiraStep(step)" class="provider-pill">{{ jiraActionLabel(step) }}</span>
                            <code v-if="step.repo" class="provider-pill literal-pill">repo: {{ step.repo }}</code>
                            <span v-if="step.timeout" class="timeout-pill">timeout {{ step.timeout }}</span>
                          </div>
                        </header>

                        <div v-if="step.needs?.length" class="step-meta-row">
                          <span>needs:</span>
                          <code v-for="dep in step.needs" :key="dep" class="needs-chip">{{ dep }}</code>
                        </div>

                        <div v-if="stepPromptPreview(step)" class="step-prompt-wrap">
                          <button
                            type="button"
                            class="prompt-toggle"
                            :aria-expanded="Boolean(expandedPrompts[step.id])"
                            @click="togglePrompt(step.id)"
                          >
                            <svg
                              :class="['chevron', { open: expandedPrompts[step.id] }]"
                              viewBox="0 0 24 24"
                              fill="none"
                              stroke="currentColor"
                              stroke-width="2.2"
                              stroke-linecap="round"
                              stroke-linejoin="round"
                              aria-hidden="true"
                            >
                              <path d="m9 18 6-6-6-6" />
                            </svg>
                            <span>{{ step.prompt ? 'Prompt' : 'Step payload template' }}</span>
                            <span class="prompt-hint">{{ expandedPrompts[step.id] ? 'Hide' : 'Inspect' }}</span>
                          </button>
                          <pre v-if="expandedPrompts[step.id]" class="prompt-pre">{{ stepPromptPreview(step) }}</pre>
                        </div>
                      </template>
                    </article>
                  </div>
                </div>
              </li>
            </ol>
          </section>

          <section
            v-if="installPhase !== 'idle'"
            :class="['progress-panel', { error: installPhase === 'checksum-failed', done: installPhase === 'installed' }]"
            aria-live="polite"
          >
            <ol class="progress-steps">
              <li
                v-for="(s, i) in installSteps"
                :key="s.key"
                :class="[
                  'progress-step',
                  {
                    active: installPhase === s.key,
                    done: phaseIndex(installPhase) > i || installPhase === 'installed',
                    failed: installPhase === 'checksum-failed' && s.key === 'verifying',
                  },
                ]"
              >
                <span class="progress-dot" aria-hidden="true"></span>
                <span>{{ s.label }}</span>
              </li>
            </ol>
            <p v-if="installError" class="progress-error" role="alert">
              {{ installError }}
            </p>
          </section>
        </div>

        <footer class="drawer-footer">
          <label v-if="canInstall" class="sim-toggle">
            <input
              type="checkbox"
              :checked="simulateChecksumError"
              :disabled="isBusy"
              @change="emit('update:simulateChecksumError', ($event.target as HTMLInputElement).checked)"
            />
            <span>Simulate checksum mismatch</span>
          </label>
          <div class="footer-actions">
            <button type="button" class="btn-secondary" :disabled="isBusy" @click="emit('close')">Cancel</button>

            <button
              v-if="item.status === 'installed'"
              type="button"
              class="btn-primary"
              @click="emit('openInWorkflows', item.entry.id)"
            >
              Open in Workflows
            </button>
            <button
              v-else-if="item.status === 'update-available'"
              type="button"
              class="btn-primary"
              @click="emit('openUpdate', item.entry.id)"
            >
              Review update (v{{ item.installedVersion }} → v{{ item.entry.version }})
            </button>
            <button
              v-else-if="item.status === 'quarantined'"
              type="button"
              class="btn-danger"
              @click="emit('uninstall', item.entry.id)"
            >
              Uninstall
            </button>
            <button
              v-else
              type="button"
              class="btn-primary"
              :disabled="!canInstall || isBusy"
              :aria-busy="isBusy"
              @click="onInstallClick"
            >
              {{ isBusy ? 'Installing…' : isBlocked ? 'Cannot install' : 'Install' }}
            </button>
          </div>
        </footer>
      </aside>
    </div>

    <dialog
      ref="confirmDialogEl"
      class="write-confirm-dialog"
      aria-labelledby="write-confirm-title"
      @cancel.prevent="closeWriteConfirm"
      @click.self="closeWriteConfirm"
    >
      <article v-if="item" class="confirm-card">
        <div class="confirm-body">
          <div class="confirm-text">
            <h3 id="write-confirm-title">Confirm write-capable workflow</h3>
            <p class="confirm-desc">
              <strong>{{ item.entry.name }}</strong> (v{{ item.entry.version }}) contains steps that can write to external services using your account:
            </p>
            <ul class="confirm-writes">
              <li v-for="w in item.capabilities.writes" :key="`${w.stepId}-${w.action}`">
                <code>{{ w.capabilityKey }}</code> — {{ w.label }} in <code>{{ w.target }}</code>
              </li>
            </ul>
            <label class="consent-label">
              <input v-model="writeConsentChecked" type="checkbox" />
              <span>I understand this workflow can write to GitHub/Jira using my account</span>
            </label>
          </div>
        </div>
        <footer class="confirm-footer">
          <button type="button" class="btn-secondary" @click="closeWriteConfirm">Cancel</button>
          <button type="button" class="btn-primary" :disabled="!writeConsentChecked" @click="confirmWriteInstall">
            Install workflow
          </button>
        </footer>
      </article>
    </dialog>
  </Teleport>
</template>

<style scoped>
.drawer-backdrop {
  position: fixed;
  inset: 0;
  z-index: 60;
  display: flex;
  justify-content: flex-end;
  background: color-mix(in srgb, var(--app-text) 35%, transparent);
  backdrop-filter: blur(2px);
}
.drawer-panel {
  width: min(44rem, 100vw);
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--app-bg);
  border-left: 1px solid var(--app-border);
  box-shadow: var(--app-shadow);
  color: var(--app-text);
}
@media (max-width: 720px) {
  .drawer-panel {
    width: 100vw;
    border-left: 0;
  }
}
.drawer-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 1rem 1.25rem;
  border-bottom: 1px solid var(--app-border);
  background: var(--app-sidebar-bg);
}
.drawer-head-main {
  min-width: 0;
}
.drawer-title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.45rem;
}
.drawer-title-row h2 {
  margin: 0;
  font-size: 1.125rem;
  font-weight: 600;
  color: var(--app-text);
}
.version-pill {
  padding: 0.1rem 0.5rem;
  border-radius: 999px;
  font-size: 0.75rem;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  color: var(--app-muted);
}
.sha-badge {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.1rem 0.5rem;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 500;
  color: var(--app-success);
  background: var(--app-success-bg);
}
.sha-badge svg {
  width: 0.8rem;
  height: 0.8rem;
}
.drawer-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
  margin-top: 0.35rem;
  font-size: 0.8rem;
  color: var(--app-muted);
}
.meta-id {
  font-size: 0.76rem;
  padding: 0.05rem 0.35rem;
  border-radius: 0.35rem;
  background: var(--app-surface);
  color: var(--app-text);
}
.source-link {
  color: var(--app-accent);
  text-decoration: none;
}
.drawer-body {
  flex: 1;
  overflow-y: auto;
  padding: 1.15rem 1.25rem 1.5rem;
  display: flex;
  flex-direction: column;
  gap: 1.1rem;
}
.drawer-desc {
  margin: 0;
  font-size: 0.9rem;
  line-height: 1.5;
  color: var(--app-muted);
}
.blocking-panel {
  display: flex;
  align-items: flex-start;
  gap: 0.75rem;
  padding: 0.9rem 1rem;
  border-radius: 0.65rem;
  background: var(--app-danger-bg);
  border: 1px solid var(--app-danger);
  color: var(--app-danger);
  font-size: 0.86rem;
}
.blocking-icon svg {
  width: 1.25rem;
  height: 1.25rem;
  flex: none;
}
.blocking-text ul {
  margin: 0.35rem 0 0;
  padding-left: 1.15rem;
}
.notice-panel {
  padding: 0.75rem 0.95rem;
  border-radius: 0.6rem;
  font-size: 0.85rem;
}
.notice-panel.warning {
  background: var(--app-warning-bg);
  color: var(--app-warning);
}
.notice-panel.danger {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.capability-card {
  border: 1px solid var(--app-border);
  border-radius: 0.75rem;
  background: var(--app-card-bg);
  padding: 0.95rem 1rem;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}
.cap-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.cap-head h3 {
  margin: 0;
  font-size: 0.88rem;
  font-weight: 600;
}
.cap-source-note {
  font-size: 0.72rem;
  color: var(--app-muted);
  background: var(--app-surface);
  padding: 0.1rem 0.45rem;
  border-radius: 999px;
}
.cap-rows {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
}
.cap-row {
  display: grid;
  grid-template-columns: 7.5rem minmax(0, 1fr);
  gap: 0.6rem;
  align-items: start;
}
@media (max-width: 540px) {
  .cap-row {
    grid-template-columns: 1fr;
    gap: 0.3rem;
  }
}
.cap-label {
  font-size: 0.78rem;
  font-weight: 500;
  color: var(--app-muted);
  padding-top: 0.2rem;
}
.cap-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}
.cap-value {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  align-items: flex-start;
}
.cap-chip {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.2rem 0.55rem;
  border-radius: 0.45rem;
  font-size: 0.78rem;
  font-weight: 500;
  background: var(--app-surface);
  color: var(--app-text);
  border: 1px solid var(--app-border);
}
.cap-chip.warn {
  background: var(--app-warning-bg);
  color: var(--app-warning);
}
.cap-chip.danger {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.cap-target {
  color: var(--app-muted);
  font-weight: 400;
}
.mini-tag {
  font-size: 0.68rem;
  font-weight: 600;
  padding: 0.02rem 0.35rem;
  border-radius: 999px;
  text-transform: uppercase;
}
.mini-tag.warn {
  background: var(--app-warning-bg);
  color: var(--app-warning);
}
.mini-tag.danger {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.cap-reasons {
  margin: 0;
  padding-left: 1.1rem;
  font-size: 0.76rem;
  color: var(--app-muted);
}
.cap-write-list {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
}
.write-chip {
  padding: 0.45rem 0.65rem;
  border-radius: 0.5rem;
  background: var(--app-danger-bg);
  color: var(--app-danger);
  border: 1px solid color-mix(in srgb, var(--app-danger) 35%, transparent);
  font-size: 0.8rem;
}
.write-chip code.literal-target {
  font-weight: 700;
  text-decoration: underline;
}
.cap-warnings {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  padding-top: 0.55rem;
  border-top: 1px solid var(--app-border);
}
.cap-warning-item {
  padding: 0.45rem 0.65rem;
  border-radius: 0.5rem;
  background: var(--app-warning-bg);
  color: var(--app-warning);
  font-size: 0.78rem;
}
.steps-section {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}
.steps-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.steps-bar h3 {
  margin: 0;
  font-size: 0.92rem;
  font-weight: 600;
}
.yaml-toggle-btn {
  width: auto;
  margin: 0;
  padding: 0.3rem 0.65rem;
  border-radius: 0.45rem;
  border: 1px solid var(--app-border);
  background: var(--app-surface);
  color: var(--app-text);
  font-size: 0.78rem;
  cursor: pointer;
  box-shadow: none;
}
.yaml-code {
  margin: 0;
  padding: 0.85rem 1rem;
  border-radius: 0.6rem;
  border: 1px solid var(--app-border);
  background: var(--app-code-bg);
  font-size: 0.78rem;
  line-height: 1.5;
}
.step-timeline {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
}
.timeline-item {
  list-style: none;
  margin: 0;
  display: grid;
  grid-template-columns: 1.75rem minmax(0, 1fr);
  gap: 0.65rem;
}
.rail {
  display: flex;
  flex-direction: column;
  align-items: center;
}
.node-marker {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.6rem;
  height: 1.6rem;
  margin-top: 0.45rem;
  border-radius: 50%;
  border: 1.5px solid var(--app-border);
  background: var(--app-card-bg);
  color: var(--app-muted);
  font-size: 0.72rem;
  font-weight: 600;
}
.rail-line {
  flex: 1;
  width: 2px;
  margin: 0.25rem 0;
  min-height: 0.85rem;
  background: var(--app-border);
}
.parallel-group {
  margin: 0 0 0.75rem;
  padding: 0.55rem;
  border: 1px dashed var(--app-border);
  border-radius: 0.65rem;
}
.parallel-label {
  margin: 0 0 0.45rem;
  color: var(--app-muted);
  font-size: 0.72rem;
  font-weight: 600;
  text-transform: uppercase;
}
.parallel-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr));
  gap: 0.6rem;
}
.parallel-grid .step-card {
  margin: 0;
}
.step-card {
  margin: 0 0 0.75rem;
  padding: 0;
  border: 1px solid var(--app-border);
  border-radius: 0.6rem;
  background: var(--app-card-bg);
  overflow: hidden;
  box-shadow: none;
}
.step-header {
  padding: 0.55rem 0.75rem;
  background: var(--app-sidebar-bg);
  border-bottom: 1px solid var(--app-border);
}
.step-head-left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
}
.step-id {
  font-size: 0.84rem;
}
.provider-pill,
.timeout-pill {
  font-size: 0.72rem;
  padding: 0.08rem 0.45rem;
  border-radius: 999px;
  background: var(--app-surface);
  color: var(--app-muted);
  border: 1px solid var(--app-border);
}
.literal-pill {
  background: var(--app-danger-bg);
  color: var(--app-danger);
  border-color: var(--app-danger);
}
.step-meta-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
  padding: 0.4rem 0.75rem 0;
  font-size: 0.74rem;
  color: var(--app-muted);
}
.needs-chip {
  font-size: 0.72rem;
  padding: 0.02rem 0.35rem;
  border-radius: 0.3rem;
  background: var(--app-surface);
}
.step-prompt-wrap {
  padding: 0.45rem 0.75rem 0.6rem;
}
.prompt-toggle {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  width: 100%;
  margin: 0;
  padding: 0.25rem 0;
  border: 0;
  background: transparent;
  color: var(--app-text);
  font-size: 0.78rem;
  font-weight: 500;
  cursor: pointer;
  box-shadow: none;
}
.chevron {
  width: 0.85rem;
  height: 0.85rem;
  transition: transform 0.15s ease;
}
.chevron.open {
  transform: rotate(90deg);
}
.prompt-hint {
  margin-left: auto;
  font-size: 0.72rem;
  color: var(--app-muted);
}
.prompt-pre {
  margin: 0.35rem 0 0;
  padding: 0.65rem 0.75rem;
  border-radius: 0.45rem;
  background: var(--app-code-bg);
  border: 1px solid var(--app-border);
  font-size: 0.76rem;
}
.progress-panel {
  border: 1px solid var(--app-border);
  border-radius: 0.65rem;
  padding: 0.75rem 0.9rem;
  background: var(--app-surface);
}
.progress-panel.done {
  border-color: var(--app-success);
  background: var(--app-success-bg);
}
.progress-panel.error {
  border-color: var(--app-danger);
  background: var(--app-danger-bg);
}
.progress-steps {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 0.6rem 1.1rem;
}
.progress-step {
  list-style: none;
  margin: 0;
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  font-size: 0.8rem;
  color: var(--app-muted);
}
.progress-step.active {
  color: var(--app-info);
  font-weight: 600;
}
.progress-step.done {
  color: var(--app-success);
}
.progress-step.failed {
  color: var(--app-danger);
  font-weight: 600;
}
.progress-dot {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: 50%;
  background: currentColor;
}
.progress-error {
  margin: 0.55rem 0 0;
  font-size: 0.82rem;
  color: var(--app-danger);
  font-weight: 500;
}
.drawer-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.65rem;
  padding: 0.85rem 1.25rem;
  border-top: 1px solid var(--app-border);
  background: var(--app-sidebar-bg);
}
.sim-toggle {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  margin: 0;
  font-size: 0.76rem;
  color: var(--app-muted);
  cursor: pointer;
}
.sim-toggle input {
  margin: 0;
  width: 0.95rem;
  height: 0.95rem;
}
.footer-actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin-left: auto;
}
.btn-primary,
.btn-secondary,
.btn-danger {
  width: auto;
  margin: 0;
  padding: 0.48rem 0.95rem;
  border-radius: 0.5rem;
  font-size: 0.84rem;
  font-weight: 500;
  cursor: pointer;
  box-shadow: none;
}
.btn-primary {
  border: 1px solid transparent;
  background: var(--app-text);
  color: var(--app-bg);
}
.btn-secondary {
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
  color: var(--app-text);
}
.btn-danger {
  border: 1px solid var(--app-danger);
  background: var(--app-danger);
  color: var(--app-bg);
}
.btn-primary:disabled,
.btn-secondary:disabled,
.btn-danger:disabled {
  opacity: 0.48;
  cursor: not-allowed;
}
.write-confirm-dialog::backdrop {
  background: color-mix(in srgb, var(--app-text) 45%, transparent);
  backdrop-filter: blur(2px);
}
.confirm-card {
  width: min(30rem, calc(100vw - 2rem));
  padding: 0;
  margin: 0;
  border: 1px solid var(--app-border);
  border-radius: 0.75rem;
  background: var(--app-card-bg);
  box-shadow: var(--app-shadow);
  overflow: hidden;
  color: var(--app-text);
}
.confirm-body {
  padding: 1.25rem;
}
.confirm-text h3 {
  margin: 0 0 0.4rem;
  font-size: 1rem;
}
.confirm-desc {
  margin: 0 0 0.6rem;
  font-size: 0.84rem;
  color: var(--app-muted);
}
.confirm-writes {
  margin: 0 0 0.75rem;
  padding: 0.55rem 0.75rem 0.55rem 1.5rem;
  border-radius: 0.5rem;
  background: var(--app-danger-bg);
  color: var(--app-danger);
  font-size: 0.8rem;
}
.consent-label {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  margin: 0;
  font-size: 0.84rem;
  font-weight: 500;
  cursor: pointer;
}
.consent-label input {
  margin: 0.15rem 0 0;
  width: 1rem;
  height: 1rem;
  flex: none;
}
.confirm-footer {
  display: flex;
  justify-content: flex-end;
  gap: 0.5rem;
  padding: 0.8rem 1.25rem;
  border-top: 1px solid var(--app-border);
  background: var(--app-sidebar-bg);
}
</style>
