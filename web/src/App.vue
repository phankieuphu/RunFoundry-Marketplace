<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import MarketplaceView from './views/MarketplaceView.vue'

const THEME_KEY = 'runfoundry-marketplace-theme'
const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')
const theme = ref<'light' | 'dark'>(readInitialTheme())

function readInitialTheme(): 'light' | 'dark' {
  try {
    const saved = localStorage.getItem(THEME_KEY)
    if (saved === 'light' || saved === 'dark') return saved
  } catch {
    // ignore storage errors
  }
  return darkQuery.matches ? 'dark' : 'light'
}

function applyTheme(next: 'light' | 'dark', persist = false) {
  theme.value = next
  document.documentElement.setAttribute('data-theme', next)
  if (persist) {
    try {
      localStorage.setItem(THEME_KEY, next)
    } catch {
      // ignore
    }
  }
}

function toggleTheme() {
  applyTheme(theme.value === 'dark' ? 'light' : 'dark', true)
}

function onSystemThemeChange(event: MediaQueryListEvent) {
  try {
    if (localStorage.getItem(THEME_KEY)) return
  } catch {
    // ignore
  }
  applyTheme(event.matches ? 'dark' : 'light', false)
}

onMounted(() => {
  applyTheme(theme.value)
  darkQuery.addEventListener('change', onSystemThemeChange)
})

onBeforeUnmount(() => {
  darkQuery.removeEventListener('change', onSystemThemeChange)
})
</script>

<template>
  <div class="app-shell">
    <header class="app-topbar">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M3 9 5 4h14l2 5" />
            <path d="M3 9a3 3 0 0 0 6 0 3 3 0 0 0 6 0 3 3 0 0 0 6 0" />
            <path d="M5 12v7a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-7" />
          </svg>
        </span>
        <span class="brand-name">RunFoundry</span>
        <span class="brand-sep" aria-hidden="true">/</span>
        <span class="brand-sub">Marketplace</span>
      </div>

      <div class="topbar-right">
        <a href="/index.json" target="_blank" rel="noopener noreferrer" class="index-link">
          index.json
        </a>
        <button
          type="button"
          class="icon-button"
          :title="theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'"
          :aria-label="theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'"
          @click="toggleTheme"
        >
          <svg v-if="theme === 'dark'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
          </svg>
          <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
          </svg>
        </button>
      </div>
    </header>

    <main class="app-main">
      <MarketplaceView />
    </main>
  </div>
</template>

<style scoped>
.app-shell {
  min-height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--app-bg);
  color: var(--app-text);
}
.app-topbar {
  position: sticky;
  top: 0;
  z-index: 30;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  min-height: 3.25rem;
  padding: 0.5rem 1.25rem;
  background: var(--app-sidebar-bg);
  border-bottom: 1px solid var(--app-border);
}
.brand {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  font-size: 0.95rem;
}
.brand-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  border-radius: 0.45rem;
  background: var(--app-accent-bg);
  color: var(--app-accent);
}
.brand-mark svg {
  width: 1rem;
  height: 1rem;
}
.brand-name {
  font-weight: 600;
  color: var(--app-text);
}
.brand-sep {
  color: var(--app-muted);
}
.brand-sub {
  color: var(--app-muted);
  font-weight: 500;
}
.topbar-right {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
.index-link {
  font-size: 0.78rem;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  color: var(--app-muted);
  text-decoration: none;
  padding: 0.25rem 0.55rem;
  border-radius: 0.45rem;
  border: 1px solid var(--app-border);
  background: var(--app-card-bg);
}
.index-link:hover {
  color: var(--app-accent);
  border-color: var(--app-accent);
}
.app-main {
  flex: 1;
}
</style>
