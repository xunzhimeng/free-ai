<template>
  <AdminUsageView v-if="authStore.isObserver" observer-mode />
  <UserUsageView v-else />
</template>

<script setup lang="ts">
import { defineAsyncComponent, defineComponent, h } from 'vue'
import { useAuthStore } from '@/stores/auth'

const CHUNK_RELOAD_KEY = 'usage_entry_chunk_reload_attempted'

function tryReloadOnceForChunkError(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error ?? '')
  const name = error instanceof Error ? error.name : ''
  const isChunkError =
    message.includes('Failed to fetch dynamically imported module') ||
    message.includes('Loading chunk') ||
    message.includes('Loading CSS chunk') ||
    name === 'ChunkLoadError'
  if (!isChunkError) return false
  try {
    const lastReload = sessionStorage.getItem(CHUNK_RELOAD_KEY)
    const now = Date.now()
    if (!lastReload || now - parseInt(lastReload, 10) > 10000) {
      sessionStorage.setItem(CHUNK_RELOAD_KEY, String(now))
      window.location.reload()
      return true
    }
  } catch {
    // sessionStorage may be unavailable; fall back to manual error UI
  }
  return false
}

// Zero-dependency pearl shell skeleton so /usage never flashes blank #EEF0F6
// and isolated specs mounting UsageEntryView need no Pinia/i18n/router stubs.
const UsageEntrySkeleton = defineComponent({
  name: 'UsageEntrySkeleton',
  setup() {
    return () =>
      h(
        'div',
        {
          class: 'min-h-screen bg-[var(--v6-canvas,#EEF0F6)] p-4 md:p-6 lg:p-7',
          role: 'status',
          'aria-busy': 'true',
          'aria-label': 'Loading usage view',
          'data-testid': 'usage-entry-skeleton',
        },
        [
          h('div', { class: 'mx-auto flex max-w-[1600px] gap-6' }, [
            h('div', {
              class:
                'hidden h-[calc(100vh-3.5rem)] w-60 shrink-0 rounded-[20px] border border-slate-900/[0.06] bg-white/70 motion-safe:animate-pulse dark:border-white/[0.08] dark:bg-white/[0.05] lg:block',
            }),
            h('div', { class: 'min-w-0 flex-1 space-y-5' }, [
              h('div', {
                class:
                  'h-14 rounded-[18px] border border-slate-900/[0.06] bg-white/75 motion-safe:animate-pulse dark:border-white/[0.08] dark:bg-white/[0.05]',
              }),
              h(
                'div',
                { class: 'grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4' },
                Array.from({ length: 4 }, (_, idx) =>
                  h('div', {
                    key: idx,
                    class:
                      'h-28 rounded-2xl border border-slate-900/[0.06] bg-white/75 motion-safe:animate-pulse dark:border-white/[0.08] dark:bg-white/[0.05]',
                  })
                )
              ),
              h('div', {
                class:
                  'h-20 rounded-2xl border border-slate-900/[0.06] bg-white/75 motion-safe:animate-pulse dark:border-white/[0.08] dark:bg-white/[0.05]',
              }),
              h('div', {
                class:
                  'h-80 rounded-2xl border border-slate-900/[0.06] bg-white/75 motion-safe:animate-pulse dark:border-white/[0.08] dark:bg-white/[0.05]',
              }),
            ]),
          ]),
        ]
      )
  },
})

const UsageEntryError = defineComponent({
  name: 'UsageEntryError',
  setup() {
    return () =>
      h(
        'div',
        {
          class:
            'flex min-h-screen items-center justify-center bg-[var(--v6-canvas,#EEF0F6)] p-6 text-[color:var(--v6-ink,#0F172A)]',
          role: 'alert',
          'data-testid': 'usage-entry-error',
        },
        [
          h(
            'div',
            {
              class:
                'w-full max-w-md rounded-2xl border border-rose-200/70 bg-rose-50/90 p-6 text-center shadow-sm dark:border-rose-400/25 dark:bg-[#231B26]',
            },
            [
              h(
                'p',
                { class: 'text-sm font-medium text-rose-800 dark:text-rose-200' },
                'Failed to load usage page. Please reload to try again.'
              ),
              h(
                'button',
                {
                  type: 'button',
                  class:
                    'mt-4 inline-flex items-center justify-center rounded-xl bg-slate-900 px-4 py-2 text-sm font-medium text-white transition-opacity hover:opacity-90 dark:bg-white dark:text-slate-900',
                  onClick: () => window.location.reload(),
                },
                'Reload'
              ),
            ]
          ),
        ]
      )
  },
})

const createUsageAsyncView = (loader: () => Promise<any>) =>
  defineAsyncComponent({
    loader,
    delay: 0,
    loadingComponent: UsageEntrySkeleton,
    errorComponent: UsageEntryError,
    onError(error, _retry, fail) {
      if (!tryReloadOnceForChunkError(error)) {
        fail()
      }
    },
  })

const AdminUsageView = createUsageAsyncView(() => import('@/views/admin/UsageView.vue'))
const UserUsageView = createUsageAsyncView(() => import('@/views/user/UsageView.vue'))

const authStore = useAuthStore()
</script>
