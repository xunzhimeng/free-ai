<template>
  <article
    class="group relative flex flex-col justify-between overflow-hidden rounded-xl border bg-white/95 p-3.5 shadow-sm backdrop-blur-sm transition-all duration-200 hover:-translate-y-0.5 hover:shadow-md dark:bg-dark-800/95"
    :class="cardBorderClass"
    data-testid="monitor-v3-component"
    :data-status="component.status"
  >
    <!-- Subtle left status rail -->
    <div class="pointer-events-none absolute inset-y-2.5 left-0 w-[3px] rounded-r-full" :class="railColorClass" />

    <div class="space-y-2.5 pl-1">
      <!-- Compact Fixed-Height Header: Icon + Single-line Title & Chips + Status Pill -->
      <div class="flex items-start justify-between gap-2">
        <div class="flex min-w-0 items-center gap-2">
          <div
            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border"
            :class="iconBoxClass"
          >
            <PlatformIcon v-if="component.platform" :platform="component.platform as GroupPlatform" size="sm" />
            <StatusDot v-else size="md" :status="component.status" :label="t(`channelMonitorV3.status.${component.status}`)" />
          </div>
          <div class="min-w-0">
            <h3
              class="truncate text-[13.5px] font-bold leading-tight text-gray-900 dark:text-white"
              :title="component.description || component.name"
            >
              {{ component.name }}
            </h3>
            <div class="mt-1 flex flex-nowrap items-center gap-1 overflow-hidden">
              <span
                v-if="component.platform"
                class="inline-flex shrink-0 items-center rounded px-1.5 py-0.5 text-[10px] font-medium leading-none"
                :class="platformBadgeLightClass(component.platform)"
              >
                {{ platformLabel(component.platform) }}
              </span>
              <span
                class="inline-flex shrink-0 items-center rounded bg-sky-500/10 px-1.5 py-0.5 font-mono text-[10px] font-semibold leading-none text-sky-700 dark:bg-sky-500/15 dark:text-sky-300"
                data-testid="monitor-v3-card-multiplier"
              >
                {{ multiplierText || '—' }}
              </span>
              <span
                v-if="groupTag"
                class="min-w-0 truncate rounded bg-gray-100 px-1.5 py-0.5 text-[10px] leading-none text-gray-500 dark:bg-dark-700/80 dark:text-gray-300"
                :title="groupTag"
              >
                {{ groupTag }}
              </span>
            </div>
          </div>
        </div>

        <span
          class="inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-semibold leading-none"
          :class="statusBadgeClass"
          data-testid="monitor-v3-status-dot"
          :data-status="component.status"
        >
          <span class="h-1.5 w-1.5 rounded-full" :class="MONITOR_V3_COLORS[component.status]" />
          {{ t(`channelMonitorV3.card.statusShort.${component.status}`) }}
        </span>
      </div>

      <!-- Compact 3-Column Unified Telemetry Strip -->
      <div class="grid grid-cols-3 divide-x divide-gray-200/75 rounded-lg border border-gray-100 bg-gray-50/75 py-2 dark:divide-dark-700/80 dark:border-dark-700/80 dark:bg-dark-900/45">
        <!-- 1. Availability -->
        <div class="px-2">
          <div class="truncate text-[10px] text-gray-500 dark:text-gray-400">
            {{ t(`channelMonitorV3.card.availabilityRange.r${availabilityRange}`) }}
          </div>
          <div class="mt-0.5 text-[15px] font-extrabold tabular-nums tracking-tight" :class="availabilityClass" data-testid="monitor-v3-card-availability">
            {{ formatMonitorV3Availability(component.availability) }}
          </div>
        </div>

        <!-- 2. Real TTFT & Output TPS -->
        <div class="px-2">
          <div class="truncate text-[10px] text-gray-500 dark:text-gray-400">
            {{ t('channelMonitorV3.card.latestTtft') }}
          </div>
          <div class="mt-0.5 flex items-baseline gap-0.5 tabular-nums leading-tight">
            <span class="text-[14px] font-bold tracking-tight" :class="ttftValueClass" data-testid="monitor-v3-card-ttft">
              {{ formatMonitorV3Ms(component.latest_ttft_ms) }}
            </span>
            <span class="text-[9px] text-gray-400 dark:text-gray-500">ms</span>
          </div>
          <div class="flex items-baseline gap-0.5 text-[10px] tabular-nums leading-tight text-gray-500 dark:text-gray-400">
            <span class="font-semibold text-gray-700 dark:text-gray-200" data-testid="monitor-v3-card-tps">
              {{ formatMonitorV3TPS(component.observed_tps) }}
            </span>
            <span class="text-[9px]">tok/s</span>
          </div>
        </div>

        <!-- 3. Switchable Gateway Cache Bar (30m / 1h / 2h / 6h / 24h) -->
        <div
          class="px-2"
          :title="isLowCacheSample ? t('channelMonitorV3.card.lowSampleHint', { count: cacheStats.sampleCount, min: MONITOR_V3_CACHE_LOW_SAMPLE_THRESHOLD }) : undefined"
        >
          <div class="flex items-center justify-between gap-0.5 text-[10px] text-gray-500 dark:text-gray-400">
            <span class="truncate">{{ t('channelMonitorV3.card.cacheRate') }}</span>
            <button
              type="button"
              class="shrink-0 rounded bg-gray-200/70 px-1 py-px text-[9px] font-medium text-gray-600 transition hover:bg-primary-500/15 hover:text-primary-700 dark:bg-dark-700 dark:text-gray-300 dark:hover:bg-primary-500/20 dark:hover:text-primary-300"
              :title="t('channelMonitorV3.card.switchCacheWindowHint')"
              data-testid="monitor-v3-card-cache-window"
              @click="emit('cycle-cache-window')"
            >
              {{ t(`channelMonitorV3.card.window.${cacheWindow}`) }}
            </button>
          </div>
          <div class="mt-0.5 flex items-baseline justify-between gap-1 tabular-nums leading-tight">
            <span
              class="text-[14px] font-bold"
              :class="cacheValueClass"
              :data-low-sample="isLowCacheSample ? 'true' : undefined"
              data-testid="monitor-v3-card-cache"
            >
              {{ formatMonitorV3CacheRate(cacheStats.hitRate) }}
            </span>
            <span
              v-if="hasCacheRate"
              class="truncate text-[9px]"
              :class="isLowCacheSample ? 'rounded bg-amber-500/15 px-1 font-semibold text-amber-700 dark:bg-amber-500/20 dark:text-amber-300' : 'text-gray-400 dark:text-gray-500'"
              data-testid="monitor-v3-card-cache-samples"
            >
              {{ isLowCacheSample ? `⚠ ${cacheStats.sampleCount}` : cacheStats.sampleCount || '' }}
            </span>
          </div>
          <div class="mt-1 h-1 w-full overflow-hidden rounded-full bg-gray-200/80 dark:bg-dark-700">
            <div
              v-if="hasCacheRate"
              class="h-full rounded-full transition-all duration-300"
              :class="cacheBarClass"
              :style="{ width: `${cachePercent}%` }"
            />
          </div>
          <div
            v-if="isLowCacheSample"
            class="mt-0.5 truncate text-[9px] font-medium leading-tight text-amber-600 dark:text-amber-400"
            data-testid="monitor-v3-card-cache-warning"
          >
            {{ t('channelMonitorV3.card.lowSampleShort') }}
          </div>
        </div>
      </div>

      <!-- Compact TTFT Sparkline (no nested card box) -->
      <div>
        <div class="flex items-center justify-between gap-2 text-[10px]">
          <div class="flex items-center gap-1 text-gray-500 dark:text-gray-400">
            <span>{{ t('channelMonitorV3.card.recentTtft') }}</span>
            <span class="tabular-nums text-gray-400 dark:text-gray-500">({{ samples.length }}/{{ SAMPLE_SLOTS }})</span>
          </div>
          <span class="tabular-nums font-semibold text-gray-700 dark:text-gray-200">
            {{ formatMonitorV3TTFTSeconds(component.latest_ttft_ms) }}
            <span class="font-normal text-gray-400 dark:text-gray-500">{{ t('channelMonitorV3.card.latestRequest') }}</span>
          </span>
        </div>

        <div class="relative mt-1 h-8 w-full" data-testid="monitor-v3-card-ttft-bars">
          <svg
            v-if="sparkPoints.length"
            class="h-full w-full overflow-visible"
            :viewBox="`0 0 ${SPARK_W} ${SPARK_H}`"
            preserveAspectRatio="none"
            role="img"
            :aria-label="t('channelMonitorV3.card.recentTtft')"
          >
            <defs>
              <linearGradient :id="gradientId" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" :stop-color="sparkStrokeColor" stop-opacity="0.24" />
                <stop offset="100%" :stop-color="sparkStrokeColor" stop-opacity="0.02" />
              </linearGradient>
            </defs>
            <line
              x1="0"
              :y1="SPARK_H / 2"
              :x2="SPARK_W"
              :y2="SPARK_H / 2"
              stroke="currentColor"
              stroke-dasharray="2 3"
              stroke-width="0.75"
              class="text-gray-200/80 dark:text-dark-600/80"
            />
            <path v-if="sparkAreaPath" :d="sparkAreaPath" :fill="`url(#${gradientId})`" />
            <path
              v-if="sparkLinePath"
              :d="sparkLinePath"
              fill="none"
              :stroke="sparkStrokeColor"
              stroke-width="1.6"
              stroke-linecap="round"
              stroke-linejoin="round"
              vector-effect="non-scaling-stroke"
            />
            <circle
              v-for="(pt, idx) in sparkPoints"
              :key="idx"
              :cx="pt.x"
              :cy="pt.y"
              :r="pt.status !== 'operational' || idx === sparkPoints.length - 1 ? 2.4 : 1.5"
              :fill="pt.color"
              class="cursor-pointer transition-opacity hover:opacity-80"
              data-testid="monitor-v3-ttft-sample"
            >
              <title>{{ `${Math.round(pt.ttft_ms)} ms · ${formatMonitorV3Full(pt.created_at)}` }}</title>
            </circle>
          </svg>
          <div v-else class="flex h-full items-center justify-center text-[10px] text-gray-400 dark:text-gray-500">
            {{ t('channelMonitorV3.report.noTtftSamples') }}
          </div>
        </div>
      </div>

      <!-- Segmented Status Timeline (capped to 36 crisp pills on compact cards; full history in Report) -->
      <div>
        <div class="mb-1.5 flex items-center justify-between gap-2 text-[10px]">
          <span class="font-medium text-gray-500 dark:text-gray-400">
            {{ t('channelMonitorV3.card.recentRecords', { count: cardCells.length }) }}
          </span>
          <span class="text-gray-400 dark:text-gray-500">
            {{ t('channelMonitorV3.card.slotInterval', { count: intervalMinutes }) }}
          </span>
        </div>
        <StatusBar
          :cells="cardCells"
          :interval-minutes="intervalMinutes"
          :label="t('channelMonitorV3.page.historyOf', { name: component.name })"
          :active="cardActiveIndex"
          :live="live"
          @inspect="(event, cell, index) => emit('inspect', event, cell, index + cardCellOffset)"
          @leave="emit('leave')"
        />
        <div class="mt-1 flex items-center justify-between text-[9px] font-medium uppercase tracking-wider text-gray-400 dark:text-gray-500">
          <span>PAST</span>
          <span>NOW</span>
        </div>
      </div>
    </div>

    <!-- Slim Footer -->
    <div class="mt-2 flex items-center justify-between gap-2 border-t border-gray-100 pt-2 pl-1 dark:border-dark-700/80">
      <span
        v-if="componentModels(component).length"
        class="min-w-0 truncate text-[10px] text-gray-400 dark:text-gray-500"
        :title="componentModels(component).join(', ')"
      >
        {{ componentModels(component).join(', ') }}
      </span>
      <span v-else class="truncate text-[10px] text-gray-400 dark:text-gray-500">
        {{ categoryName }}
      </span>
      <button
        type="button"
        class="inline-flex shrink-0 items-center gap-1 rounded-md bg-gray-100/90 px-2 py-1 text-[11px] font-medium text-gray-700 transition hover:bg-gray-200/80 dark:bg-dark-700/80 dark:text-gray-200 dark:hover:bg-dark-600"
        data-testid="monitor-v3-card-report"
        @click="emit('open-report')"
      >
        <Icon name="document" size="xs" />
        {{ t('channelMonitorV3.card.report') }}
      </button>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type { GroupPlatform } from '@/types'
