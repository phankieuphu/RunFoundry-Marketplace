<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import type { CatalogWorkflow } from '@/api/client'
import ProviderIcon from '@/components/ProviderIcon.vue'

defineProps<{
  workflows: CatalogWorkflow[]
  highlightedId: string
  actionError: string
  actionNotice: string
}>()

const emit = defineEmits<{
  openRun: [id: string]
  openUpdate: [id: string]
  fork: [id: string]
  uninstall: [id: string]
  dismissError: []
  dismissNotice: []
}>()

const openMenuId = ref('')

function uniqueProviders(wf: CatalogWorkflow): string[] {
  return [...new Set(wf.steps.map((s) => (s.uses ? 'workflow' : s.provider)).filter(Boolean))]
}

function pipelineSummary(wf: CatalogWorkflow): string {
  return wf.steps
    .map((s) => (s.uses ? `${s.id} (uses ${s.uses})` : `${s.id} (${s.provider})`))
    .join(' → ')
}

function toggleMenu(id: string) {
  openMenuId.value = openMenuId.value === id ? '' : id
}

function onDocClick(event: MouseEvent) {
  const target = event.target as HTMLElement | null
  if (openMenuId.value && !target?.closest('.wf-menu-wrap')) {
    openMenuId.value = ''
  }
}

function onKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape') openMenuId.value = ''
}

onMounted(() => {
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKeyDown)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKeyDown)
})
</script>

