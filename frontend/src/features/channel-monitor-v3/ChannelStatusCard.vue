<template>
  <article
    class="group relative flex flex-col justify-between overflow-hidden rounded-2xl border bg-white p-4 shadow-sm transition-all duration-200 hover:-translate-y-0.5 hover:shadow-md dark:bg-dark-800/95"
    :class="cardBorderClass"
    data-testid="monitor-v3-component"
    :data-status="component.status"
  >
    <!-- Subtle top accent bar matching platform or outage severity -->
    <div class="pointer-events-none absolute inset-x-0 top-0 h-0.5" :class="topAccentClass" />

    <div class="space-y-3">
      <!-- Row 1: Platform Icon + Name + Status Pill + Tags -->
      <div class="flex items-start justify-between gap-2.5">
        <div class="flex min-w-0 items-start gap-2.5">
          <div
            class="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border"
            :class="iconBoxClass"
          >
            <PlatformIcon v-if="component.platform" :platform="component.platform as GroupPlatform" size="md" />
            <StatusDot v-else size="md" :status="component.status" :label="t(`channelMonitorV3.status.${component.status}`)" />
          </div>
          <div class="min-w-0">
            <h3
              class="truncate text-[15px] font-bold leading-snug text-gray-900 dark:text-white"
              :title="component.description || component.name"
            >
              {{ component.name }}
            </h3>
            <div class="mt-1 flex flex-wrap items-center gap-1.5">
              <span
                v-if="component.platform"
                class="inline-flex items-center rounded-md px-1.5 py-0.5 text-[11px] font-medium leading-none"
                :class="platformBadgeLightClass(component.platform)"
              >
                {{ platformLabel(component.platform) }}
              </span>
              <span
                v-if="groupTag"
                class="max-w-[150px] truncate rounded-md bg-gray-100 px-1.5 py-0.5 text-[11px] font-medium leading-none text-gray-600 dark:bg-dark-700/90 dark:text-gray-300"
                :title="groupTag"
              >
                {{ groupTag }}
              </span>
            </div>
          </div>
        </div>

        <span
          class="inline-flex shrink-0 items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-semibold leading-none"
          :class="statusBadgeClass"
          data-testid="monitor-v3-status-dot"
          :data-status="component.status"
        >
          <span class="h-1.5 w-1.5 rounded-full" :class="MONITOR_V3_COLORS[component.status]" />
          {{ t(`channelMonitorV3.card.statusShort.${component.status}`) }}
        </span>
      </div>

      <!-- Row 2: Latest Real TTFT & Observed Output Speed -->
      <div class="grid grid-cols-2 gap-2">
        <div class="rounded-xl border border-gray-100 bg-gray-50/80 px-3 py-2.5 dark:border-dark-700/80 dark:bg-dark-900/50">
          <div class="flex items-center gap-1 text-[11px] text-gray-500 dark:text-gray-400">
            <Icon name="bolt" size="xs" class="shrink-0 text-amber-500/80" />
            <span class="truncate">{{ t('channelMonitorV3.card.latestTtft') }}</span>
          </div>
          <div class="mt-1.5 flex items-baseline gap-1 tabular-nums">
            <span class="text-lg font-bold tracking-tight" :class="ttftValueClass" data-testid="monitor-v3-card-ttft">
              {{ formatMonitorV3Ms(component.latest_ttft_ms) }}
            </span>
            <span class="text-[11px] font-medium text-gray-400 dark:text-gray-500">ms</span>
          </div>
        </div>

        <div class="rounded-xl border border-gray-100 bg-gray-50/80 px-3 py-2.5 dark:border-dark-700/80 dark:bg-dark-900/50">
          <div class="flex items-center gap-1 text-[11px] text-gray-500 dark:text-gray-400">
            <Icon name="bolt" size="xs" class="shrink-0 text-sky-500/80" />
            <span class="truncate">{{ t('channelMonitorV3.card.observedTps') }}</span>
          </div>
          <div class="mt-1.5 flex items-baseline gap-1 tabular-nums">
            <span class="text-lg font-bold tracking-tight text-gray-900 dark:text-white" data-testid="monitor-v3-card-tps">
              {{ formatMonitorV3TPS(component.observed_tps) }}
            </span>
            <span class="text-[11px] font-medium text-gray-400 dark:text-gray-500">tok/s</span>
          </div>
        </div>
      </div>

      <!-- Row 3: Effective Multiplier & 30m Gateway Cache Hit Rate -->
      <div class="grid grid-cols-2 gap-2">
        <div
          class="flex flex-col justify-between rounded-xl border border-sky-200/70 bg-sky-50/70 px-3 py-2.5 dark:border-sky-500/20 dark:bg-sky-500/10"
        >
          <span class="text-[11px] font-medium text-sky-700/80 dark:text-sky-300/80">
            {{ t('channelMonitorV3.card.multiplier') }}
          </span>
          <div
            class="mt-1.5 font-mono text-base font-bold tabular-nums tracking-tight text-sky-700 dark:text-sky-300"
            data-testid="monitor-v3-card-multiplier"
          >
            {{ multiplierText || '—' }}
          </div>
        </div>

        <div class="rounded-xl border border-gray-100 bg-gray-50/80 px-3 py-2 dark:border-dark-700/80 dark:bg-dark-900/50">
          <div class="flex items-center justify-between gap-1 text-[11px] text-gray-500 dark:text-gray-400">
            <span class="truncate">{{ t('channelMonitorV3.card.cacheRate') }}</span>
            <span class="shrink-0 text-[10px] text-gray-400 dark:text-gray-500">{{ t('channelMonitorV3.card.window30m') }}</span>
          </div>
          <div class="mt-1.5 flex items-center gap-2">
            <svg class="h-7 w-7 shrink-0 -rotate-90" viewBox="0 0 32 32" aria-hidden="true">
              <circle
                cx="16"
                cy="16"
                r="12"
                fill="none"
                stroke="currentColor"
                stroke-width="3"
                class="text-gray-200 dark:text-dark-600"
                :stroke-dasharray="hasCacheRate ? undefined : '3 3'"
              />
              <circle
                v-if="hasCacheRate"
                cx="16"
                cy="16"
                r="12"
                fill="none"
                stroke="currentColor"
                stroke-width="3"
                stroke-linecap="round"
                :class="cacheRingClass"
                :stroke-dasharray="RING_CIRCUMFERENCE"
                :stroke-dashoffset="cacheRingOffset"
              />
            </svg>
            <div class="min-w-0 leading-tight">
              <div class="text-xs font-bold tabular-nums text-gray-900 dark:text-white" data-testid="monitor-v3-card-cache">
                {{ formatMonitorV3CacheRate(component.cache_hit_rate) }}
              </div>
              <div class="mt-0.5 truncate text-[10px] text-gray-400 dark:text-gray-500">
                {{
                  hasCacheRate && component.cache_sample_count
                    ? t('channelMonitorV3.card.cacheSamples', { count: component.cache_sample_count })
                    : t('channelMonitorV3.card.noCacheSamples')
                }}
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Row 4: Recent 30 Real-Request TTFT Mini Bar Chart -->
      <div class="pt-0.5">
        <div class="flex items-center justify-between gap-2 text-[11px]">
          <span class="text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.card.recentTtft') }}</span>
          <span class="text-gray-400 dark:text-gray-500">{{ t('channelMonitorV3.card.sampleLimit', { count: SAMPLE_SLOTS }) }}</span>
        </div>
        <div class="mt-1 flex items-baseline gap-1.5 tabular-nums">
          <span class="text-sm font-semibold text-gray-800 dark:text-gray-100">
            {{ formatMonitorV3TTFTSeconds(component.latest_ttft_ms) }}
          </span>
          <span class="text-[11px] text-gray-400 dark:text-gray-500">{{ t('channelMonitorV3.card.latestRequest') }}</span>
        </div>
        <div
          class="mt-1.5 flex h-7 w-full items-end gap-[2px]"
          :aria-label="t('channelMonitorV3.card.recentTtft')"
          data-testid="monitor-v3-card-ttft-bars"
        >
          <template v-for="(slot, idx) in ttftSlots" :key="idx">
            <span
              v-if="slot"
              class="min-w-0 flex-1 rounded-[2px] transition-all"
              :class="MONITOR_V3_COLORS[slot.status]"
              :style="{ height: `${slot.height}%` }"
              :title="`${Math.round(slot.ttft_ms)} ms · ${formatMonitorV3Full(slot.created_at)}`"
              data-testid="monitor-v3-ttft-sample"
            />
            <span
              v-else
              class="h-1.5 min-w-0 flex-1 rounded-full bg-gray-200/90 dark:bg-dark-600/80"
              aria-hidden="true"
            />
          </template>
        </div>
      </div>

      <!-- Row 5: Availability -->
      <div class="flex items-baseline justify-between gap-2 border-t border-gray-100 pt-2.5 dark:border-dark-700/80">
        <span class="text-xs text-gray-500 dark:text-gray-400">
          {{ t(`channelMonitorV3.card.availabilityRange.r${availabilityRange}`) }}
        </span>
        <span class="text-2xl font-bold tabular-nums tracking-tight" :class="availabilityClass" data-testid="monitor-v3-card-availability">
          {{ formatMonitorV3Availability(component.availability) }}
        </span>
      </div>

      <!-- Row 6: Recent Slot Records (StatusBar) -->
      <div>
        <div class="mb-1.5 flex items-center justify-between gap-2 text-[11px] text-gray-400 dark:text-gray-500">
          <span>{{ t('channelMonitorV3.card.recentRecords', { count: component.cells.length }) }}</span>
          <span>{{ t('channelMonitorV3.card.slotInterval', { count: intervalMinutes }) }}</span>
        </div>
        <StatusBar
          :cells="component.cells"
          :interval-minutes="intervalMinutes"
          :label="t('channelMonitorV3.page.historyOf', { name: component.name })"
          :active="activeIndex"
          :live="live"
          @inspect="(event, cell, index) => emit('inspect', event, cell, index)"
          @leave="emit('leave')"
        />
        <div class="mt-1 flex items-center justify-between text-[10px] font-medium uppercase tracking-wider text-gray-400 dark:text-gray-500">
          <span>PAST</span>
          <span>NOW</span>
        </div>
      </div>
    </div>

    <!-- Row 7: Footer Report Action -->
    <div class="mt-3 flex items-center justify-between gap-2 border-t border-gray-100 pt-2.5 dark:border-dark-700/80">
      <span
        v-if="componentModels(component).length"
        class="min-w-0 truncate text-[11px] text-gray-400 dark:text-gray-500"
        :title="componentModels(component).join(', ')"
      >
        {{ componentModels(component).join(', ') }}
      </span>
      <span v-else class="text-[11px] text-gray-400 dark:text-gray-500">
        {{ categoryName }}
      </span>
      <button
        type="button"
        class="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-gray-200 bg-gray-50 px-3 py-1.5 text-xs font-medium text-gray-700 transition hover:border-gray-300 hover:bg-gray-100 dark:border-dark-600 dark:bg-dark-700/70 dark:text-gray-200 dark:hover:bg-dark-600"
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
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type { GroupPlatform } from '@/types'
import {
  platformAccentBarClass,
  platformBadgeLightClass,
  platformBorderClass,
  platformIconClass,
  platformLabel,
} from '@/utils/platformColors'
import type { MonitorV3Cell, MonitorV3ComponentStatus, MonitorV3Range } from '@/api/channelMonitorV3'
import StatusBar from './StatusBar.vue'
import StatusDot from './StatusDot.vue'
import {
  MONITOR_V3_COLORS,
  componentModels,
  formatMonitorV3Availability,
  formatMonitorV3CacheRate,
  formatMonitorV3Full,
  formatMonitorV3Ms,
  formatMonitorV3Multiplier,
  formatMonitorV3TPS,
  formatMonitorV3TTFTSeconds,
} from './monitorV3'