import {
  platformBadgeLightClass,
  platformBorderClass,
  platformIconClass,
  platformLabel,
} from '@/utils/platformColors'
import type {
  MonitorV3CacheWindowKey,
  MonitorV3Cell,
  MonitorV3ComponentStatus,
  MonitorV3Range,
} from '@/api/channelMonitorV3'
import StatusBar from './StatusBar.vue'
import StatusDot from './StatusDot.vue'
import {
  MONITOR_V3_CACHE_LOW_SAMPLE_THRESHOLD,
  MONITOR_V3_COLORS,
  componentModels,
  formatMonitorV3Availability,
  formatMonitorV3CacheRate,
  formatMonitorV3Full,
  formatMonitorV3Ms,
  formatMonitorV3Multiplier,
  formatMonitorV3TPS,
  formatMonitorV3TTFTSeconds,
  isMonitorV3CacheLowSample,
  resolveMonitorV3CacheWindow,
} from './monitorV3'

const SAMPLE_SLOTS = 30
const CARD_MAX_CELLS = 36
const SPARK_W = 240
const SPARK_H = 34

const props = defineProps<{
  component: MonitorV3ComponentStatus
  categoryName: string
  availabilityRange: MonitorV3Range
  cacheWindow: MonitorV3CacheWindowKey
  intervalMinutes: number
  degradedTtftMs: number
  activeIndex: number | null
  live: boolean
}>()

