<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  api,
  errorMessage,
  type Capabilities,
  type CatalogWorkflow,
  type MarketplaceItem,
  type MarketplaceStatus,
  type QuarantinedEntry,
} from '@/api/client'
import MarketplaceCatalogView from '@/components/MarketplaceCatalogView.vue'
import MarketplacePreviewDrawer, { type InstallPhase } from '@/components/MarketplacePreviewDrawer.vue'
import MarketplaceRunPreview from '@/components/MarketplaceRunPreview.vue'
import MarketplaceUpdateDialog from '@/components/MarketplaceUpdateDialog.vue'
import ProviderIcon from '@/components/ProviderIcon.vue'

type ViewTab = 'marketplace' | 'workflows' | 'run-preview'
type StatusFilter = 'all' | 'installed' | 'updates' | 'available'

const activeTab = ref<ViewTab>('marketplace')
const loading = ref(true)
const loadError = ref('')
const workflows = ref<MarketplaceItem[]>([])
const quarantined = ref<QuarantinedEntry[]>([])
const catalog = ref<CatalogWorkflow[]>([])

const searchQuery = ref('')
const statusFilter = ref<StatusFilter>('all')
const selectedTags = ref<string[]>([])

const previewItem = ref<MarketplaceItem | null>(null)
const updateItem = ref<MarketplaceItem | null>(null)
const installPhase = ref<InstallPhase>('idle')
const installError = ref('')
const updatePhase = ref<InstallPhase>('idle')
const updateError = ref('')
const simulateChecksumError = ref(false)

const highlightedWorkflowId = ref('')
const catalogError = ref('')
const catalogNotice = ref('')
const runWorkflowId = ref('pr-review-to-issue')

const toast = ref<{ message: string; actionLabel?: string; actionWorkflowId?: string } | null>(null)
let toastTimer: ReturnType<typeof setTimeout> | undefined