const SAMPLE_SLOTS = 30
const RING_CIRCUMFERENCE = 2 * Math.PI * 12

const props = defineProps<{
  component: MonitorV3ComponentStatus
  categoryName: string
  availabilityRange: MonitorV3Range
  intervalMinutes: number
  degradedTtftMs: number
  activeIndex: number | null
  live: boolean
}>()

const emit = defineEmits<{
  (e: 'inspect', event: Event, cell: MonitorV3Cell, index: number): void
  (e: 'leave'): void
  (e: 'open-report'): void
}>()

const { t } = useI18n()

const multiplierText = computed(() => formatMonitorV3Multiplier(props.component.multiplier))

const groupTag = computed(() => {
  if (props.component.group_name && props.component.group_name !== props.component.name) {
    return props.component.group_name
  }
  return props.component.group_name || props.categoryName || ''
})

const effectiveThreshold = computed(() => props.component.degraded_ttft_ms || props.degradedTtftMs || 10000)

const cardBorderClass = computed(() => {
  if (props.component.status === 'down') {
    return 'border-red-300/80 dark:border-red-500/40'
  }
  if (props.component.status === 'degraded') {
    return 'border-amber-300/80 dark:border-amber-500/40'
  }
  return 'border-gray-200/85 dark:border-dark-700'
})

