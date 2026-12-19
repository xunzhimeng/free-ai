<template>
  <div :class="['usage-filters-root', flat ? 'px-4 py-3 sm:px-5' : 'card p-4 sm:p-5']">
    <!-- Primary filter row: compact 6-col grid -->
    <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
      <!-- User Search -->
      <div v-if="!observerMode" ref="userSearchRef" class="usage-filter-dropdown relative min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('admin.usage.userFilter') }}</label>
        <div class="relative">
          <input
            v-model="userKeyword"
            type="text"
            class="input !box-border !h-[34px] !rounded-[0.625rem] !border-slate-900/10 !bg-white/75 !py-0 !pl-3 !pr-7 !text-xs !leading-[32px] dark:!border-white/15 dark:!bg-white/[0.08]"
            :placeholder="t('admin.usage.searchUserPlaceholder')"
            @input="debounceUserSearch"
            @focus="showUserDropdown = true"
          />
          <button
            v-if="filters.user_id"
            type="button"
            @click="clearUser"
            class="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-dark-700 dark:hover:text-slate-200"
            aria-label="Clear user filter"
          >
            <Icon name="x" size="xs" />
          </button>
        </div>
        <div
          v-if="showUserDropdown && (userResults.length > 0 || userKeyword)"
          class="absolute z-50 mt-1 max-h-60 w-full overflow-auto rounded-xl border border-slate-900/10 bg-white/95 shadow-xl backdrop-blur-xl dark:border-white/15 dark:bg-[#1E2233]/95"
        >
          <button
            v-for="u in userResults"
            :key="u.id"
            type="button"
            @click="selectUser(u)"
            class="w-full px-3 py-1.5 text-left text-xs text-slate-800 hover:bg-slate-100 dark:text-slate-100 dark:hover:bg-dark-700"
          >
            <span>{{ u.email }}<span v-if="u.deleted" class="ml-1 text-[11px] text-slate-500">（{{ t('admin.usage.userDeletedBadge') }}）</span></span>
            <span class="ml-1.5 text-[11px] text-slate-500">#{{ u.id }}</span>
          </button>
        </div>
      </div>

      <!-- API Key Search -->
      <div ref="apiKeySearchRef" class="usage-filter-dropdown relative min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('usage.apiKeyFilter') }}</label>
        <div class="relative">
          <input
            v-model="apiKeyKeyword"
            type="text"
            class="input !box-border !h-[34px] !rounded-[0.625rem] !border-slate-900/10 !bg-white/75 !py-0 !pl-3 !pr-7 !text-xs !leading-[32px] dark:!border-white/15 dark:!bg-white/[0.08]"
            :placeholder="t('admin.usage.searchApiKeyPlaceholder')"
            @input="debounceApiKeySearch"
            @focus="onApiKeyFocus"
          />
          <button
            v-if="filters.api_key_id"
            type="button"
            @click="onClearApiKey"
            class="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-dark-700 dark:hover:text-slate-200"
            aria-label="Clear API key filter"
          >
            <Icon name="x" size="xs" />
          </button>
        </div>
        <div
          v-if="showApiKeyDropdown && apiKeyResults.length > 0"
          class="absolute z-50 mt-1 max-h-60 w-full overflow-auto rounded-xl border border-slate-900/10 bg-white/95 shadow-xl backdrop-blur-xl dark:border-white/15 dark:bg-[#1E2233]/95"
        >
          <button
            v-for="k in apiKeyResults"
            :key="k.id"
            type="button"
            @click="selectApiKey(k)"
            class="w-full px-3 py-1.5 text-left text-xs text-slate-800 hover:bg-slate-100 dark:text-slate-100 dark:hover:bg-dark-700"
          >
            <span class="truncate">{{ k.name || `#${k.id}` }}</span>
            <span v-if="k.deleted" class="ml-1 text-[11px] text-slate-500">({{ t('admin.usage.userDeletedBadge') }})</span>
            <span class="ml-1.5 text-[11px] text-slate-500">#{{ k.id }}</span>
          </button>
        </div>
      </div>

      <div v-if="showPlatformFilter" data-testid="usage-platform-filter" class="min-w-0">
        <label for="usage-platform" class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">
          {{ t('admin.usage.platform') }}
        </label>
        <Select
          id="usage-platform"
          :model-value="filters.platform ?? null"
          :options="platformOptions"
          :aria-label="t('admin.usage.platform')"
          aria-describedby="usage-platform-hint"
          searchable
          @update:model-value="filters.platform = $event || undefined"
          @change="emitChange"
        />
      </div>

      <!-- Model Filter -->
      <div class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('usage.model') }}</label>
        <Select v-model="filters.model" :options="modelOptions" searchable @change="emitChange" />
      </div>

      <!-- Account Filter -->
      <div ref="accountSearchRef" class="usage-filter-dropdown relative min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('admin.usage.account') }}</label>
        <div class="relative">
          <input
            v-model="accountKeyword"
            type="text"
            class="input !box-border !h-[34px] !rounded-[0.625rem] !border-slate-900/10 !bg-white/75 !py-0 !pl-3 !pr-7 !text-xs !leading-[32px] dark:!border-white/15 dark:!bg-white/[0.08]"
            :placeholder="t('admin.usage.searchAccountPlaceholder')"
            @input="debounceAccountSearch"
            @focus="showAccountDropdown = true"
          />
          <button
            v-if="filters.account_id"
            type="button"
            @click="clearAccount"
            class="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-dark-700 dark:hover:text-slate-200"
            aria-label="Clear account filter"
          >
            <Icon name="x" size="xs" />
          </button>
        </div>
        <div
          v-if="showAccountDropdown && (accountResults.length > 0 || accountKeyword)"
          class="absolute z-50 mt-1 max-h-60 w-full overflow-auto rounded-xl border border-slate-900/10 bg-white/95 shadow-xl backdrop-blur-xl dark:border-white/15 dark:bg-[#1E2233]/95"
        >
          <button
            v-for="a in accountResults"
            :key="a.id"
            type="button"
            @click="selectAccount(a)"
            class="w-full px-3 py-1.5 text-left text-xs text-slate-800 hover:bg-slate-100 dark:text-slate-100 dark:hover:bg-dark-700"
          >
            <span class="truncate">{{ a.name }}</span>
            <span class="ml-1.5 text-[11px] text-slate-500">#{{ a.id }}</span>
          </button>
        </div>
      </div>

      <!-- Group Filter -->
      <div class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('admin.usage.group') }}</label>
        <Select v-model="filters.group_id" :options="groupOptions" searchable @change="emitChange" />
      </div>
    </div>

    <!-- Collapsible secondary filter row (v-show keeps controls mounted for specs) -->
    <div
      v-show="showAdvancedFilters || mode === 'cleanup' || mode === 'errors'"
      class="mt-2.5 grid grid-cols-1 gap-2.5 border-t border-slate-900/[0.06] pt-2.5 dark:border-white/[0.08] sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5"
    >
      <!-- Request Type Filter (usage only) -->
      <div v-if="mode !== 'errors' && mode !== 'connections' && mode !== 'latency'" class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('usage.type') }}</label>
        <Select v-model="filters.request_type" :options="requestTypeOptions" @change="emitChange" />
      </div>

      <!-- Native compaction is independent of the transport request type. -->
      <div v-if="mode === 'usage' || mode === 'ranking'" class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('usage.compactionFilter') }}</label>
        <Select v-model="filters.native_compaction_v2" :options="compactionOptions" @change="emitChange" />
      </div>

      <!-- Billing Type Filter (usage only) -->
      <div v-if="mode !== 'errors' && mode !== 'connections' && mode !== 'latency'" class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('admin.usage.billingType') }}</label>
        <Select v-model="filters.billing_type" :options="billingTypeOptions" @change="emitChange" />
      </div>

      <!-- Billing Mode Filter (usage only；用户排行的 user-breakdown 接口不支持该维度) -->
      <div v-if="mode === 'usage'" class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('admin.usage.billingMode') }}</label>
        <Select v-model="filters.billing_mode" :options="billingModeOptions" @change="emitChange" />
      </div>

      <div v-if="mode === 'usage'" class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('admin.usage.upstreamModelAudit') }}</label>
        <Select v-model="filters.upstream_model_mismatch" :options="upstreamModelMismatchOptions" @change="emitChange" />
      </div>

      <!-- Error Phase Filter (errors only) -->
      <div v-if="mode === 'errors'" class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('admin.ops.errorLog.type') }}</label>
        <Select v-model="filters.error_phase" :options="errorPhaseOptions" @change="emitChange" />
      </div>

      <!-- Error Category Filter (errors only) -->
      <div v-if="mode === 'errors'" class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('usage.errors.category') }}</label>
        <Select v-model="filters.error_category" :options="errorCategoryOptions" @change="emitChange" />
      </div>

      <!-- Status Code Filter (errors only) -->
      <div v-if="mode === 'errors'" class="min-w-0">
        <label class="input-label !mb-1 !text-[11px] !text-slate-600 dark:!text-slate-300">{{ t('admin.ops.errorLog.status') }}</label>
        <Select v-model="filters.status_code" :options="statusCodeOptions" @change="emitChange" />
      </div>
    </div>

    <!-- Action strip: secondary filter toggle + hint (left) / compact actions (right) -->
    <div v-if="showActions || showPlatformFilter || hasCollapsibleFilters" class="mt-2.5 flex flex-wrap items-center justify-between gap-2">
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <button
          v-if="hasCollapsibleFilters"
          type="button"
          data-testid="usage-more-filters-toggle"
          :aria-expanded="showAdvancedFilters"
          class="btn btn-secondary btn-sm gap-1.5"
          @click="showAdvancedFilters = !showAdvancedFilters"
        >
          <Icon name="filter" size="xs" />
          <span>{{ t(showAdvancedFilters ? 'common.collapse' : 'common.expand') }}</span>
          <span
            v-if="advancedFilterCount > 0"
            class="inline-flex h-4 min-w-[1rem] items-center justify-center rounded-full bg-primary-600 px-1 text-[10px] font-semibold leading-none text-white"
          >
            {{ advancedFilterCount }}
          </span>
        </button>
        <p v-if="showPlatformFilter" id="usage-platform-hint" class="text-[11px] text-slate-500 dark:text-slate-400">{{ t('admin.usage.platformHistoryHint') }}</p>
      </div>

      <div v-if="showActions" class="flex flex-wrap items-center justify-end gap-2">
        <button type="button" @click="$emit('refresh')" class="btn btn-secondary btn-sm">
          {{ t('common.refresh') }}
        </button>
        <button type="button" @click="$emit('reset')" class="btn btn-secondary btn-sm">
          {{ t('common.reset') }}
        </button>
        <slot name="after-reset" />
        <template v-if="mode === 'usage'">
          <button v-if="!observerMode" type="button" @click="$emit('cleanup')" :disabled="!!filters.platform" :title="filters.platform ? t('admin.usage.platformCleanupUnavailable') : undefined" class="btn btn-danger btn-sm">
            {{ t('admin.usage.cleanup.button') }}
          </button>
          <button type="button" @click="$emit('export')" :disabled="exporting" class="btn btn-primary btn-sm">
            {{ t('usage.exportExcel') }}
          </button>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, toRef, watch, computed, inject } from 'vue'
