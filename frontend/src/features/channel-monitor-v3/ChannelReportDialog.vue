<template>
  <BaseDialog
    :show="show"
    :title="component ? t('channelMonitorV3.report.title', { name: component.name }) : t('channelMonitorV3.report.defaultTitle')"
    width="wide"
    close-on-click-outside
    @close="emit('close')"
  >
    <div v-if="component" class="space-y-5" data-testid="monitor-v3-report-dialog">
      <!-- Channel header meta -->
      <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-gray-100 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-900/40">
        <div class="flex min-w-0 items-center gap-3">
          <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800">
            <PlatformIcon v-if="component.platform" :platform="component.platform as GroupPlatform" size="md" />
            <StatusDot v-else size="md" :status="component.status" />
          </div>
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <span class="truncate text-base font-bold text-gray-900 dark:text-white">{{ component.name }}</span>
              <span
                v-if="component.platform"
                class="rounded-md px-1.5 py-0.5 text-[11px] font-medium"
                :class="platformBadgeLightClass(component.platform)"
              >
                {{ platformLabel(component.platform) }}
              </span>
              <span
                v-if="component.group_name"
                class="rounded-md bg-gray-200/70 px-1.5 py-0.5 text-[11px] text-gray-700 dark:bg-dark-700 dark:text-gray-300"
              >
                {{ component.group_name }}
              </span>
              <span
                v-if="multiplierText"
                class="rounded-md bg-sky-500/10 px-1.5 py-0.5 font-mono text-[11px] font-semibold text-sky-700 dark:text-sky-300"
              >
                {{ multiplierText }}
              </span>
            </div>
            <p v-if="component.description" class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ component.description }}
            </p>
            <p v-if="models.length" class="mt-0.5 text-[11px] text-gray-400 dark:text-gray-500">
              {{ t('channelMonitorV3.report.models', { models: models.join(', ') }) }}
            </p>
          </div>
        </div>
        <span class="inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold" :class="statusPillClass">
          <StatusDot :status="component.status" />
          {{ t(`channelMonitorV3.status.${component.status}`) }}
        </span>
      </div>

      <!-- 4-column metric summary -->
      <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div class="rounded-xl border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-800/80">
          <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t(`channelMonitorV3.card.availabilityRange.r${availabilityRange}`) }}</div>
          <div class="mt-1 text-xl font-bold tabular-nums text-gray-900 dark:text-white">
            {{ formatMonitorV3Availability(component.availability) }}
          </div>
        </div>
        <div class="rounded-xl border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-800/80">
          <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.card.latestTtft') }}</div>
          <div class="mt-1 text-xl font-bold tabular-nums text-gray-900 dark:text-white">
            {{ component.latest_ttft_ms ? `${Math.round(component.latest_ttft_ms)} ms` : '—' }}
          </div>
          <div class="mt-0.5 text-[10px] text-gray-400 dark:text-gray-500">
            {{ t('channelMonitorV3.report.ttftThreshold', { seconds: Number((effectiveThreshold / 1000).toFixed(1)) }) }}
          </div>
        </div>
        <div class="rounded-xl border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-800/80">
          <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.card.observedTps') }}</div>
          <div class="mt-1 text-xl font-bold tabular-nums text-gray-900 dark:text-white">
            {{ component.observed_tps ? `${formatMonitorV3TPS(component.observed_tps)} tok/s` : '—' }}
          </div>
        </div>
        <div class="rounded-xl border p-3 dark:bg-dark-800/80" :class="isLowCacheSample ? 'border-amber-200 bg-amber-50/40 dark:border-amber-500/30 dark:bg-amber-500/5' : 'border-gray-100 bg-white dark:border-dark-700'">
          <div class="flex flex-wrap items-center justify-between gap-1">
            <span class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.card.cacheRate') }}</span>
            <div class="inline-flex items-center rounded-md bg-gray-100 p-0.5 dark:bg-dark-700">
              <button
                v-for="win in MONITOR_V3_CACHE_WINDOWS"
                :key="win"
                type="button"
                class="rounded px-1.5 py-0.5 text-[10px] font-medium transition"
                :class="cacheWindow === win
                  ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white'
                  : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'"
                @click="emit('update:cache-window', win)"
              >
                {{ t(`channelMonitorV3.card.window.${win}`) }}
              </button>
            </div>
          </div>
          <div
            class="mt-1 text-xl font-bold tabular-nums"
            :class="isLowCacheSample ? 'text-amber-600 dark:text-amber-400' : 'text-gray-900 dark:text-white'"
          >
            {{ formatMonitorV3CacheRate(cacheStats.hitRate) }}
          </div>
          <div
            class="mt-0.5 text-[10px]"
            :class="isLowCacheSample ? 'font-medium text-amber-600 dark:text-amber-400' : 'text-gray-400 dark:text-gray-500'"
          >
            {{
              isLowCacheSample
                ? t('channelMonitorV3.card.lowSampleHint', { count: cacheStats.sampleCount, min: MONITOR_V3_CACHE_LOW_SAMPLE_THRESHOLD })
                : cacheStats.hitRate != null && cacheStats.sampleCount
                  ? t('channelMonitorV3.card.cacheSamples', { count: cacheStats.sampleCount })
                  : t('channelMonitorV3.card.noCacheSamples')
            }}
          </div>
        </div>
      </div>

      <!-- Recent 30 TTFT distribution -->
      <div class="rounded-xl border border-gray-100 bg-gray-50/50 p-3.5 dark:border-dark-700 dark:bg-dark-900/30">
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span class="font-semibold text-gray-800 dark:text-gray-100">{{ t('channelMonitorV3.card.recentTtft') }}</span>
          <span v-if="ttftStats" class="tabular-nums text-gray-500 dark:text-gray-400">
            {{ t('channelMonitorV3.report.ttftSummary', ttftStats) }}
          </span>
        </div>
        <div v-if="samples.length" class="mt-2.5 flex h-14 w-full items-end gap-1">
          <span
            v-for="(sample, idx) in scaledSamples"
            :key="idx"
            class="min-w-0 flex-1 rounded-t-[3px]"
            :class="MONITOR_V3_COLORS[sample.status]"
            :style="{ height: `${sample.height}%` }"
            :title="`${Math.round(sample.ttft_ms)} ms · ${formatMonitorV3Full(sample.created_at)}`"
          />
        </div>
        <p v-else class="mt-2 text-xs text-gray-400 dark:text-gray-500">{{ t('channelMonitorV3.report.noTtftSamples') }}</p>
      </div>

      <!-- Status timeline -->
      <div>
        <div class="mb-1.5 flex items-center justify-between text-xs">
          <span class="font-semibold text-gray-800 dark:text-gray-100">
            {{ t('channelMonitorV3.card.recentRecords', { count: component.cells.length }) }}
          </span>
          <span class="text-gray-400 dark:text-gray-500">{{ t('channelMonitorV3.card.slotInterval', { count: intervalMinutes }) }}</span>
        </div>
        <StatusBar
          size="lg"
          :cells="component.cells"
          :interval-minutes="intervalMinutes"
          :label="t('channelMonitorV3.page.historyOf', { name: component.name })"
          :live="live"
        />
      </div>

      <!-- Scoped Incident History -->
      <div class="space-y-2.5">
        <div class="flex items-center justify-between gap-2">
          <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('channelMonitorV3.report.incidentsTitle') }}</h4>
          <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('channelMonitorV3.incidents.total', { count: total }) }}</span>
        </div>

        <div v-if="loading && !items.length" class="space-y-2">
          <div v-for="index in 2" :key="index" class="h-14 animate-pulse rounded-xl bg-gray-100 dark:bg-dark-700" />
        </div>
        <p v-else-if="error" class="rounded-xl bg-red-50 px-3 py-2 text-sm text-red-600 dark:bg-red-900/20 dark:text-red-300">{{ error }}</p>
        <p v-else-if="!items.length" class="rounded-xl border border-dashed border-gray-200 py-6 text-center text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400" data-testid="monitor-v3-report-incidents-empty">
          {{ t('channelMonitorV3.report.noIncidents') }}
        </p>
        <ul v-else class="divide-y divide-gray-100 overflow-hidden rounded-xl border border-gray-200 dark:divide-dark-700 dark:border-dark-700">
          <li v-for="item in items" :key="`${item.component_id}-${item.started_at}`" class="px-3.5 py-2.5" data-testid="monitor-v3-report-incident">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <StatusDot :status="item.ended_at ? 'operational' : 'down'" />
                <span
                  class="rounded-full px-2 py-0.5 text-[10px] font-semibold"
                  :class="item.ended_at ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300' : 'bg-red-50 text-red-600 dark:bg-red-900/30 dark:text-red-300'"
                >
                  {{ t(item.ended_at ? 'channelMonitorV3.incidents.resolved' : 'channelMonitorV3.incidents.ongoing') }}
                </span>
                <span class="text-xs font-medium text-gray-800 dark:text-gray-200">{{ reason(item.top_error) }}</span>
              </div>
              <span class="text-xs text-gray-500 dark:text-gray-400">{{ duration(item) }}</span>
            </div>
            <p class="mt-1 text-[11px] text-gray-500 dark:text-gray-400">
              {{ formatMonitorV3Full(item.started_at) }} → {{ item.ended_at ? formatMonitorV3Full(item.ended_at) : t('channelMonitorV3.incidents.now') }}
              · {{ t('channelMonitorV3.incidents.downSlots', { count: item.down_slots }) }}
              <template v-if="item.requests"> · {{ t('channelMonitorV3.incidents.volume', { requests: item.requests, errors: item.errors || 0 }) }}</template>
            </p>
          </li>
        </ul>
      </div>
    </div>

    <template #footer>
      <div class="flex w-full items-center justify-between gap-3 text-xs text-gray-500 dark:text-gray-400">
        <span>{{ since ? t('channelMonitorV3.report.since', { since: formatMonitorV3Full(since) }) : '' }}</span>
        <div class="flex items-center gap-2">
          <template v-if="pages > 1">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="loading || page <= 1" @click="load(page - 1)">{{ t('channelMonitorV3.incidents.prev') }}</button>
            <span class="tabular-nums">{{ page }} / {{ pages }}</span>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="loading || page >= pages" @click="load(page + 1)">{{ t('channelMonitorV3.incidents.next') }}</button>
          </template>
          <button type="button" class="btn btn-secondary btn-sm" @click="emit('close')">{{ t('common.close', 'Close') }}</button>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type { GroupPlatform } from '@/types'