const topAccentClass = computed(() => {
  if (props.component.status === 'down') return 'bg-gradient-to-r from-[#f2715a] to-red-500'
  if (props.component.status === 'degraded') return 'bg-gradient-to-r from-[#f6b928] to-amber-500'
  if (props.component.platform) return platformAccentBarClass(props.component.platform)
  return 'bg-gradient-to-r from-[#22c39b] to-emerald-500'
})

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

const hasCacheRate = computed(() => props.component.cache_hit_rate != null && Number.isFinite(props.component.cache_hit_rate))

const cacheRingOffset = computed(() => {
  if (!hasCacheRate.value) return RING_CIRCUMFERENCE
  const pct = Math.min(100, Math.max(0, Number(props.component.cache_hit_rate)))
  return RING_CIRCUMFERENCE * (1 - pct / 100)
})

const cacheRingClass = computed(() => {
  const rate = Number(props.component.cache_hit_rate ?? 0)
  if (rate >= 70) return 'text-[#22c39b]'
  if (rate >= 30) return 'text-[#f6b928]'
  return 'text-sky-400'
})

const availabilityClass = computed(() => {
  const val = props.component.availability
  if (val == null || !Number.isFinite(val)) return 'text-gray-400 dark:text-gray-500'
  if (val >= 95) return 'text-[#18a984] dark:text-[#22c39b]'
  if (val >= 80) return 'text-amber-600 dark:text-[#f6b928]'
  return 'text-[#e2553f] dark:text-[#f2715a]'
})

const ttftSlots = computed(() => {
  const raw = (props.component.recent_ttft_samples || []).slice(-SAMPLE_SLOTS)
  const maxMs = Math.max(effectiveThreshold.value, ...raw.map((s) => s.ttft_ms), 1000)
  const padCount = Math.max(0, SAMPLE_SLOTS - raw.length)
  const leading = Array.from({ length: padCount }, () => null)
  const filled = raw.map((sample) => ({
    ...sample,
    height: Math.max(24, Math.min(100, Math.round((sample.ttft_ms / maxMs) * 100))),
  }))
  return [...leading, ...filled]
})
</script>