const emit = defineEmits<{
  (e: 'inspect', event: Event, cell: MonitorV3Cell, index: number): void
  (e: 'leave'): void
  (e: 'open-report'): void
  (e: 'cycle-cache-window'): void
}>()

const { t } = useI18n()
const gradientId = `ttft-spark-${useId()}`

const multiplierText = computed(() => formatMonitorV3Multiplier(props.component.multiplier))

const cardCellOffset = computed(() => Math.max(0, props.component.cells.length - CARD_MAX_CELLS))
const cardCells = computed(() => props.component.cells.slice(cardCellOffset.value))
const cardActiveIndex = computed(() => {
  if (props.activeIndex == null) return null
  const shifted = props.activeIndex - cardCellOffset.value
  return shifted >= 0 && shifted < cardCells.value.length ? shifted : null
})

const groupTag = computed(() => {
  if (props.component.group_name && props.component.group_name !== props.component.name) {
    return props.component.group_name
  }
  return props.component.group_name || props.categoryName || ''
})

const effectiveThreshold = computed(() => props.component.degraded_ttft_ms || props.degradedTtftMs || 10000)

const cardBorderClass = computed(() => {
  if (props.component.status === 'down') return 'border-red-300/80 dark:border-red-500/40'
  if (props.component.status === 'degraded') return 'border-amber-300/80 dark:border-amber-500/40'
  return 'border-gray-200/85 dark:border-dark-700'
})