async function loadAll() {
  loading.value = true
  loadError.value = ''
  try {
    const [mp, cat] = await Promise.all([api.listMarketplace(), api.listCatalog()])
    workflows.value = mp.workflows
    quarantined.value = mp.quarantined
    catalog.value = cat
  } catch (e) {
    loadError.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

onMounted(loadAll)

const allTags = computed(() => {
  const set = new Set<string>()
  for (const wf of workflows.value) {
    for (const tag of wf.entry.tags ?? []) set.add(tag)
  }
  return [...set].sort()
})

const statusCounts = computed(() => {
  let installed = 0
  let updates = 0
  let available = 0
  for (const item of workflows.value) {
    if (item.status === 'installed') installed++
    else if (item.status === 'update-available') updates++
    else if (item.status === 'available') available++
  }
  return { all: workflows.value.length, installed, updates, available }
})

const filteredItems = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return workflows.value.filter((item) => {
    if (statusFilter.value === 'installed' && item.status !== 'installed') return false
    if (statusFilter.value === 'updates' && item.status !== 'update-available') return false
    if (statusFilter.value === 'available' && item.status !== 'available') return false
    if (selectedTags.value.length > 0 && !selectedTags.value.every((t) => item.entry.tags.includes(t))) {
      return false
    }
    if (q) {
      const hay = [
        item.entry.id,
        item.entry.name,
        item.entry.description,
        item.entry.author,
        ...item.entry.tags,
        item.capabilities.summary,
        ...item.capabilities.providers.map((p) => p.name),
      ]
        .join(' ')
        .toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })
})

function toggleTag(tag: string) {
  selectedTags.value = selectedTags.value.includes(tag)
    ? selectedTags.value.filter((t) => t !== tag)
    : [...selectedTags.value, tag]
}

function clearFilters() {
  searchQuery.value = ''
  statusFilter.value = 'all'
  selectedTags.value = []
}

function showToast(message: string, actionLabel?: string, actionWorkflowId?: string) {
  clearTimeout(toastTimer)
  toast.value = { message, actionLabel, actionWorkflowId }
  toastTimer = setTimeout(() => {
    toast.value = null
  }, 6000)
}

async function openPreview(id: string) {
  installPhase.value = 'idle'
  installError.value = ''
  previewItem.value = workflows.value.find((w) => w.entry.id === id) ?? null
  try {
    previewItem.value = await api.getMarketplaceItem(id)
  } catch (e) {
    installError.value = errorMessage(e)
  }
}

function closePreview() {
  previewItem.value = null
  installPhase.value = 'idle'
  installError.value = ''
}

async function openUpdate(id: string) {
  previewItem.value = null
  updatePhase.value = 'idle'
  updateError.value = ''
  try {
    updateItem.value = await api.getMarketplaceItem(id)
  } catch (e) {
    showToast(`Could not load update details: ${errorMessage(e)}`)
  }
}

function closeUpdate() {
  updateItem.value = null
  updatePhase.value = 'idle'
  updateError.value = ''
}

async function runInstall(id: string) {
  installError.value = ''
  installPhase.value = 'downloading'
  await new Promise((r) => setTimeout(r, 220))
  installPhase.value = 'verifying'
  try {
    const installed = await api.install(id, simulateChecksumError.value)
    installPhase.value = 'checking'
    await new Promise((r) => setTimeout(r, 180))
    await loadAll()
    previewItem.value = installed
    installPhase.value = 'installed'
    showToast(`Installed ${installed.entry.name} v${installed.entry.version}`, 'Open in Workflows', id)
  } catch (e) {
    installPhase.value = 'checksum-failed'
    installError.value = errorMessage(e)
  }
}

async function runUpdate(id: string, confirmed: boolean) {
  updateError.value = ''
  updatePhase.value = 'downloading'
  try {
    const updated = await api.update(id, confirmed)
    updatePhase.value = 'installed'
    updateItem.value = null
    await loadAll()
    showToast(`Updated ${updated.entry.name} to v${updated.entry.version}`, 'Open in Workflows', id)
  } catch (e) {
    updatePhase.value = 'idle'
    updateError.value = errorMessage(e)
  }
}

async function uninstallWorkflow(id: string) {
  catalogError.value = ''
  catalogNotice.value = ''
  try {
    await api.uninstall(id)
    if (previewItem.value?.entry.id === id) closePreview()
    await loadAll()
    showToast(`Uninstalled ${id}.`)
  } catch (e) {
    const msg = errorMessage(e)
    catalogError.value = msg
    showToast(msg)
  }
}

async function forkWorkflow(id: string) {
  catalogError.value = ''
  try {
    const forked = await api.fork(id)
    await loadAll()
    highlightedWorkflowId.value = forked.id
    catalogNotice.value = `Forked "${id}" as editable workflow "${forked.id}" (origin: Yours).`
  } catch (e) {
    catalogError.value = errorMessage(e)
  }
}

async function reinstallQuarantined(entry: QuarantinedEntry) {
  if (!entry.canReinstall) return
  await openPreview(entry.id)
  await runInstall(entry.id)
}

async function resetDemo() {
  try {
    await api.resetDemo()
    await loadAll()
    showToast('Demo state reset on backend.')
  } catch (e) {
    showToast(errorMessage(e))
  }
}

function openInWorkflows(id: string) {
  previewItem.value = null
  toast.value = null
  highlightedWorkflowId.value = id
  activeTab.value = 'workflows'
}

function openRunPreview(id: string) {
  runWorkflowId.value = id
  activeTab.value = 'run-preview'
}

function statusPillLabel(status: MarketplaceStatus): string {
  switch (status) {
    case 'installed':
      return 'Installed'
    case 'update-available':
      return 'Update available'
    case 'conflict':
      return 'Conflict'
    case 'incompatible':
      return 'Incompatible'
    case 'quarantined':
      return 'Quarantined'
    default:
      return 'Available'
  }
}

function missingProviderLabel(caps: Capabilities): string {
  const missing = caps.providers.filter((p) => p.missing).map((p) => p.name)
  return missing.length ? `needs ${missing.join(', ')}` : 'incompatible'
}
</script>

<template>
  <div class="mp-page">
    <nav class="view-tabs" aria-label="Marketplace sections">
      <button type="button" :class="['view-tab', { active: activeTab === 'marketplace' }]" @click="activeTab = 'marketplace'">
        Marketplace <span class="tab-count">{{ workflows.length }}</span>
      </button>
      <button type="button" :class="['view-tab', { active: activeTab === 'workflows' }]" @click="activeTab = 'workflows'">
        Workflows <span class="tab-count">{{ catalog.length }}</span>
      </button>
      <button type="button" :class="['view-tab', { active: activeTab === 'run-preview' }]" @click="activeTab = 'run-preview'">
        New Run &amp; Dry-Run
      </button>
      <button type="button" class="reset-btn" @click="resetDemo">Reset demo data</button>
    </nav>

    <template v-if="activeTab === 'marketplace'">
      <header class="mp-header">
        <h1>Workflow Marketplace</h1>
        <p class="mp-subtitle">
          Browse community workflows, inspect YAML-computed capabilities and prompts, and install read-only copies.
        </p>
      </header>

      <section class="filters-bar" aria-label="Filter workflows">
        <div class="search-row">
          <div class="search-input-wrap">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <circle cx="11" cy="11" r="8" />
              <path d="m21 21-4.3-4.3" />
            </svg>
            <input
              v-model="searchQuery"
              type="search"
              class="search-input"
              placeholder="Search workflows by name, author, tag, or provider…"
              aria-label="Search marketplace workflows"
            />
          </div>
          <div class="status-filters" role="group" aria-label="Filter by status">
            <button type="button" :class="['filter-pill', { active: statusFilter === 'all' }]" @click="statusFilter = 'all'">
              All ({{ statusCounts.all }})
            </button>
            <button type="button" :class="['filter-pill', { active: statusFilter === 'installed' }]" @click="statusFilter = 'installed'">
              Installed ({{ statusCounts.installed }})
            </button>
            <button type="button" :class="['filter-pill', { active: statusFilter === 'updates' }]" @click="statusFilter = 'updates'">
              Updates ({{ statusCounts.updates }})
            </button>
            <button type="button" :class="['filter-pill', { active: statusFilter === 'available' }]" @click="statusFilter = 'available'">
              Available ({{ statusCounts.available }})
            </button>
          </div>
        </div>

        <div class="tag-row">
          <span class="tag-row-label">Tags:</span>
          <button
            v-for="tag in allTags"
            :key="tag"
            type="button"
            :class="['tag-chip', { active: selectedTags.includes(tag) }]"
            @click="toggleTag(tag)"
          >
            {{ tag }}
          </button>
          <button v-if="selectedTags.length || searchQuery || statusFilter !== 'all'" type="button" class="clear-link" @click="clearFilters">
            Clear
          </button>
        </div>
      </section>

      <section v-if="loading" class="card-grid" aria-busy="true">
        <div v-for="n in 6" :key="n" class="mp-card skeleton-card">
          <div class="skel-line wide"></div>
          <div class="skel-line short"></div>
          <div class="skel-line"></div>
        </div>
      </section>

      <section v-else-if="loadError" class="state-panel error" role="alert">
        <h2>Marketplace backend unreachable</h2>
        <p>{{ loadError }}</p>
        <button type="button" class="btn-primary" @click="loadAll">Retry</button>
      </section>

      <section v-else-if="filteredItems.length === 0" class="state-panel">
        <h2>No matching workflows</h2>
        <p>Try clearing your search query, status filter, or selected tags.</p>
        <button type="button" class="btn-secondary" @click="clearFilters">Clear filters</button>
      </section>

      <section v-else class="card-grid">
        <article
          v-for="item in filteredItems"
          :key="item.entry.id"
          :class="['mp-card', item.status]"
          @click="openPreview(item.entry.id)"
        >
          <div class="card-top">
            <div>
              <div class="card-title-row">
                <h2 class="card-title">{{ item.entry.name }}</h2>
                <span class="card-version">v{{ item.entry.version }}</span>
              </div>
              <p class="card-author">by {{ item.entry.author }} · <code>{{ item.entry.id }}</code></p>
            </div>
            <span :class="['status-pill', item.status]">{{ statusPillLabel(item.status) }}</span>
          </div>

          <p class="card-desc">{{ item.entry.description }}</p>

          <div class="card-tags">
            <span v-for="tag in item.entry.tags" :key="tag" class="mini-tag">{{ tag }}</span>
          </div>

          <div class="card-cap-bar">
            <div class="provider-icons">
              <ProviderIcon v-for="p in item.capabilities.providers" :key="p.name" :provider="p.name" size="sm" />
            </div>
            <span :class="['cap-summary', { 'has-writes': item.capabilities.writes.length > 0 }]">
              {{ item.capabilities.summary }}
            </span>
          </div>

          <footer class="card-footer" @click.stop>
            <button type="button" class="btn-link" @click="openPreview(item.entry.id)">Preview</button>
            <div>
              <button v-if="item.status === 'installed'" type="button" class="btn-secondary" @click="openInWorkflows(item.entry.id)">
                Open
              </button>
              <button v-else-if="item.status === 'update-available'" type="button" class="btn-accent" @click="openUpdate(item.entry.id)">
                Update ({{ item.installedVersion }} → {{ item.entry.version }})
              </button>
              <button
                v-else-if="item.status === 'conflict'"
                type="button"
                class="btn-disabled"
                disabled
                :title="`A ${item.conflictWith ?? 'bundled'} workflow already uses '${item.entry.id}'`"
              >
                Conflict
              </button>
              <button
                v-else-if="item.status === 'incompatible'"
                type="button"
                class="btn-disabled"
                disabled
                :title="missingProviderLabel(item.capabilities)"
              >
                Incompatible ({{ missingProviderLabel(item.capabilities) }})
              </button>
              <button v-else-if="item.status === 'quarantined'" type="button" class="btn-danger-outline" @click="uninstallWorkflow(item.entry.id)">
                Uninstall
              </button>
              <button v-else type="button" class="btn-primary" @click="openPreview(item.entry.id)">
                Install
              </button>
            </div>
          </footer>
        </article>
      </section>

      <!-- Problems / Quarantine list -->
      <section v-if="quarantined.length > 0 && !loading" class="problems-section" aria-label="Quarantined workflows">
        <div class="problems-head">
          <h2>Problems ({{ quarantined.length }})</h2>
          <p>Quarantined workflows failed startup verification and were left out of the catalog.</p>
        </div>
        <ul class="problems-list">
          <li v-for="entry in quarantined" :key="entry.id" class="problem-row">
            <div class="problem-info">
              <div class="problem-title-line">
                <strong>{{ entry.id }}</strong>
                <span class="card-version">v{{ entry.version }}</span>
                <span class="reason-badge">{{ entry.reasonLabel }}</span>
              </div>
              <p class="problem-detail">{{ entry.detail }}</p>
              <p v-if="entry.sha256 && entry.expectedSha256" class="problem-hashes">
                Found <code>{{ entry.sha256 }}</code> · Expected <code>{{ entry.expectedSha256 }}</code>
              </p>
            </div>
            <div class="problem-actions">
              <button v-if="entry.canReinstall" type="button" class="btn-secondary" @click="reinstallQuarantined(entry)">
                Reinstall
              </button>
              <button type="button" class="btn-danger-outline" @click="uninstallWorkflow(entry.id)">
                Uninstall
              </button>
            </div>
          </li>
        </ul>
      </section>
    </template>

    <MarketplaceCatalogView
      v-else-if="activeTab === 'workflows'"
      :workflows="catalog"
      :highlighted-id="highlightedWorkflowId"
      :action-error="catalogError"
      :action-notice="catalogNotice"
      @open-run="openRunPreview"
      @open-update="openUpdate"
      @fork="forkWorkflow"
      @uninstall="uninstallWorkflow"
      @dismiss-error="catalogError = ''"
      @dismiss-notice="catalogNotice = ''"
    />

    <MarketplaceRunPreview
      v-else
      :workflows="workflows"
      :selected-workflow-id="runWorkflowId"
      @update:selected-workflow-id="(id) => (runWorkflowId = id)"
    />

    <MarketplacePreviewDrawer
      :open="Boolean(previewItem)"
      :item="previewItem"
      :install-phase="installPhase"
      :install-error="installError"
      :simulate-checksum-error="simulateChecksumError"
      @close="closePreview"
      @install="runInstall"
      @open-update="openUpdate"
      @open-in-workflows="openInWorkflows"
      @uninstall="uninstallWorkflow"
      @update:simulate-checksum-error="(v) => (simulateChecksumError = v)"
    />

    <MarketplaceUpdateDialog
      :open="Boolean(updateItem)"
      :item="updateItem"
      :update-phase="updatePhase"
      :update-error="updateError"
      @close="closeUpdate"
      @confirm-update="runUpdate"
    />

    <div v-if="toast" class="toast" role="status" aria-live="polite">
      <span>{{ toast.message }}</span>
      <button
        v-if="toast.actionLabel && toast.actionWorkflowId"
        type="button"
        class="toast-action"
        @click="openInWorkflows(toast.actionWorkflowId)"
      >
        {{ toast.actionLabel }}
      </button>
      <button type="button" class="toast-close" aria-label="Dismiss" @click="toast = null">×</button>
    </div>
  </div>
</template>

<style scoped>
.mp-page {
  max-width: 66rem;
  margin: 0 auto;
  padding: 1.25rem 1.25rem 4rem;
  display: flex;
  flex-direction: column;
  gap: 1.15rem;
}
.view-tabs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
  border-bottom: 1px solid var(--app-border);
  padding-bottom: 0.5rem;
}
.view-tab {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  width: auto;
  margin: 0;
  padding: 0.42rem 0.8rem;
  border: 1px solid transparent;
  border-radius: 0.5rem;
  background: transparent;
  color: var(--app-muted);
  font-size: 0.84rem;
  font-weight: 500;
  cursor: pointer;
  box-shadow: none;
}
.view-tab.active {
  background: var(--app-surface);
  border-color: var(--app-border);
  color: var(--app-text);
  font-weight: 600;
}
.tab-count {
  font-size: 0.72rem;
  padding: 0.02rem 0.4rem;
  border-radius: 999px;
  background: var(--app-card-bg);
  border: 1px solid var(--app-border);
}
.reset-btn {
  margin: 0 0 0 auto;
  width: auto;
  padding: 0.32rem 0.65rem;
  border-radius: 0.45rem;
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
  color: var(--app-muted);
  font-size: 0.78rem;
  cursor: pointer;
  box-shadow: none;
}
.mp-header h1 {
  margin: 0;
  font-size: 1.35rem;
}
.mp-subtitle {
  margin: 0.25rem 0 0;
  font-size: 0.88rem;
  color: var(--app-muted);
}
.filters-bar {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
}
.search-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.65rem;
}
.search-input-wrap {
  position: relative;
  flex: 1 1 16rem;
}
.search-input-wrap svg {
  position: absolute;
  left: 0.75rem;
  top: 50%;
  transform: translateY(-50%);
  width: 0.95rem;
  height: 0.95rem;
  color: var(--app-muted);
  pointer-events: none;
}
.search-input {
  width: 100%;
  margin: 0;
  padding: 0.48rem 0.75rem 0.48rem 2.2rem;
  border-radius: 0.55rem;
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
  background-image: none;
  color: var(--app-text);
  font-size: 0.86rem;
}
.status-filters,
.tag-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
}
.tag-row-label {
  font-size: 0.78rem;
  color: var(--app-muted);
}
.filter-pill,
.tag-chip {
  width: auto;
  margin: 0;
  padding: 0.32rem 0.68rem;
  border-radius: 999px;
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
  color: var(--app-muted);
  font-size: 0.78rem;
  cursor: pointer;
  box-shadow: none;
}
.filter-pill.active,
.tag-chip.active {
  background: var(--app-accent-bg);
  border-color: var(--app-accent);
  color: var(--app-accent);
  font-weight: 600;
}
.clear-link {
  width: auto;
  margin: 0;
  padding: 0.2rem 0.45rem;
  border: 0;
  background: transparent;
  color: var(--app-accent);
  font-size: 0.78rem;
  cursor: pointer;
  box-shadow: none;
}
.card-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.9rem;
}
@media (max-width: 820px) {
  .card-grid {
    grid-template-columns: 1fr;
  }
}
.mp-card {
  margin: 0;
  padding: 1rem 1.05rem 0.85rem;
  border: 1px solid var(--app-border);
  border-radius: 0.75rem;
  background: var(--app-card-bg);
  box-shadow: var(--app-shadow-sm);
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
  cursor: pointer;
}
.mp-card:hover {
  border-color: var(--app-accent);
}
.card-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.6rem;
}
.card-title-row {
  display: flex;
  align-items: center;
  gap: 0.4rem;
}
.card-title {
  margin: 0;
  font-size: 0.98rem;
}
.card-version {
  font-size: 0.72rem;
  padding: 0.05rem 0.42rem;
  border-radius: 999px;
  background: var(--app-surface);
  color: var(--app-muted);
}
.card-author {
  margin: 0.2rem 0 0;
  font-size: 0.76rem;
  color: var(--app-muted);
}
.status-pill {
  flex: none;
  padding: 0.12rem 0.55rem;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 600;
}
.status-pill.available {
  background: var(--app-surface);
  color: var(--app-muted);
}
.status-pill.installed {
  background: var(--app-success-bg);
  color: var(--app-success);
}
.status-pill.update-available {
  background: var(--app-info-bg);
  color: var(--app-info);
}
.status-pill.conflict,
.status-pill.incompatible {
  background: var(--app-warning-bg);
  color: var(--app-warning);
}
.status-pill.quarantined {
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.card-desc {
  margin: 0;
  font-size: 0.84rem;
  color: var(--app-muted);
  flex: 1;
}
.card-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 0.3rem;
}
.mini-tag {
  font-size: 0.71rem;
  padding: 0.06rem 0.45rem;
  border-radius: 999px;
  background: var(--app-surface);
  color: var(--app-muted);
}
.card-cap-bar {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  padding: 0.45rem 0.6rem;
  border-radius: 0.5rem;
  background: var(--app-surface);
  font-size: 0.76rem;
}
.provider-icons {
  display: inline-flex;
  gap: 0.25rem;
}
.cap-summary {
  color: var(--app-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cap-summary.has-writes {
  color: var(--app-danger);
  font-weight: 500;
}
.card-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-top: 0.6rem;
  border-top: 1px solid var(--app-border);
  background: transparent;
}
.state-panel {
  border: 1px solid var(--app-border);
  border-radius: 0.75rem;
  padding: 2rem;
  text-align: center;
}
.problems-section {
  border: 1px solid color-mix(in srgb, var(--app-danger) 40%, var(--app-border));
  border-radius: 0.75rem;
  background: var(--app-card-bg);
  overflow: hidden;
}
.problems-head {
  padding: 0.9rem 1.05rem;
  background: var(--app-danger-bg);
}
.problems-head h2 {
  margin: 0;
  font-size: 0.96rem;
  color: var(--app-danger);
}
.problems-head p {
  margin: 0.25rem 0 0;
  font-size: 0.8rem;
}
.problems-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.problem-row {
  list-style: none;
  margin: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.85rem 1.05rem;
  border-bottom: 1px solid var(--app-border);
}
.problem-row:last-child {
  border-bottom: 0;
}
.problem-title-line {
  display: flex;
  align-items: center;
  gap: 0.45rem;
}
.reason-badge {
  padding: 0.08rem 0.5rem;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 600;
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.problem-detail,
.problem-hashes {
  margin: 0.25rem 0 0;
  font-size: 0.8rem;
  color: var(--app-muted);
}
.problem-actions {
  display: flex;
  gap: 0.45rem;
}
.btn-primary,
.btn-secondary,
.btn-accent,
.btn-danger-outline,
.btn-disabled,
.btn-link {
  width: auto;
  margin: 0;
  padding: 0.38rem 0.8rem;
  border-radius: 0.48rem;
  font-size: 0.8rem;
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
.btn-accent {
  border: 1px solid transparent;
  background: var(--app-accent);
  color: var(--app-bg);
}
.btn-danger-outline {
  border: 1px solid var(--app-danger);
  background: var(--app-danger-bg);
  color: var(--app-danger);
}
.btn-disabled {
  border: 1px solid var(--app-border);
  background: var(--app-surface);
  color: var(--app-muted);
  cursor: not-allowed;
  opacity: 0.7;
}
.btn-link {
  border: 0;
  background: transparent;
  color: var(--app-accent);
}
.skeleton-card {
  min-height: 11rem;
}
.skel-line {
  height: 0.9rem;
  border-radius: 0.4rem;
  background: var(--app-surface);
}
.skel-line.wide {
  width: 65%;
}
.skel-line.short {
  width: 40%;
}
.toast {
  position: fixed;
  right: 1.25rem;
  bottom: 1.25rem;
  z-index: 70;
  display: flex;
  align-items: center;
  gap: 0.65rem;
  padding: 0.7rem 0.95rem;
  border-radius: 0.65rem;
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
  box-shadow: var(--app-shadow);
  font-size: 0.84rem;
}
.toast-action {
  width: auto;
  margin: 0;
  padding: 0.28rem 0.65rem;
  border-radius: 0.4rem;
  border: 1px solid var(--app-accent);
  background: var(--app-accent-bg);
  color: var(--app-accent);
  font-size: 0.78rem;
  cursor: pointer;
  box-shadow: none;
}
.toast-close {
  width: auto;
  margin: 0;
  padding: 0.1rem 0.35rem;
  border: 0;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  box-shadow: none;
}
</style>