import { useI18n } from 'vue-i18n'
import { observerUsageAPI, type UsageFilterOption } from '@/api/observerUsage'
import { observerUsageContext } from './observerUsageContext'
import { adminAPI } from '@/api/admin'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import { COMMON_ERROR_STATUS_CODES } from '@/utils/errorBadges'
import Icon from '@/components/icons/Icon.vue'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import type { SimpleUser } from '@/api/admin/usage'

type ModelValue = Record<string, any>

interface Props {
  modelValue: ModelValue
  noticeUserId?: number
  exporting: boolean
  startDate: string
  endDate: string
  showActions?: boolean
  modelOptions?: string[]
  /**
   * errors 模式:隐藏用量专属字段/按钮,显示错误类型+状态码(错误请求 tab 用)
   * ranking 模式:同 usage 但隐藏计费模式筛选与清理/导出按钮(用户排行 tab 用)
   * latency 模式:仅保留延迟报告接口支持的身份、模型、账号和分组筛选
   * cleanup 模式:只显示清理接口支持的筛选项(清理弹窗用)
   */
  mode?: 'usage' | 'errors' | 'ranking' | 'connections' | 'latency' | 'cleanup'
  /** 嵌入统一卡片内使用：去掉自身卡片外观 */
  flat?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  showActions: true,
  mode: 'usage',
  flat: false
})
const emit = defineEmits([
  'update:modelValue',
  'change',
  'refresh',
  'reset',
  'export',
  'cleanup'
])

