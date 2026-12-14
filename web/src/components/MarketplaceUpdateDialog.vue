<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  capabilityLabel,
  diffCapabilities,
  diffStepPrompts,
  isWriteCapabilityKey,
  type MarketplaceItem,
} from '@/api/client'
import ProviderIcon from '@/components/ProviderIcon.vue'
import type { InstallPhase } from './MarketplacePreviewDrawer.vue'

const props = defineProps<{
  open: boolean
  item: MarketplaceItem | null
  updatePhase: InstallPhase
  updateError: string
}>()

const emit = defineEmits<{
  close: []
  confirmUpdate: [id: string, confirmed: boolean]
}>()

const dialogEl = ref<HTMLDialogElement>()
const reconfirmChecked = ref(false)
const openStepDiffs = ref<Record<string, boolean>>({})

const capDiff = computed(() => {
  if (!props.item?.previousVersion) return null
  return diffCapabilities(props.item.previousVersion.capabilities, props.item.capabilities.flat)
})

const promptDiffs = computed(() => {
  if (!props.item?.previousVersion) return []
  return diffStepPrompts(props.item.previousVersion.steps, props.item.steps)
})

const isBusy = computed(
  () =>
    props.updatePhase === 'downloading' ||
    props.updatePhase === 'verifying' ||
    props.updatePhase === 'checking',
)

const canSubmit = computed(() => {
  if (isBusy.value || !capDiff.value) return false
  if (capDiff.value.widened && !reconfirmChecked.value) return false
  return true
})

function toggleStepDiff(stepId: string) {
  openStepDiffs.value = { ...openStepDiffs.value, [stepId]: !openStepDiffs.value[stepId] }
}

watch(
  () => props.open,
  (open) => {
    const el = dialogEl.value
    if (!el) return
    if (open) {
      reconfirmChecked.value = false
      openStepDiffs.value = {}
      if (!el.open) el.showModal()
    } else if (el.open) {
      el.close()
    }
  },
  { flush: 'post' },
)
</script>

<template>
  <dialog
    ref="dialogEl"
    class="update-dialog"
    aria-labelledby="update-dialog-title"
    @cancel.prevent="!isBusy && emit('close')"
    @click.self="!isBusy && emit('close')"
  >
    <article v-if="item && capDiff" class="update-card">
      <header class="update-head">
        <div>
          <h3 id="update-dialog-title">Update {{ item.entry.name }}</h3>
          <p class="version-change">
            <code>v{{ item.installedVersion }}</code>
            <span aria-hidden="true">→</span>
            <code class="next-ver">v{{ item.entry.version }}</code>
            <span>· {{ item.entry.id }}</span>
          </p>
        </div>
        <button type="button" class="icon-button" aria-label="Close update dialog" :disabled="isBusy" @click="emit('close')">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
      </header>

      <div class="update-body">
        <section class="diff-section">
          <div class="section-head">
            <h4>Capability changes</h4>
            <span v-if="capDiff.widened" class="widened-pill">Permissions expanded · re-confirmation required</span>
            <span v-else class="subset-pill">No new permissions</span>
          </div>

          <ul class="cap-diff-list">
            <li v-for="cap in capDiff.added" :key="`add-${cap}`" class="cap-diff-item added">
              <span class="diff-sign">+</span>
              <span class="cap-name">
                <strong>{{ capabilityLabel(cap) }}</strong>
                <code class="cap-key">{{ cap }}</code>
              </span>
              <span class="badge-new">new</span>
              <span v-if="isWriteCapabilityKey(cap)" class="badge-write">write</span>
            </li>
            <li v-for="cap in capDiff.removed" :key="`rem-${cap}`" class="cap-diff-item removed">
              <span class="diff-sign">−</span>
              <span class="cap-name">
                <span>{{ capabilityLabel(cap) }}</span>
                <code class="cap-key">{{ cap }}</code>
              </span>
              <span class="badge-removed">removed</span>
            </li>
            <li v-for="cap in capDiff.unchanged" :key="`same-${cap}`" class="cap-diff-item unchanged">
              <span class="diff-sign">·</span>
              <span class="cap-name">
                <span>{{ capabilityLabel(cap) }}</span>
                <code class="cap-key">{{ cap }}</code>
              </span>
              <span class="badge-unchanged">unchanged</span>
            </li>
          </ul>
        </section>

        <section v-if="promptDiffs.length" class="diff-section">
          <div class="section-head">
            <h4>Prompt &amp; step diff</h4>
            <span class="hint-text">Click a step to inspect unified diff</span>
          </div>
          <div class="step-diff-list">
            <div v-for="step in promptDiffs" :key="step.stepId" class="step-diff-card">
              <button
                type="button"
                class="step-diff-toggle"
                :aria-expanded="Boolean(openStepDiffs[step.stepId])"
                @click="toggleStepDiff(step.stepId)"
              >
                <svg :class="['chevron', { open: openStepDiffs[step.stepId] }]" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="m9 18 6-6-6-6" />
                </svg>
                <ProviderIcon :provider="step.provider" size="sm" />
                <strong>{{ step.stepId }}</strong>
                <span :class="['step-status-pill', step.status]">{{ step.status }}</span>
              </button>
              <pre v-if="openStepDiffs[step.stepId]" class="unified-diff"><template v-for="(line, idx) in step.lines" :key="idx"><span :class="['diff-line', line.kind]">{{ line.kind === 'add' ? '+ ' : line.kind === 'del' ? '- ' : '  ' }}{{ line.text }}