import { platformBadgeLightClass, platformLabel } from '@/utils/platformColors'
import {
  MONITOR_V3_CACHE_WINDOWS,
  getIncidents,
  type MonitorV3CacheWindowKey,
  type MonitorV3ComponentStatus,
  type MonitorV3Incident,
  type MonitorV3Range,
} from '@/api/channelMonitorV3'
import { extractApiErrorMessage } from '@/utils/apiError'
import StatusBar from './StatusBar.vue'
import StatusDot from './StatusDot.vue'
import {
  MONITOR_V3_CACHE_LOW_SAMPLE_THRESHOLD,
  MONITOR_V3_COLORS,
  componentModels,
  formatMonitorV3Availability,
  formatMonitorV3CacheRate,
  formatMonitorV3Full,
  formatMonitorV3Multiplier,
  formatMonitorV3TPS,
  isMonitorV3CacheLowSample,
  resolveMonitorV3CacheWindow,
} from './monitorV3'

const PAGE_SIZE = 10

const props = defineProps<{
  show: boolean
  component: MonitorV3ComponentStatus | null
  admin: boolean
  availabilityRange: MonitorV3Range
  cacheWindow: MonitorV3CacheWindowKey
  intervalMinutes: number
  degradedTtftMs: number
  live: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'update:cache-window', value: MonitorV3CacheWindowKey): void
}>()
const { t, te } = useI18n()