const { t } = useI18n()
const observerMode = inject(observerUsageContext, false)
const filters = toRef(props, 'modelValue')

const userSearchRef = ref<HTMLElement | null>(null)
const apiKeySearchRef = ref<HTMLElement | null>(null)
const accountSearchRef = ref<HTMLElement | null>(null)

const userKeyword = ref('')
const userResults = ref<SimpleUser[]>([])
const showUserDropdown = ref(false)
let userSearchTimeout: ReturnType<typeof setTimeout> | null = null
let userSearchSequence = 0

const apiKeyKeyword = ref('')
const apiKeyResults = ref<UsageFilterOption[]>([])
const showApiKeyDropdown = ref(false)
let apiKeySearchTimeout: ReturnType<typeof setTimeout> | null = null
let apiKeySearchSequence = 0

interface SimpleAccount {
  id: number
  name: string
}
const accountKeyword = ref('')
const accountResults = ref<SimpleAccount[]>([])
const showAccountDropdown = ref(false)
let accountSearchTimeout: ReturnType<typeof setTimeout> | null = null

const modelOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allModels') },
  ...(props.modelOptions ?? []).map((m) => ({ value: m, label: m })),
])
const showPlatformFilter = computed(() => !observerMode && (props.mode === 'usage' || props.mode === 'errors'))
const showAdvancedFilters = ref(false)
const hasCollapsibleFilters = computed(() => props.mode === 'usage' || props.mode === 'ranking')
const advancedFilterCount = computed(() => {
  const f = filters.value
  const keys = props.mode === 'usage'
    ? ['request_type', 'native_compaction_v2', 'billing_type', 'billing_mode', 'upstream_model_mismatch']
    : props.mode === 'ranking'
      ? ['request_type', 'native_compaction_v2', 'billing_type']
      : []
  return keys.filter(key => f[key] !== null && f[key] !== undefined && f[key] !== '').length
})
const platformOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allPlatforms') },
  ...CONCRETE_PLATFORM_OPTIONS,
  { value: 'unknown', label: t('admin.usage.unknownPlatform') },
])
const groupOptions = ref<SelectOption[]>([{ value: null, label: t('admin.usage.allGroups') }])

