<template>
  <div class="relative" ref="containerRef">
    <button
      type="button"
      @click="toggleOpen"
      :title="t('admin.subsites.switchSite')"
      :aria-label="t('admin.subsites.switchSite')"
      :class="[
        'inline-flex h-9 max-w-[170px] items-center gap-1.5 rounded-xl border px-2.5 text-xs font-medium transition-colors sm:max-w-[210px] sm:text-sm',
        isScoped
          ? 'border-primary-500/40 bg-primary-500/10 text-primary-700 hover:bg-primary-500/15 dark:border-primary-400/40 dark:bg-primary-400/15 dark:text-primary-200 dark:hover:bg-primary-400/20'
          : 'border-[color:var(--v6-ctrl-border)] bg-[var(--v6-ctrl-bg)] text-slate-700 hover:bg-[var(--v6-ctrl-hover)] dark:text-slate-200'
      ]"
      data-testid="admin-site-switcher"
    >
      <Icon name="globe" size="sm" class="shrink-0" />
      <span class="truncate">{{ currentLabel }}</span>
      <Icon name="chevronDown" size="sm" class="shrink-0 opacity-70" />
    </button>

    <transition name="dropdown">
      <div
        v-if="open"
        class="dropdown right-0 mt-2 w-60 py-1.5"
        data-testid="admin-site-switcher-menu"
      >
        <div class="px-3 py-1 text-[11px] font-medium uppercase tracking-wide text-[color:var(--v6-ink-3)]">
          {{ t('admin.subsites.switchSite') }}
        </div>

        <button
          type="button"
          class="dropdown-item w-full justify-between"
          :class="appStore.adminSiteScope === 'all' ? 'font-semibold text-primary-600 dark:text-primary-300' : ''"
          @click="selectScope('all')"
        >
          <span class="truncate">{{ t('admin.subsites.allSites') }}</span>
          <Icon v-if="appStore.adminSiteScope === 'all'" name="check" size="sm" class="shrink-0" />
        </button>

        <button
          type="button"
          class="dropdown-item w-full justify-between"
          :class="appStore.adminSiteScope === 'main' ? 'font-semibold text-primary-600 dark:text-primary-300' : ''"
          @click="selectScope('main')"
        >
          <span class="truncate">{{ t('admin.subsites.mainSite') }}</span>
          <Icon v-if="appStore.adminSiteScope === 'main'" name="check" size="sm" class="shrink-0" />
        </button>

        <div v-if="sites.length > 0" class="my-1 border-t border-[color:var(--v6-line)]" />

        <button
          v-for="site in sites"
          :key="site.id"
          type="button"
          class="dropdown-item w-full justify-between"
          :class="appStore.adminSiteScope === site.id ? 'font-semibold text-primary-600 dark:text-primary-300' : ''"
          @click="selectScope(site.id)"
        >
          <div class="min-w-0 text-left">
            <div class="truncate text-sm">{{ site.site_name }}</div>
            <div v-if="primaryDomain(site)" class="truncate text-[11px] text-[color:var(--v6-ink-3)]">
              {{ primaryDomain(site) }}
            </div>
          </div>
          <Icon v-if="appStore.adminSiteScope === site.id" name="check" size="sm" class="shrink-0" />
        </button>
      </div>
    </transition>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { adminAPI } from '@/api/admin'
import type { Subsite } from '@/api/admin/subsites'
import { useAppStore } from '@/stores/app'
import type { AdminSiteScope } from '@/utils/adminSiteScope'

const { t } = useI18n()
const appStore = useAppStore()

const open = ref(false)
const sites = ref<Subsite[]>([])
const loading = ref(false)
const containerRef = ref<HTMLElement | null>(null)

const isScoped = computed(() => appStore.adminSiteScope !== 'all')

const currentLabel = computed(() => {
  const scope = appStore.adminSiteScope
  if (scope === 'all') return t('admin.subsites.allSites')
  if (scope === 'main') return t('admin.subsites.mainSite')
  const matched = sites.value.find((s) => s.id === scope)
  if (matched) return matched.site_name
  if (appStore.subsiteId === scope && appStore.siteName) return appStore.siteName
  return `#${scope}`
})

function primaryDomain(site: Subsite): string {
  const active = site.domains?.find((d) => d.status === 'active')
  return active?.domain || site.domains?.[0]?.domain || ''
}

async function loadSites() {
  if (loading.value) return
  loading.value = true
  try {
    const list = await adminAPI.subsites.list()
    sites.value = Array.isArray(list) ? list : []
  } catch {
    // Keep dropdown usable with All / Main options even if subsites fetch fails.
  } finally {
    loading.value = false
  }
}

function toggleOpen() {
  open.value = !open.value
  if (open.value && sites.value.length === 0) {
    void loadSites()
  }
}

function selectScope(scope: AdminSiteScope) {
  open.value = false
  appStore.setAdminSiteScope(scope)
}

function handleOutsideClick(event: MouseEvent) {
  if (containerRef.value && !containerRef.value.contains(event.target as Node)) {
    open.value = false
  }
}

onMounted(() => {
  document.addEventListener('click', handleOutsideClick)
  void loadSites()
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleOutsideClick)
})
</script>
