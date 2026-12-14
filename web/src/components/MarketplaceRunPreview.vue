<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  api,
  errorMessage,
  writesToGitHub,
  writesToJira,
  type MarketplaceItem,
  type RunPreviewResponse,
} from '@/api/client'
import GitHubWriteNotice from '@/components/GitHubWriteNotice.vue'
import ProviderIcon from '@/components/ProviderIcon.vue'
import StateBadge from '@/components/StateBadge.vue'

const props = defineProps<{
  workflows: MarketplaceItem[]
  selectedWorkflowId: string
}>()

const emit = defineEmits<{
  'update:selectedWorkflowId': [id: string]
}>()

const writeWorkflows = computed(() =>
  props.workflows.filter(
    (w) =>
      w.capabilities.rejections.length === 0 &&
      w.steps.some((s) => writesToGitHub(s) || writesToJira(s)),
  ),
)

const currentWorkflow = computed(
  () =>
    writeWorkflows.value.find((w) => w.entry.id === props.selectedWorkflowId) ??
    writeWorkflows.value[0] ??
    props.workflows[0],
)

const githubRepo = ref('acme/payments-service')
const jiraIssue = ref('ENG-412')
const brief = ref('PR #248: retry backoff & idempotency key validation')
const allowWrites = ref(false)
const running = ref(false)
const runError = ref('')
const result = ref<RunPreviewResponse | null>(null)

const hasGitHubWrites = computed(() =>
  Boolean(currentWorkflow.value?.steps.some((s) => writesToGitHub(s))),
)
const hasJiraWrites = computed(() =>
  Boolean(currentWorkflow.value?.steps.some((s) => writesToJira(s))),
)

watch(
  () => currentWorkflow.value?.entry.id,
  () => {
    allowWrites.value = false
    result.value = null
    runError.value = ''
  },
)

async function startRun(overrideAllowWrites?: boolean) {
  const wf = currentWorkflow.value
  if (!wf || running.value) return
  if (overrideAllowWrites !== undefined) allowWrites.value = overrideAllowWrites
  running.value = true
  runError.value = ''
  try {
    result.value = await api.previewRun({
      workflowId: wf.entry.id,
      githubRepo: githubRepo.value,
      jiraIssue: jiraIssue.value,
      brief: brief.value,
      allowWrites: allowWrites.value,
    })
  } catch (e) {
    runError.value = errorMessage(e)
  } finally {
    running.value = false
  }
}
</script>

<template>
  <section class="run-preview" aria-label="New Run and Dry-Run preview">
    <header class="section-intro">
      <div>
        <h2>New Run &amp; Dry-Run Preview</h2>
        <p>
          Backed by <code>POST /api/runs/preview</code>. Installed workflows start with <strong>Allow writes</strong>
          turned off per run so rendered GitHub/Jira payloads are inspected before any live write.
        </p>
      </div>
      <label class="wf-select-wrap">
        <span>Workflow</span>
        <select
          :value="currentWorkflow?.entry.id"
          aria-label="Choose workflow"
          @change="emit('update:selectedWorkflowId', ($event.target as HTMLSelectElement).value)"
        >
          <option v-for="wf in writeWorkflows" :key="wf.entry.id" :value="wf.entry.id">
            {{ wf.entry.id }} (v{{ wf.entry.version }})
          </option>
        </select>
      </label>
    </header>

    <form v-if="currentWorkflow" class="form-card" @submit.prevent="startRun()">
      <div class="field-grid">
        <div v-if="hasGitHubWrites" class="field">
          <label for="run-gh-repo">GitHub repository</label>
          <input id="run-gh-repo" v-model="githubRepo" type="text" placeholder="owner/repo" />
        </div>
        <div v-if="hasJiraWrites" class="field">
          <label for="run-jira-issue">Jira issue key</label>
          <input id="run-jira-issue" v-model="jiraIssue" type="text" placeholder="ENG-412" />
        </div>
      </div>

      <div class="field">
        <label for="run-brief">Brief</label>
        <textarea id="run-brief" v-model="brief" rows="2"></textarea>
      </div>

      <div class="write-controls">
        <div :class="['allow-writes-card', { live: allowWrites }]">
          <label class="allow-writes-label">
            <input v-model="allowWrites" type="checkbox" />
            <div>
              <div class="allow-writes-title">
                <strong>Allow writes</strong>
                <span :class="['mode-pill', allowWrites ? 'live' : 'dry']">
                  {{ allowWrites ? 'Live writes ON' : 'Dry-run (default)' }}
                </span>
              </div>
              <p class="allow-writes-help">
                Off: GitHub and Jira writes are simulated and their exact content is shown on the run page. Turn on after you've checked it.
              </p>
            </div>
          </label>
        </div>

        <GitHubWriteNotice v-if="hasGitHubWrites" :steps="currentWorkflow.steps" :repo="githubRepo" />
      </div>

      <p v-if="runError" class="error-note" role="alert">{{ runError }}</p>

      <footer class="form-footer">
        <span class="per-run-note">Not remembered between runs</span>
        <button type="submit" class="btn-primary" :disabled="running">
          {{ running ? 'Running…' : allowWrites ? 'Start live run' : 'Start dry-run' }}
        </button>
      </footer>
    </form>

    <article v-if="result" class="result-card" aria-live="polite">
      <header class="result-head">
        <div class="result-head-left">
          <ProviderIcon :provider="result.action.startsWith('jira:') ? 'jira' : 'github'" size="sm" />
          <strong>{{ result.action }}</strong>
          <span :class="['result-mode-badge', result.allowWrites ? 'live' : 'dry']">
            {{ result.allowWrites ? 'Live write' : 'Dry-run · simulated' }}
          </span>
        </div>
        <StateBadge state="succeeded" />
      </header>
      <div class="result-body">
        <p class="result-headline">{{ result.headline }}</p>
        <div class="payload-box">
          <div v-if="result.renderedTitle" class="payload-row">
            <span class="payload-label">Title</span>
            <code>{{ result.renderedTitle }}</code>
          </div>
          <div class="payload-row">
            <span class="payload-label">Body</span>
            <pre class="payload-body">{{ result.renderedBody }}</pre>
          </div>
        </div>
        <pre v-if="result.auditLog" class="audit-log">{{ result.auditLog }}</pre>
        <div v-if="!result.allowWrites" class="result-actions">
          <span class="per-run-note">Inspected the payload? Rerun with Allow writes checked.</span>
          <button type="button" class="btn-secondary" @click="startRun(true)">
            Rerun with Allow writes ON
          </button>
        </div>
      </div>
    </article>
  </section>