const requestTypeOptions = ref<SelectOption[]>([
  { value: null, label: t('admin.usage.allTypes') },
  { value: 'ws_v2', label: t('usage.ws') },
  { value: 'live', label: t('usage.live') },
  { value: 'stream', label: t('usage.stream') },
  { value: 'sync', label: t('usage.sync') },
  { value: 'cyber', label: t('usage.cyber') }
])

const compactionOptions = ref<SelectOption[]>([
  { value: null, label: t('usage.allCompactionTypes') },
  { value: true, label: t('usage.compactionOnly') }
])

const billingTypeOptions = ref<SelectOption[]>([
  { value: null, label: t('admin.usage.allBillingTypes') },
  { value: 0, label: t('admin.usage.billingTypeBalance') },
  { value: 1, label: t('admin.usage.billingTypeSubscription') }
])

// 错误类型对应后端 phase 参数(与错误表"类型"徽章同语义)
const errorPhaseOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allTypes') },
  { value: 'upstream', label: t('admin.ops.errorLog.typeUpstream') },
  { value: 'account_auth', label: t('admin.ops.errorLog.typeAccountAuth') },
  { value: 'request', label: t('admin.ops.errorLog.typeRequest') },
  { value: 'auth', label: t('admin.ops.errorLog.typeAuth') },
  { value: 'routing', label: t('admin.ops.errorLog.typeRouting') },
  { value: 'internal', label: t('admin.ops.errorLog.typeInternal') },
])

// 分类码同用户端 /usage 错误筛选;"other" 无法反查为过滤条件,刻意不列
const errorCategoryCodes = ['auth', 'rate_limit', 'quota', 'invalid_request', 'service_unavailable', 'upstream', 'internal', 'cyber']

const errorCategoryOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.errors.allCategories') },
  ...errorCategoryCodes.map((c) => ({ value: c, label: t('usage.errors.categories.' + c) })),
])

const statusCodeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.errors.allStatuses') },
  ...COMMON_ERROR_STATUS_CODES.map((c) => ({ value: c, label: String(c) })),
])

const billingModeOptions = ref<SelectOption[]>([
  { value: null, label: t('admin.usage.allBillingModes') },
  { value: 'token', label: t('admin.usage.billingModeToken') },
  { value: 'per_request', label: t('admin.usage.billingModePerRequest') },
  { value: 'image', label: t('admin.usage.billingModeImage') },
  { value: 'video', label: t('admin.usage.billingModeVideo') }
])

const upstreamModelMismatchOptions = ref<SelectOption[]>([
  { value: null, label: t('admin.usage.allUpstreamModelAudit') },
  { value: true, label: t('admin.usage.upstreamModelMismatchOnly') },
  { value: false, label: t('admin.usage.upstreamModelMatchedOnly') }
])

const emitChange = () => emit('change')

const clearPendingUserSearch = () => {
  if (userSearchTimeout) {
    clearTimeout(userSearchTimeout)
    userSearchTimeout = null
  }
  userSearchSequence += 1
}

const debounceUserSearch = () => {
  if (observerMode) return
  clearPendingUserSearch()
  const query = userKeyword.value.trim()
  if (!query) {
    userResults.value = []
    return
  }

  const sequence = userSearchSequence
  userSearchTimeout = setTimeout(async () => {
    userSearchTimeout = null
    try {
      const results = await adminAPI.usage.searchUsers(query)
      if (sequence === userSearchSequence) {
        userResults.value = results.sort((a, b) => Number(a.deleted) - Number(b.deleted))
      }
    } catch {
      if (sequence === userSearchSequence) {
        userResults.value = []
      }
    }
  }, 300)
}

const clearPendingApiKeySearch = () => {
  if (apiKeySearchTimeout) {
    clearTimeout(apiKeySearchTimeout)
    apiKeySearchTimeout = null
  }
  apiKeySearchSequence += 1
}

const searchApiKeys = async (userId: number | undefined, query: string, sequence: number) => {
  try {
    const results = observerMode
      ? await observerUsageAPI.filterOptions('api_key', query)
      : await adminAPI.usage.searchApiKeys(userId, query)
    if (sequence === apiKeySearchSequence && userId === filters.value.user_id) {
      apiKeyResults.value = results
    }
  } catch {
    if (sequence === apiKeySearchSequence && userId === filters.value.user_id) {
      apiKeyResults.value = []
    }
  }
}

const debounceApiKeySearch = () => {
  clearPendingApiKeySearch()
  apiKeyResults.value = []
  const sequence = apiKeySearchSequence
  const userId = filters.value.user_id
  const query = apiKeyKeyword.value || ''
  apiKeySearchTimeout = setTimeout(() => {
    apiKeySearchTimeout = null
    void searchApiKeys(userId, query, sequence)
  }, 300)
}

const selectUser = async (u: SimpleUser) => {
  if (observerMode) return
  clearPendingUserSearch()
  userKeyword.value = u.email
  showUserDropdown.value = false
  filters.value.user_id = u.id
  clearApiKey()

  emitChange()
  // Auto-load keys in the selected user's scope without delaying filtering.
  await searchApiKeys(u.id, '', apiKeySearchSequence)
}

const clearUser = () => {
  clearPendingUserSearch()
  userKeyword.value = ''
  userResults.value = []
  showUserDropdown.value = false
  filters.value.user_id = undefined
  clearApiKey()
  emitChange()
}

const selectApiKey = (k: UsageFilterOption) => {
  clearPendingApiKeySearch()
  apiKeyKeyword.value = `${k.name || String(k.id)}${k.deleted ? ` (${t('admin.usage.userDeletedBadge')})` : ''}`
  showApiKeyDropdown.value = false
  filters.value.api_key_id = k.id
  emitChange()
}

const clearApiKey = () => {
  clearPendingApiKeySearch()
  apiKeyKeyword.value = ''
  apiKeyResults.value = []
  showApiKeyDropdown.value = false
  filters.value.api_key_id = undefined
}

const onClearApiKey = () => {
  clearApiKey()
  emitChange()
}