</span></template></pre>
            </div>
          </div>
        </section>

        <p v-if="updateError" class="update-error" role="alert">{{ updateError }}</p>

        <div v-if="capDiff.widened" class="reconfirm-box">
          <label class="reconfirm-label">
            <input v-model="reconfirmChecked" type="checkbox" :disabled="isBusy" />
            <span>
              I reviewed the new capabilities ({{ capDiff.added.join(', ') }}) and confirm updating
              <strong>{{ item.entry.id }}</strong> to v{{ item.entry.version }}.
            </span>
          </label>
        </div>
      </div>

      <footer class="update-footer">
        <button type="button" class="btn-secondary" :disabled="isBusy" @click="emit('close')">Cancel</button>
        <button
          type="button"
          class="btn-primary"
          :disabled="!canSubmit"
          :aria-busy="isBusy"
          @click="emit('confirmUpdate', item.entry.id, reconfirmChecked || !capDiff.widened)"
        >
          {{ isBusy ? 'Updating…' : `Update to v${item.entry.version}` }}
        </button>
      </footer>
    </article>
  </dialog>
</template>

<style scoped>
.update-dialog::backdrop {
  background: color-mix(in srgb, var(--app-text) 45%, transparent);
  backdrop-filter: blur(2px);
}
.update-card {
  width: min(40rem, calc(100vw - 2rem));
  max-height: calc(100vh - 3rem);
  display: flex;
  flex-direction: column;
  padding: 0;
  margin: 0;
  border: 1px solid var(--app-border);
  border-radius: 0.75rem;
  background: var(--app-card-bg);
  box-shadow: var(--app-shadow);
  color: var(--app-text);
  overflow: hidden;
}
.update-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 1rem 1.25rem;
  border-bottom: 1px solid var(--app-border);
  background: var(--app-sidebar-bg);
}
.update-head h3 {
  margin: 0;
  font-size: 1.05rem;
}
.version-change {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  margin: 0.3rem 0 0;
  font-size: 0.82rem;
  color: var(--app-muted);
}
.version-change code.next-ver {
  background: var(--app-success-bg);
  color: var(--app-success);
  font-weight: 600;
}
.update-body {
  flex: 1;
  overflow-y: auto;
  padding: 1rem 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 1.1rem;
}
.diff-section {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}
.section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.4rem;
}
.section-head h4 {
  margin: 0;
  font-size: 0.88rem;
}
.widened-pill {
  font-size: 0.72rem;
  font-weight: 600;
  padding: 0.1rem 0.5rem;
  border-radius: 999px;
  background: var(--app-warning-bg);
  color: var(--app-warning);
}
.subset-pill {
  font-size: 0.72rem;
  padding: 0.1rem 0.5rem;
  border-radius: 999px;
  background: var(--app-success-bg);
  color: var(--app-success);
}
.hint-text {
  font-size: 0.75rem;
  color: var(--app-muted);
}
.cap-diff-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
}
.cap-diff-item {
  list-style: none;
  margin: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.45rem;
  padding: 0.45rem 0.7rem;
  border-radius: 0.5rem;
  font-size: 0.82rem;
  border: 1px solid var(--app-border);
}
.cap-diff-item.added {
  background: var(--app-success-bg);
  color: var(--app-success);
}
.cap-diff-item.removed {
  background: var(--app-surface);
  color: var(--app-muted);
  text-decoration: line-through;
}
.cap-diff-item.unchanged {
  color: var(--app-muted);
}
.diff-sign {
  font-family: ui-monospace, monospace;
  font-weight: 700;
  width: 0.8rem;
}
.cap-name {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
}
.cap-key {
  font-size: 0.73rem;
}
.badge-new,
.badge-write,
.badge-removed,
.badge-unchanged {
  font-size: 0.68rem;
  font-weight: 600;
  padding: 0.05rem 0.4rem;
  border-radius: 999px;
  text-transform: uppercase;
}
.badge-new {
  margin-left: auto;
  background: var(--app-success);
  color: var(--app-bg);
}
.badge-write {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.badge-removed {
  margin-left: auto;
  background: var(--app-surface-hover);
  color: var(--app-muted);
}
.badge-unchanged {
  margin-left: auto;
  color: var(--app-muted);
}
.step-diff-list {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}
.step-diff-card {
  border: 1px solid var(--app-border);
  border-radius: 0.55rem;
  overflow: hidden;
}
.step-diff-toggle {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  width: 100%;
  margin: 0;
  padding: 0.5rem 0.7rem;
  border: 0;
  background: var(--app-sidebar-bg);
  color: var(--app-text);
  font-size: 0.82rem;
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
.step-status-pill {
  margin-left: auto;
  font-size: 0.7rem;
  font-weight: 600;
  padding: 0.05rem 0.45rem;
  border-radius: 999px;
  text-transform: capitalize;
}
.step-status-pill.added {
  background: var(--app-success-bg);
  color: var(--app-success);
}
.step-status-pill.changed {
  background: var(--app-warning-bg);
  color: var(--app-warning);
}
.step-status-pill.removed {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.step-status-pill.unchanged {
  background: var(--app-surface);
  color: var(--app-muted);
}
.unified-diff {
  margin: 0;
  padding: 0.6rem 0.75rem;
  border-top: 1px solid var(--app-border);
  background: var(--app-code-bg);
  font-size: 0.75rem;
}
.diff-line {
  display: block;
}
.diff-line.add {
  background: var(--app-success-bg);
  color: var(--app-success);
}
.diff-line.del {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.diff-line.context {
  color: var(--app-muted);
}
.update-error {
  margin: 0;
  padding: 0.55rem 0.75rem;
  border-radius: 0.5rem;
  background: var(--app-danger-bg);
  color: var(--app-danger);
  font-size: 0.82rem;
}
.reconfirm-box {
  padding: 0.75rem 0.9rem;
  border-radius: 0.6rem;
  background: var(--app-warning-bg);
}
.reconfirm-label {
  display: flex;
  align-items: flex-start;
  gap: 0.55rem;
  margin: 0;
  font-size: 0.83rem;
  cursor: pointer;
}
.reconfirm-label input {
  margin: 0.15rem 0 0;
  width: 1rem;
  height: 1rem;
  flex: none;
}
.update-footer {
  display: flex;
  justify-content: flex-end;
  gap: 0.5rem;
  padding: 0.8rem 1.25rem;
  border-top: 1px solid var(--app-border);
  background: var(--app-sidebar-bg);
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
.btn-primary:disabled,
.btn-secondary:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.btn-secondary {
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
  color: var(--app-text);
}
</style>