const items = ref<MonitorV3Incident[]>([])
const since = ref('')
const total = ref(0)
const page = ref(1)
const loading = ref(false)
const error = ref('')
const pages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)))
let controller: AbortController | undefined

const models = computed(() => (props.component ? componentModels(props.component) : []))
const multiplierText = computed(() => (props.component ? formatMonitorV3Multiplier(props.component.multiplier) : ''))
const cacheStats = computed(() =>
  props.component
    ? resolveMonitorV3CacheWindow(props.component, props.cacheWindow)
    : { hitRate: null, sampleCount: 0 },
)
const isLowCacheSample = computed(() => isMonitorV3CacheLowSample(cacheStats.value.hitRate, cacheStats.value.sampleCount))
const effectiveThreshold = computed(() => props.component?.degraded_ttft_ms || props.degradedTtftMs || 10000)

const statusPillClass = computed(() => {
  const status = props.component?.status || 'unknown'
  return {
    operational: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300',
    degraded: 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300',
    down: 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300',
    unknown: 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300',
  }[status]
})

const samples = computed(() => props.component?.recent_ttft_samples || [])
const scaledSamples = computed(() => {
  const maxMs = Math.max(effectiveThreshold.value, ...samples.value.map((s) => s.ttft_ms), 1000)
  return samples.value.map((s) => ({
    ...s,
    height: Math.max(18, Math.min(100, Math.round((s.ttft_ms / maxMs) * 100))),
  }))
})

const ttftStats = computed(() => {
  if (!samples.value.length) return null
  const values = samples.value.map((s) => s.ttft_ms)
  const minVal = Math.min(...values)
  const maxVal = Math.max(...values)
  const avgVal = Math.round(values.reduce((acc, v) => acc + v, 0) / values.length)
  return { min: Math.round(minVal), avg: avgVal, max: Math.round(maxVal), count: values.length }
})

async function load(next: number) {
  if (!props.component) return
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  error.value = ''
  try {
    const result = await getIncidents(next, PAGE_SIZE, props.admin, current.signal, props.component.id)
    if (current.signal.aborted) return
    items.value = result.items || []
    since.value = result.since
    total.value = result.total
    page.value = result.page
  } catch (err: unknown) {
    if (current.signal.aborted) return
    error.value = extractApiErrorMessage(err, t('channelMonitorV3.incidents.loadFailed'))
  } finally {
    if (controller === current) loading.value = false
  }
}

function reason(category?: string) {
  const key = `channelMonitorV3.errors.${category || 'other'}`
  return te(key) ? t(key) : t('channelMonitorV3.errors.other')
}

function duration(item: MonitorV3Incident) {
  const end = item.ended_at ? new Date(item.ended_at).getTime() : Date.now()
  const minutes = Math.max(0, Math.round((end - new Date(item.started_at).getTime()) / 60000))
  if (minutes < 60) return t('channelMonitorV3.incidents.minutes', { count: minutes })
  const hours = Math.floor(minutes / 60)
  return t('channelMonitorV3.incidents.hours', { hours, minutes: minutes % 60 })
}

watch(
  () => [props.show, props.component?.id] as const,
  ([open, id]) => {
    if (open && id) void load(1)
    else {
      controller?.abort()
      items.value = []
      total.value = 0
    }
  },
  { immediate: true },
)
</script>