const debounceAccountSearch = () => {
  if (accountSearchTimeout) clearTimeout(accountSearchTimeout)
  accountSearchTimeout = setTimeout(async () => {
    if (!accountKeyword.value) {
      accountResults.value = []
      return
    }
    try {
      const res = observerMode
        ? { items: await observerUsageAPI.filterOptions('account', accountKeyword.value) }
        : await adminAPI.accounts.list(1, 20, { search: accountKeyword.value })
      accountResults.value = res.items.map((a) => ({ id: a.id, name: a.name }))
    } catch {
      accountResults.value = []
    }
  }, 300)
}

const selectAccount = (a: SimpleAccount) => {
  accountKeyword.value = a.name
  showAccountDropdown.value = false
  filters.value.account_id = a.id
  emitChange()
}

const clearAccount = () => {
  accountKeyword.value = ''
  accountResults.value = []
  showAccountDropdown.value = false
  filters.value.account_id = undefined
  emitChange()
}

const onApiKeyFocus = () => {
  showApiKeyDropdown.value = true
  // Trigger search if no results yet
  if (apiKeyResults.value.length === 0) {
    debounceApiKeySearch()
  }
}

const onDocumentClick = (e: MouseEvent) => {
  const target = e.target as Node | null
  if (!target) return

  const clickedInsideUser = userSearchRef.value?.contains(target) ?? false
  const clickedInsideApiKey = apiKeySearchRef.value?.contains(target) ?? false
  const clickedInsideAccount = accountSearchRef.value?.contains(target) ?? false

  if (!clickedInsideUser) showUserDropdown.value = false
  if (!clickedInsideApiKey) showApiKeyDropdown.value = false
  if (!clickedInsideAccount) showAccountDropdown.value = false
}

watch(
  () => props.startDate,
  (value) => {
    filters.value.start_date = value
  },
  { immediate: true }
)

watch(
  () => props.endDate,
  (value) => {
    filters.value.end_date = value
  },
  { immediate: true }
)

watch(
  () => filters.value.user_id,
  (userId) => {
    if (!userId) {
      clearPendingUserSearch()
      userKeyword.value = ''
      userResults.value = []
    }
  }
)

watch(
  () => filters.value.api_key_id,
  (apiKeyId) => {
    if (!apiKeyId) {
      clearPendingApiKeySearch()
      apiKeyKeyword.value = ''
      apiKeyResults.value = []
    }
  },
  { flush: 'sync' }
)

watch(
  () => filters.value.account_id,
  (accountId) => {
    if (!accountId) {
      accountKeyword.value = ''
      accountResults.value = []
    }
  }
)

onMounted(async () => {
  document.addEventListener('click', onDocumentClick)
  try {
    const gs = observerMode
      ? { items: await observerUsageAPI.filterOptions('group') }
      : await adminAPI.groups.list(1, 1000)
    groupOptions.value.push(...gs.items.map((g: any) => ({ value: g.id, label: g.name })))
  } catch {
    // Ignore filter option loading errors (page still usable)
  }
})

onUnmounted(() => {
  clearPendingUserSearch()
  clearPendingApiKeySearch()
  if (accountSearchTimeout) clearTimeout(accountSearchTimeout)
  document.removeEventListener('click', onDocumentClick)
})

// 供外部(如用户排行下钻)在程序化设置 user_id 后回显选中的用户邮箱
const setUserKeyword = (email: string) => {
  clearPendingUserSearch()
  userKeyword.value = email
  userResults.value = []
  showUserDropdown.value = false
}

const getUserSearchRevision = () => userSearchSequence

defineExpose({ getUserSearchRevision, setUserKeyword })
</script>

<style scoped>
:deep(.select-trigger) {
  box-sizing: border-box;
  height: 34px;
  padding: 0 0.75rem;
  font-size: 0.75rem;
  line-height: 1rem;
  border-radius: 0.625rem;
  background-color: rgba(255, 255, 255, 0.75);
  border-color: rgba(15, 23, 42, 0.10);
}
</style>

<style>
/* Unscoped so Vue's scoped-CSS compiler doesn't drop dark-mode override in prod builds */
.dark .usage-filters-root .select-trigger {
  background-color: rgba(255, 255, 255, 0.08);
  border-color: rgba(255, 255, 255, 0.14);
}
</style>
