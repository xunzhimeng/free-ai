<template>
  <aside class="card order-first flex h-72 w-full shrink-0 flex-col gap-2 p-3 lg:order-none lg:h-[32rem] lg:w-64">
    <SearchInput
      :model-value="query"
      :placeholder="t('admin.spending.searchUsers')"
      @update:model-value="startSearch"
      @search="loadPage(1)"
    />
    <button
      type="button"
      class="rounded-lg px-2 py-2 text-left text-sm font-medium"
      :class="selection.length === 0 ? activeClass : idleClass"
      :aria-pressed="selection.length === 0"
      @click="selection = []"
    >
      {{ t('admin.spending.allUsers') }}
    </button>
    <p v-if="atLimit" role="status" class="px-2 text-xs text-amber-700 dark:text-amber-400">
      {{ t('admin.spending.limit', { count: MAX_SPENDING_USERS }) }}
    </p>
    <div v-if="loading || failed || !users.length" class="flex flex-1 flex-col items-center justify-center gap-2 text-sm text-gray-500 dark:text-gray-400">
      <span v-if="loading" role="status">{{ t('common.loading') }}</span>
      <template v-else-if="failed">
        <span role="alert">{{ t('admin.spending.loadUsersFailed') }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="loadPage(page)">{{ t('common.retry') }}</button>
      </template>
      <span v-else>{{ t('common.noData') }}</span>
    </div>
    <ul v-else class="min-h-0 flex-1 space-y-1 overflow-y-auto">
      <li
        v-for="user in users"
        :key="user.id"
        class="flex items-center rounded-lg pl-2"
        :class="selectedIds.has(user.id) ? activeClass : idleClass"
      >
        <button type="button" class="min-w-0 flex-1 py-1.5 text-left" @click="selection = [user]">
          <span class="block truncate text-sm font-medium">{{ user.username || user.email }}</span>
          <span v-if="user.username && user.email" class="block truncate text-xs text-gray-500 dark:text-gray-400">{{ user.email }}</span>
        </button>
        <label class="flex h-10 w-10 shrink-0 items-center justify-center">
          <input
            type="checkbox"
            class="h-4 w-4 cursor-pointer rounded border-gray-300 text-primary-600 disabled:cursor-not-allowed disabled:opacity-40 dark:border-dark-500 dark:bg-dark-700"
            :aria-label="t('admin.spending.compare', { name: user.username || user.email })"
            :checked="selectedIds.has(user.id)"
            :disabled="atLimit && !selectedIds.has(user.id)"
            @change="toggle(user)"
          />
        </label>
      </li>
    </ul>
    <div v-if="pages > 1" class="flex items-center justify-between text-xs text-gray-600 dark:text-gray-300">
      <button type="button" class="btn btn-ghost btn-sm" :aria-label="t('pagination.previous')" :disabled="loading || page <= 1" @click="loadPage(page - 1)">
        <Icon name="chevronLeft" size="md" />
      </button>
      <span class="tabular-nums">{{ page }} / {{ pages }}</span>
      <button type="button" class="btn btn-ghost btn-sm" :aria-label="t('pagination.next')" :disabled="loading || page >= pages" @click="loadPage(page + 1)">
        <Icon name="chevronRight" size="md" />
      </button>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import SearchInput from '@/components/common/SearchInput.vue'
import Icon from '@/components/icons/Icon.vue'
import type { AdminUser } from '@/types'
import { MAX_SPENDING_USERS } from './spending'

const selection = defineModel<Pick<AdminUser, 'id' | 'username' | 'email'>[]>({ required: true })
type User = (typeof selection.value)[number]
const { t } = useI18n()
const activeClass = 'bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300'
const idleClass = 'text-gray-700 hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-700'
const selectedIds = computed(() => new Set(selection.value.map(user => user.id)))
const atLimit = computed(() => selection.value.length >= MAX_SPENDING_USERS)

function toggle(user: User) {
  if (selectedIds.value.has(user.id)) {
    selection.value = selection.value.filter(item => item.id !== user.id)
  } else if (!atLimit.value) {
    selection.value = [...selection.value, user]
  }
}

const query = ref('')
const users = ref<User[]>([])
const page = ref(1)
const pages = ref(0)
const loading = ref(true)
const failed = ref(false)
let controller: AbortController | undefined

function startSearch(value: string) {
  // Stop stale responses immediately, before SearchInput emits its debounced search.
  controller?.abort()
  query.value = value
  pages.value = 0
  loading.value = true
}

async function loadPage(target: number) {
  controller?.abort()
  controller = new AbortController()
  const { signal } = controller
  page.value = target
  loading.value = true
  failed.value = false
  try {
    // The users table's usage_total covers only the last 30 days, not lifetime spend.
    const result = await adminAPI.users.list(target, 20, {
      search: query.value.trim() || undefined,
      include_subscriptions: false
    }, { signal })
    if (signal.aborted) return
    users.value = result.items.map(({ id, username, email }) => ({ id, username, email }))
    pages.value = result.pages
  } catch {
    if (!signal.aborted) failed.value = true
  } finally {
    if (!signal.aborted) loading.value = false
  }
}

onMounted(() => loadPage(1))
onBeforeUnmount(() => controller?.abort())
</script>