<template>
  <section class="catalog-view" aria-label="Workflows catalog">
    <header class="section-intro">
      <h2>Workflows Catalog</h2>
      <p>
        Live catalog from <code>GET /api/catalog</code> showing origin badges, read-only installed workflows
        (<strong>Fork to edit</strong> creates an editable copy), and server-enforced uninstall protection.
      </p>
    </header>

    <div v-if="actionError" class="alert-banner danger" role="alert">
      <span>{{ actionError }}</span>
      <button type="button" class="dismiss-btn" aria-label="Dismiss error" @click="emit('dismissError')">×</button>
    </div>

    <div v-if="actionNotice" class="alert-banner success" role="status">
      <span>{{ actionNotice }}</span>
      <button type="button" class="dismiss-btn" aria-label="Dismiss notice" @click="emit('dismissNotice')">×</button>
    </div>

    <ul class="workflow-list">
      <li
        v-for="wf in workflows"
        :key="`${wf.origin}-${wf.id}`"
        :class="['workflow-row', { highlighted: highlightedId === wf.id, quarantined: wf.origin === 'quarantined' }]"
      >
        <div class="wf-row-left">
          <div class="wf-row-info">
            <div class="wf-row-title-line">
              <strong class="workflow-name">{{ wf.id }}</strong>
              <span v-if="wf.origin === 'bundled'" class="origin-badge bundled">Bundled</span>
              <span v-else-if="wf.origin === 'user'" class="origin-badge user">Yours</span>
              <span v-else-if="wf.origin === 'installed'" class="origin-badge installed">
                Installed · v{{ wf.version }}
              </span>
              <span v-else-if="wf.origin === 'quarantined'" class="origin-badge quarantined">Quarantined</span>

              <span v-if="wf.updateAvailable" class="update-pill">Update v{{ wf.updateAvailable }}</span>
              <span v-if="wf.usedBy?.length" class="used-by-pill">Used by: {{ wf.usedBy.join(', ') }}</span>
            </div>

            <p v-if="wf.origin === 'quarantined' && wf.quarantineReason" class="wf-quarantine-note">
              Disabled: {{ wf.quarantineReason }}
            </p>
            <p v-else class="wf-row-summary">{{ pipelineSummary(wf) }}</p>
          </div>
        </div>

        <div class="wf-row-right">
          <div class="wf-provider-stack">
            <ProviderIcon v-for="p in uniqueProviders(wf)" :key="p" :provider="p" size="sm" />
          </div>

          <button
            v-if="wf.origin !== 'quarantined'"
            type="button"
            class="row-quick-btn"
            @click="emit('openRun', wf.id)"
          >
            Run
          </button>
          <button
            v-else
            type="button"
            class="row-danger-btn"
            @click="emit('uninstall', wf.id)"
          >
            Uninstall
          </button>

          <div v-if="wf.origin !== 'quarantined'" class="wf-menu-wrap">
            <button
              type="button"
              class="dots-btn"
              :aria-label="`Actions for ${wf.id}`"
              :aria-expanded="openMenuId === wf.id"
              @click="toggleMenu(wf.id)"
            >
              ⋯
            </button>
            <div v-if="openMenuId === wf.id" class="dropdown-menu">
              <button type="button" class="dropdown-item" @click="openMenuId = ''; emit('openRun', wf.id)">
                New Run
              </button>
              <template v-if="wf.origin === 'installed'">
                <button
                  v-if="wf.updateAvailable"
                  type="button"
                  class="dropdown-item accent"
                  @click="openMenuId = ''; emit('openUpdate', wf.id)"
                >
                  Update to v{{ wf.updateAvailable }}
                </button>
                <button
                  type="button"
                  class="dropdown-item"
                  @click="openMenuId = ''; emit('fork', wf.id)"
                >
                  Fork to edit
                </button>
                <button
                  type="button"
                  class="dropdown-item danger dropdown-divider"
                  @click="openMenuId = ''; emit('uninstall', wf.id)"
                >
                  Uninstall
                </button>
              </template>
            </div>
          </div>
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.catalog-view {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}
.section-intro h2 {
  margin: 0;
  font-size: 1.05rem;
}
.section-intro p {
  margin: 0.3rem 0 0;
  font-size: 0.85rem;
  color: var(--app-muted);
}
.alert-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
  padding: 0.65rem 0.9rem;
  border-radius: 0.6rem;
  font-size: 0.84rem;
}
.alert-banner.danger {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.alert-banner.success {
  background: var(--app-success-bg);
  color: var(--app-success);
}
.dismiss-btn {
  width: auto;
  margin: 0;
  padding: 0.1rem 0.45rem;
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
  box-shadow: none;
}
.workflow-list {
  list-style: none;
  margin: 0;
  padding: 0;
  border: 1px solid var(--app-border);
  border-radius: 0.75rem;
  background: var(--app-card-bg);
}
.workflow-row {
  list-style: none;
  margin: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.85rem;
  padding: 0.8rem 1rem;
  border-bottom: 1px solid var(--app-border);
}
.workflow-row:last-child {
  border-bottom: 0;
}
.workflow-row.highlighted {
  background: var(--app-accent-bg);
}
.workflow-row.quarantined {
  background: color-mix(in srgb, var(--app-danger-bg) 45%, var(--app-card-bg));
}
.wf-row-title-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
}
.origin-badge {
  padding: 0.06rem 0.5rem;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 600;
}
.origin-badge.bundled {
  background: var(--app-surface);
  color: var(--app-muted);
}
.origin-badge.user {
  background: var(--app-accent-bg);
  color: var(--app-accent);
}
.origin-badge.installed {
  background: var(--app-success-bg);
  color: var(--app-success);
}
.origin-badge.quarantined {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.update-pill {
  padding: 0.06rem 0.45rem;
  border-radius: 999px;
  font-size: 0.7rem;
  font-weight: 600;
  background: var(--app-warning-bg);
  color: var(--app-warning);
}
.used-by-pill {
  padding: 0.06rem 0.45rem;
  border-radius: 999px;
  font-size: 0.7rem;
  background: var(--app-surface);
  color: var(--app-muted);
}
.wf-row-summary {
  margin: 0.25rem 0 0;
  font-size: 0.78rem;
  color: var(--app-muted);
}
.wf-quarantine-note {
  margin: 0.25rem 0 0;
  font-size: 0.78rem;
  color: var(--app-danger);
}
.wf-row-right {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex: none;
}
.wf-provider-stack {
  display: inline-flex;
  gap: 0.25rem;
}
.row-quick-btn,
.row-danger-btn {
  width: auto;
  margin: 0;
  padding: 0.35rem 0.7rem;
  border-radius: 0.45rem;
  font-size: 0.78rem;
  cursor: pointer;
  box-shadow: none;
}
.row-quick-btn {
  border: 1px solid var(--app-border);
  background: var(--app-surface);
  color: var(--app-text);
}
.row-danger-btn {
  border: 1px solid var(--app-danger);
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.wf-menu-wrap {
  position: relative;
}
.dots-btn {
  width: 1.9rem;
  height: 1.9rem;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 0.45rem;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  box-shadow: none;
}
.dropdown-menu {
  position: absolute;
  right: 0;
  top: calc(100% + 4px);
  z-index: 30;
  min-width: 11rem;
  padding: 0.3rem;
  border-radius: 0.6rem;
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
  box-shadow: var(--app-shadow);
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.dropdown-item {
  width: 100%;
  margin: 0;
  padding: 0.45rem 0.65rem;
  border: 0;
  border-radius: 0.4rem;
  background: transparent;
  color: var(--app-text);
  font-size: 0.8rem;
  text-align: left;
  cursor: pointer;
  box-shadow: none;
}
.dropdown-item:hover {
  background: var(--app-surface-hover);
}
.dropdown-item.accent {
  color: var(--app-accent);
  font-weight: 500;
}
.dropdown-item.danger {
  color: var(--app-danger);
}
.dropdown-divider {
  border-top: 1px solid var(--app-border);
}
</style>
