<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="card flex flex-wrap items-center gap-3 p-3">
        <DateRangePicker :start-date="start" :end-date="end" :show-last24-hours="false"
          @change="range => update({ start_date: range.startDate, end_date: range.endDate })" />
        <div class="min-w-36 flex-1 sm:max-w-48">
          <Select :model-value="platform" :options="platformOptions" :aria-label="t('admin.usage.platform')"
            @update:model-value="value => update({ platform: value || undefined })" />
        </div>
        <div class="min-w-40 flex-1 sm:max-w-60">
          <button v-if="groupsFailed" class="btn btn-secondary text-xs" @click="loadGroups">
            {{ t('admin.spending.loadGroupsFailed') }} · {{ t('common.retry') }}
          </button>
          <Select v-else :model-value="group" :options="groupOptions" searchable :aria-label="t('admin.usage.group')"
            @update:model-value="value => update({ group_id: value || undefined })" />
        </div>
        <label class="flex cursor-pointer select-none items-center gap-2 rounded-lg border border-gray-200 px-3 py-2 text-sm text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:text-gray-200 dark:hover:bg-dark-700">
          <input
            type="checkbox"
            class="h-4 w-4 cursor-pointer rounded border-gray-300 text-primary-600 dark:border-dark-500 dark:bg-dark-700"
            :checked="excludeAdmin"
            data-test="spending-exclude-admin"
            @change="update({ exclude_admin: ($event.target as HTMLInputElement).checked ? 'true' : undefined })"
          />
          <span class="whitespace-nowrap">{{ t('admin.spending.excludeAdmin') }}</span>
        </label>
        <div class="ml-auto flex gap-2">
          <button class="btn btn-secondary" @click="router.replace({ path: route.path })">{{ t('common.reset') }}</button>
          <button class="btn btn-primary" :disabled="!validRange || (dates.length > 0 && !report && !failed)" @click="reload">
            <Icon name="refresh" size="sm" class="mr-1.5" />{{ t('common.refresh') }}
          </button>
        </div>
      </div>

      <div class="flex flex-col gap-4 lg:flex-row lg:items-start">
        <SpendingUsers :model-value="users" @update:model-value="selectUsers" />
        <div class="min-w-0 flex-1 space-y-4">
          <div v-if="users.length" class="flex flex-wrap items-center gap-2">
            <div v-for="(user, i) in users" :key="user.id" class="card flex max-w-full items-center gap-2 px-2.5 py-1.5 text-xs">
              <span class="h-2.5 w-2.5 shrink-0 rounded-full" :style="{ backgroundColor: colors.series[i] }" />
              <button class="max-w-48 truncate font-medium hover:underline" :title="user.email" @click="selectUsers([user])">{{ labels[i] }}</button>
              <span v-if="report" class="font-semibold tabular-nums">{{ dollars(report.totals[i]) }}</span>
              <button class="p-0.5 text-slate-500 hover:text-red-500 dark:text-slate-400" :aria-label="`${t('common.remove')} ${labels[i]}`"
                @click="selectUsers(users.filter(item => item.id !== user.id))"><Icon name="x" size="sm" /></button>
            </div>
          </div>
          <p v-if="coverageNotice && dates.length" class="text-sm text-amber-700 dark:text-amber-300">{{ coverageNotice }}</p>
          <div v-if="!dates.length || failed || !report" class="card flex h-80 items-center justify-center gap-3 text-sm" role="status">
            <span v-if="!validRange">{{ t('admin.spending.invalidRange') }}</span>
            <span v-else-if="!dates.length && coverageNotice">{{ coverageNotice }}</span>
            <template v-else-if="failed">
              {{ t('admin.spending.loadFailed') }}
              <button class="btn btn-secondary" @click="refresh">{{ t('common.retry') }}</button>
            </template>
            <LoadingSpinner v-else />
          </div>
          <template v-else>
            <div class="grid grid-cols-2 gap-3 xl:grid-cols-4">
              <div v-for="card in cards" :key="card.label" class="card min-w-0 p-4">
                <div class="text-xs font-medium text-slate-500 dark:text-slate-400">{{ card.label }}</div>
                <div class="mt-1 break-words text-xl font-semibold tabular-nums tracking-tight" :class="card.accent && 'text-primary-600 dark:text-primary-300'">{{ card.value }}</div>
              </div>
            </div>
            <section class="card p-4">
              <div class="mb-4 flex flex-wrap items-baseline justify-between gap-2">
                <h2 class="min-w-0 truncate text-sm font-semibold">{{ t('admin.spending.daily') }} · {{ scopeLabel }}</h2>
                <span class="text-xs text-slate-500 dark:text-slate-400">{{ effectiveStart }} – {{ end }} · {{ zone || offset || localZone }}</span>
              </div>
              <SpendingChart v-if="report.requests" :report="report" :labels="labels" />
              <div v-else class="flex h-72 items-center justify-center text-sm text-slate-500 dark:text-slate-400">{{ t('admin.dashboard.noUsageRecords') }}</div>
            </section>
          </template>
        </div>
      </div>

      <section v-if="report?.requests" class="card overflow-hidden">
        <h2 class="p-4 text-sm font-semibold">{{ t('admin.spending.history') }}</h2>
        <div class="max-h-[30rem] overflow-auto">
          <table class="w-full whitespace-nowrap text-right text-sm tabular-nums">
            <thead class="sticky top-0 z-10 bg-slate-50 text-xs text-slate-600 dark:bg-dark-800 dark:text-slate-300">
              <tr>
                <th class="text-left">{{ t('admin.spending.date') }}</th>
                <th>{{ t('admin.spending.total') }}</th>
                <template v-if="users.length > 1">
                  <th v-for="(label, i) in labels" :key="users[i].id" class="max-w-52 truncate" :title="label">{{ label }}</th>
                </template>
                <th>{{ t('admin.dashboard.requests') }}</th>
                <th>{{ t('admin.dashboard.tokens') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 dark:divide-white/10">
              <tr v-for="row in history" :key="row.date" class="hover:bg-primary-50/50 dark:hover:bg-white/5">
                <td class="text-left">{{ row.date }}</td>
                <td class="font-semibold">
                  <button v-if="users.length <= 1 && row.requests" :title="t('admin.spending.records')" @click="openUsage(row.date, users[0]?.id)">{{ dollars(row.cost) }}</button>
                  <span v-else>{{ dollars(row.cost) }}</span>
                </td>
                <template v-if="users.length > 1">
                  <td v-for="(amount, i) in row.amounts" :key="users[i].id">
                    <button :title="t('admin.spending.records')" @click="openUsage(row.date, users[i].id)">{{ dollars(amount) }}</button>
                  </td>
                </template>
                <td>{{ row.requests.toLocaleString() }}</td>
                <td>{{ row.tokens.toLocaleString() }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import AppLayout from '@/components/layout/AppLayout.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import { useThemeChartColors } from '@/composables/useThemeChartColors'
import { serverDayBounds, serverDayLabel } from '@/utils/usageRate'
import SpendingChart from './SpendingChart.vue'
import SpendingUsers from './SpendingUsers.vue'
import { dollars, MAX_SPENDING_USERS, spendingDays, type SpendingUser } from './spending'
import { useSpendingReport } from './useSpendingReport'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const app = useAppStore()
const colors = useThemeChartColors()
const zone = computed(() => app.cachedPublicSettings?.server_timezone)
const offset = computed(() => app.cachedPublicSettings?.server_utc_offset)
const localZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const now = ref(new Date())
const today = computed(() => serverDayLabel(now.value, zone.value, offset.value))
const start = computed(() => String(route.query.start_date || new Date(Date.parse(today.value) - 29 * 86400000).toISOString().slice(0, 10)))
const end = computed(() => String(route.query.end_date || today.value))
const validRange = computed(() => spendingDays(start.value, end.value).length > 0)
const platform = computed(() => typeof route.query.platform === 'string' ? route.query.platform : null)
const group = computed(() => Number(route.query.group_id) || null)
const excludeAdmin = computed(() => route.query.exclude_admin === 'true' || route.query.exclude_admin === '1')
const update = (changes: LocationQueryRaw) => router.replace({ query: { ...route.query, ...changes } })
const platformOptions = computed(() => [
  { value: null, label: t('admin.usage.allPlatforms') },
  ...CONCRETE_PLATFORM_OPTIONS,
  { value: 'unknown', label: t('admin.usage.unknownPlatform') }
])
const groups = ref<{ value: number; label: string }[]>([])
const groupsFailed = ref(false)
const groupOptions = computed(() => [{ value: null, label: t('admin.usage.allGroups') }, ...groups.value])
async function loadGroups() {
  groupsFailed.value = false
  try {
    const result = await adminAPI.groups.getAllIncludingInactive()
    groups.value = result.map(g => ({ value: g.id, label: g.name }))
  } catch {
    groupsFailed.value = true
  }
}
onMounted(loadGroups)

// Keep only IDs in the URL so back from a day's records restores the comparison.
const userIds = computed(() => {
  const raw = route.query.user_id
  const ids = (Array.isArray(raw) ? raw : [raw]).map(Number).filter(id => Number.isSafeInteger(id) && id > 0)
  return [...new Set(ids)].slice(0, MAX_SPENDING_USERS)
})
const names = reactive(new Map<number, SpendingUser>())
const users = computed(() => userIds.value.map(id => names.get(id) ?? { id, email: '', username: '' }))
function selectUsers(selected: SpendingUser[]) {
  for (const user of selected) names.set(user.id, user)
  void update({ user_id: selected.map(user => user.id) })
}
watch(userIds, ids => {
  for (const id of ids) {
    if (names.has(id)) continue
    names.set(id, { id, username: '', email: '' })
    adminAPI.users.getById(id, true).then(({ username, email }) => names.set(id, { id, username, email }))
      .catch(() => { /* A historical user can still be identified by ID. */ })
  }
}, { immediate: true })
const labels = computed(() => users.value.length
  ? users.value.map(user => `${user.username || user.email || ''} #${user.id}`.trim())
  : [excludeAdmin.value ? t('admin.spending.allUsersExcludeAdmin') : t('admin.spending.allUsers')])
const scopeLabel = computed(() => users.value.length > 1 ? t('admin.spending.selected', { count: users.value.length }) : labels.value[0])
// Daily rollups may outlive usage logs. Probe the first retained record once
// per site rather than treating purged history as zero spend for every user.
const oldest = ref<Date | null>()
const coverageFailed = ref(false)
const firstRecord = computed(() => oldest.value && serverDayLabel(oldest.value, zone.value, offset.value))
const needsLogs = computed(() => Boolean(userIds.value.length || platform.value || group.value || excludeAdmin.value || (app.adminSiteScope && app.adminSiteScope !== 'all')))
const coverageNotice = computed(() => {
  if (coverageFailed.value) return t('admin.spending.unknownCoverage')
  if (firstRecord.value === null) return t('admin.spending.noRecords')
  if (firstRecord.value && firstRecord.value > start.value) return t('admin.spending.firstRecord', { date: firstRecord.value })
  return ''
})
const effectiveStart = computed(() => {
  if (!needsLogs.value || (coverageFailed.value && oldest.value === undefined)) return start.value
  if (!firstRecord.value) return ''
  return firstRecord.value > start.value ? firstRecord.value : start.value
})
const dates = computed(() => validRange.value ? spendingDays(effectiveStart.value, end.value) : [])
let coverageVersion = 0
async function loadCoverage() {
  const version = ++coverageVersion
  try {
    const result = await adminAPI.usage.list({ page: 1, page_size: 1, sort_by: 'created_at', sort_order: 'asc', exact_total: false })
    if (version !== coverageVersion) return
    oldest.value = result.items.length ? new Date(result.items[0].created_at) : null
    coverageFailed.value = false
  } catch {
    if (version === coverageVersion) coverageFailed.value = true
  }
}
onMounted(loadCoverage)
const filters = computed(() => ({
  ...(dates.value.length && serverDayBounds(effectiveStart.value, end.value, zone.value, offset.value)),
  platform: platform.value ?? undefined,
  group_id: group.value ?? undefined,
  ...(excludeAdmin.value && { exclude_admin: true })
}))
const { report, failed, refresh } = useSpendingReport(dates, filters, userIds)
function reload() {
  now.value = new Date()
  void loadCoverage()
  refresh()
}
const cards = computed(() => {
  const data = report.value
  if (!data) return []
  return [
    { label: t('admin.spending.total'), value: dollars(data.cost), accent: true },
    { label: t('admin.spending.average'), value: dollars(data.average) },
    { label: [t('admin.spending.peak'), data.peak.cost ? data.peak.date.slice(5) : ''].join(' '), value: dollars(data.peak.cost) },
    { label: t('admin.dashboard.totalRequests'), value: data.requests.toLocaleString() }
  ]
})
const history = computed(() => report.value?.rows.slice().reverse())
function openUsage(date: string, id?: number) {
  const { exclude_admin: _, ...queryFilters } = filters.value
  void router.push({ path: '/admin/usage', query: {
    ...queryFilters,
    ...(excludeAdmin.value && { exclude_admin: 'true' }),
    ...serverDayBounds(date, date, zone.value, offset.value),
    from: 'spending',
    day: date,
    user_id: id
  } })
}
</script>

<style scoped>
th, td { @apply px-4 py-2.5; }
td button { @apply text-primary-600 hover:underline dark:text-primary-300; }
</style>