const railColorClass = computed(() => ({
  operational: 'bg-[#22c39b]',
  degraded: 'bg-[#f6b928]',
  down: 'bg-[#f2715a]',
  unknown: 'bg-gray-300 dark:bg-dark-500',
}[props.component.status]))

const iconBoxClass = computed(() => {
  if (props.component.platform) {
    return `${platformBorderClass(props.component.platform)} ${platformIconClass(props.component.platform)} bg-gray-50/90 dark:bg-dark-900/70`
  }
  return 'border-gray-200 bg-gray-50 dark:border-dark-600 dark:bg-dark-900/70'
})

const statusBadgeClass = computed(() => ({
  operational: 'bg-emerald-500/12 text-emerald-700 ring-1 ring-emerald-500/25 dark:bg-emerald-500/15 dark:text-emerald-300',
  degraded: 'bg-amber-500/12 text-amber-700 ring-1 ring-amber-500/25 dark:bg-amber-500/15 dark:text-amber-300',
  down: 'bg-red-500/12 text-red-700 ring-1 ring-red-500/25 dark:bg-red-500/15 dark:text-red-300',
  unknown: 'bg-gray-500/10 text-gray-600 ring-1 ring-gray-400/25 dark:bg-dark-700 dark:text-gray-300',
}[props.component.status]))