</template>

<style scoped>
.run-preview {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}
.section-intro {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 0.75rem;
}
.section-intro h2 {
  margin: 0;
  font-size: 1.05rem;
}
.section-intro p {
  margin: 0.3rem 0 0;
  font-size: 0.85rem;
  color: var(--app-muted);
  max-width: 40rem;
}
.wf-select-wrap {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  margin: 0;
  font-size: 0.76rem;
  color: var(--app-muted);
}
.wf-select-wrap select {
  margin: 0;
  padding: 0.4rem 0.65rem;
  font-size: 0.84rem;
  border-radius: 0.5rem;
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
  color: var(--app-text);
}
.form-card {
  border: 1px solid var(--app-border);
  border-radius: 0.75rem;
  background: var(--app-card-bg);
  padding: 1.1rem 1.2rem;
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
}
.field-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
  gap: 0.75rem;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
}
.field label {
  margin: 0;
  font-size: 0.8rem;
  font-weight: 500;
}
.field input,
.field textarea {
  margin: 0;
  padding: 0.5rem 0.7rem;
  font-size: 0.85rem;
  border-radius: 0.5rem;
  border: 1px solid var(--app-border);
  background: var(--app-bg);
  color: var(--app-text);
}
.write-controls {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
}
.allow-writes-card {
  padding: 0.8rem 0.95rem;
  border-radius: 0.65rem;
  border: 1px solid var(--app-border);
  background: var(--app-surface);
}
.allow-writes-card.live {
  border-color: var(--app-danger);
  background: var(--app-danger-bg);
}
.allow-writes-label {
  display: flex;
  align-items: flex-start;
  gap: 0.65rem;
  margin: 0;
  cursor: pointer;
}
.allow-writes-label input {
  margin: 0.2rem 0 0;
  width: 1rem;
  height: 1rem;
  flex: none;
}
.allow-writes-title {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  font-size: 0.88rem;
}
.mode-pill {
  font-size: 0.7rem;
  font-weight: 600;
  padding: 0.05rem 0.45rem;
  border-radius: 999px;
}
.mode-pill.dry {
  background: var(--app-info-bg);
  color: var(--app-info);
}
.mode-pill.live {
  background: var(--app-danger);
  color: var(--app-bg);
}
.allow-writes-help {
  margin: 0.3rem 0 0;
  font-size: 0.8rem;
  color: var(--app-muted);
}
.error-note {
  margin: 0;
  color: var(--app-danger);
  font-size: 0.84rem;
}
.form-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-top: 0.7rem;
  border-top: 1px solid var(--app-border);
}
.per-run-note {
  font-size: 0.76rem;
  color: var(--app-muted);
}
.result-card {
  margin: 0;
  padding: 0;
  border: 1px solid var(--app-border);
  border-radius: 0.75rem;
  background: var(--app-card-bg);
  overflow: hidden;
  box-shadow: none;
}
.result-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.7rem 1rem;
  background: var(--app-sidebar-bg);
  border-bottom: 1px solid var(--app-border);
}
.result-head-left {
  display: flex;
  align-items: center;
  gap: 0.45rem;
}
.result-mode-badge {
  font-size: 0.72rem;
  font-weight: 600;
  padding: 0.08rem 0.5rem;
  border-radius: 999px;
}
.result-mode-badge.dry {
  background: var(--app-info-bg);
  color: var(--app-info);
}
.result-mode-badge.live {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.result-body {
  padding: 0.95rem 1rem;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}
.result-headline {
  margin: 0;
  font-weight: 600;
}
.payload-box {
  border: 1px solid var(--app-border);
  border-radius: 0.6rem;
  background: var(--app-code-bg);
  padding: 0.75rem 0.9rem;
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}
.payload-row {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}
.payload-label {
  font-size: 0.72rem;
  font-weight: 600;
  text-transform: uppercase;
  color: var(--app-muted);
}
.payload-body {
  margin: 0;
  padding: 0;
  background: transparent;
  font-size: 0.8rem;
}
.audit-log {
  margin: 0;
  padding: 0.55rem 0.75rem;
  border-radius: 0.5rem;
  background: var(--app-surface);
  font-size: 0.74rem;
  color: var(--app-muted);
}
.result-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
}
.btn-primary,
.btn-secondary {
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
</style>