const ttftValueClass = computed(() => {
  const ms = props.component.latest_ttft_ms
  if (ms == null || ms <= 0) return 'text-gray-400 dark:text-gray-500'
  if (ms > effectiveThreshold.value * 2) return 'text-[#e2553f] dark:text-[#f2715a]'
  if (ms > effectiveThreshold.value) return 'text-amber-600 dark:text-amber-400'
  return 'text-gray-900 dark:text-white'
})

const cacheStats = computed(() => resolveMonitorV3CacheWindow(props.component, props.cacheWindow))
const hasCacheRate = computed(() => cacheStats.value.hitRate != null && Number.isFinite(cacheStats.value.hitRate))
const isLowCacheSample = computed(() => isMonitorV3CacheLowSample(cacheStats.value.hitRate, cacheStats.value.sampleCount))
const cachePercent = computed(() => (hasCacheRate.value ? Math.min(100, Math.max(0, Number(cacheStats.value.hitRate))) : 0))

const cacheValueClass = computed(() => {
  if (!hasCacheRate.value) return 'text-gray-400 dark:text-gray-500'
  if (isLowCacheSample.value) return 'text-amber-600 dark:text-amber-400'
  return 'text-gray-900 dark:text-white'
})

const cacheBarClass = computed(() => {
  if (isLowCacheSample.value) return 'bg-amber-400/75'
  const rate = cachePercent.value
  if (rate >= 70) return 'bg-[#22c39b]'
  if (rate >= 30) return 'bg-[#f6b928]'
  return 'bg-sky-400'
})

const availabilityClass = computed(() => {
  const val = props.component.availability
  if (val == null || !Number.isFinite(val)) return 'text-gray-400 dark:text-gray-500'
  if (val >= 95) return 'text-[#18a984] dark:text-[#22c39b]'
  if (val >= 80) return 'text-amber-600 dark:text-[#f6b928]'
  return 'text-[#e2553f] dark:text-[#f2715a]'
})

const samples = computed(() => (props.component.recent_ttft_samples || []).slice(-SAMPLE_SLOTS))

const STATUS_HEX: Record<string, string> = {
  operational: '#22c39b',
  degraded: '#f59e0b',
  down: '#f2715a',
  unknown: '#94a3b8',
}

const sparkStrokeColor = computed(() => {
  const latest = samples.value[samples.value.length - 1]
  if (latest && latest.status !== 'operational') return STATUS_HEX[latest.status] || '#22c39b'
  return '#22c39b'
})

const sparkPoints = computed(() => {
  const raw = samples.value
  if (!raw.length) return []
  const padX = 4
  const padY = 4
  const usableW = SPARK_W - padX * 2
  const usableH = SPARK_H - padY * 2
  // Use a soft ceiling so one outlier spike does not flatten the entire curve.
  const sorted = [...raw.map((s) => s.ttft_ms)].sort((a, b) => a - b)
  const p90 = sorted[Math.min(sorted.length - 1, Math.floor(sorted.length * 0.9))]
  const ceiling = Math.max(p90 * 1.35, 1200)
  const step = raw.length > 1 ? usableW / (raw.length - 1) : 0
  return raw.map((sample, i) => {
    const ratio = Math.min(1, Math.max(0.06, sample.ttft_ms / ceiling))
    const x = raw.length === 1 ? SPARK_W - padX : padX + i * step
    const y = SPARK_H - padY - ratio * usableH
    return {
      ...sample,
      x: Number(x.toFixed(1)),
      y: Number(y.toFixed(1)),
      color: STATUS_HEX[sample.status] || '#22c39b',
    }
  })
})

const sparkLinePath = computed(() => {
  const pts = sparkPoints.value
  if (pts.length < 2) return ''
  return pts.map((pt, i) => `${i === 0 ? 'M' : 'L'}${pt.x},${pt.y}`).join(' ')
})

const sparkAreaPath = computed(() => {
  const pts = sparkPoints.value
  if (pts.length < 2) return ''
  const first = pts[0]
  const last = pts[pts.length - 1]
  return `${sparkLinePath.value} L${last.x},${SPARK_H} L${first.x},${SPARK_H} Z`
})
</script>
