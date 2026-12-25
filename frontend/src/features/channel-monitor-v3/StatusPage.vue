<template>
  <div class="space-y-4 sm:space-y-5" data-testid="monitor-v3-page">
    <!-- Loading skeleton -->
    <div v-if="!status && loading" class="space-y-4" aria-busy="true">
      <div class="h-14 animate-pulse rounded-2xl bg-gray-100 dark:bg-dark-800" />
      <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        <div v-for="i in 8" :key="i" class="h-56 animate-pulse rounded-xl bg-gray-100 dark:bg-dark-800" />
      </div>
    </div>

    <template v-else-if="status">
      <!-- Compact Featured Banner (optional, admin-pinned) -->
      <section
        v-if="status.featured"
        class="rounded-2xl border border-gray-200/80 bg-white p-4 shadow-sm dark:border-dark-700 dark:bg-dark-800 sm:p-5"
        data-testid="monitor-v3-featured"
      >
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="truncate text-lg font-bold text-gray-900 dark:text-white" :title="status.featured.description || status.featured.name">
                {{ status.featured.name }}
              </h2>
              <span
                v-if="multiplier(status.featured)"
                class="rounded-md bg-sky-500/10 px-1.5 py-0.5 font-mono text-xs font-semibold text-sky-700 dark:text-sky-300"
              >
                {{ multiplier(status.featured) }}
              </span>
            </div>
            <div class="mt-1.5 flex flex-wrap items-center gap-2 text-xs text-gray-600 dark:text-gray-300">
              <StatusDot :status="status.featured.status" :label="t(`channelMonitorV3.status.${status.featured.status}`)" />
              <span data-testid="monitor-v3-featured-status">{{ t(`channelMonitorV3.headline.${status.featured.status}`) }}</span>
              <span class="text-gray-400 dark:text-gray-500">·</span>
              <span class="text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.page.statsSince', { time: formatMonitorV3Full(status.availability_since), zone: timezoneLabel }) }}</span>
              <template v-if="status.featured.requests">
                <span class="text-gray-400 dark:text-gray-500">·</span>
                <span class="text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.page.requestCount', { count: status.featured.requests }) }}</span>
              </template>
              <span class="text-gray-400 dark:text-gray-500">·</span>
              <span class="text-gray-500 dark:text-gray-400" data-testid="monitor-v3-data-through">{{ freshness }}</span>
            </div>
          </div>
          <div class="shrink-0 text-right">
            <div class="text-2xl font-bold tabular-nums tracking-tight text-gray-900 dark:text-white sm:text-3xl" data-testid="monitor-v3-featured-availability">
              {{ formatMonitorV3Availability(status.featured.availability) }}
            </div>
            <div class="mt-0.5 text-[11px] text-gray-500 dark:text-gray-400">{{ t(`channelMonitorV3.page.availabilityRange.r${status.availability_range}`) }}</div>
          </div>
        </div>
        <StatusBar
          class="mt-3"
          size="lg"
          live
          :cells="status.featured.cells"
          :interval-minutes="status.interval_minutes"
          :label="t('channelMonitorV3.page.historyOf', { name: status.featured.name })"
          :active="activeIndex(status.featured)"
          @inspect="(event, cell, index) => openDetail(event, status!.featured!, cell, index)"
          @leave="scheduleClose"
        />
      </section>

      <!-- Top Filter, Search, Status Summary & Window Controls -->
      <section class="space-y-2.5 rounded-2xl border border-gray-200/80 bg-white p-3 shadow-sm dark:border-dark-700 dark:bg-dark-800 sm:p-3.5">
        <!-- Row 1: Status quick filters + Search + Sort + Refresh -->
        <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <div class="flex flex-wrap items-center gap-1.5" role="tablist" :aria-label="t('channelMonitorV3.filters.statusLabel')" data-testid="monitor-v3-status-filters">
            <button
              type="button"
              class="inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-semibold transition"
              :class="statusFilter === 'all'
                ? 'bg-gray-900 text-white shadow-sm dark:bg-white dark:text-gray-900'
                : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-300 dark:hover:bg-dark-600'"
              data-testid="monitor-v3-status-filter-all"
              @click="statusFilter = 'all'"
            >
              {{ t('channelMonitorV3.filters.all') }}
              <span class="tabular-nums opacity-75">{{ statusCounts.all }}</span>
            </button>
            <button
              v-for="item in statusFilterOptions"
              :key="item.key"
              type="button"
              class="inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-semibold transition"
              :class="statusFilter === item.key ? item.activeClass : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-300 dark:hover:bg-dark-600'"
              :data-testid="`monitor-v3-status-filter-${item.key}`"
              @click="statusFilter = statusFilter === item.key ? 'all' : item.key"
            >
              <span class="h-2 w-2 rounded-full" :class="MONITOR_V3_COLORS[item.key]" />
              {{ t(`channelMonitorV3.card.statusShort.${item.key}`) }}
              <span class="tabular-nums opacity-80">{{ item.count }}</span>
            </button>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <slot name="actions" />
            <div class="relative min-w-[180px] flex-1 sm:w-56 sm:flex-none">
              <Icon name="search" size="xs" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
              <input
                v-model="searchQuery"
                type="search"
                class="w-full rounded-lg border border-gray-200 bg-gray-50/80 py-1.5 pl-8 pr-3 text-xs text-gray-800 outline-none transition placeholder:text-gray-400 focus:border-primary-500 focus:bg-white focus:ring-2 focus:ring-primary-500/20 dark:border-dark-600 dark:bg-dark-900/60 dark:text-gray-100 dark:focus:bg-dark-900"
                :placeholder="t('channelMonitorV3.filters.searchPlaceholder')"
                :aria-label="t('channelMonitorV3.filters.searchPlaceholder')"
                data-testid="monitor-v3-search"
              />
            </div>

            <!-- Cache hit rate window selector (30m / 1h / 2h) -->
            <div
              class="inline-flex items-center rounded-lg border border-gray-200 bg-gray-50/80 p-0.5 dark:border-dark-600 dark:bg-dark-900/60"
              role="group"
              :aria-label="t('channelMonitorV3.filters.cacheWindowLabel')"
              data-testid="monitor-v3-cache-window-group"
            >
              <span class="px-1.5 text-[11px] text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.card.cacheRate') }}</span>
              <button
                v-for="win in MONITOR_V3_CACHE_WINDOWS"
                :key="win"
                type="button"
                class="rounded-md px-2 py-1 text-[11px] font-semibold transition"
                :class="cacheWindow === win
                  ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                  : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'"
                :data-testid="`monitor-v3-cache-window-${win}`"
                @click="setCacheWindow(win)"
              >
                {{ t(`channelMonitorV3.card.window.${win}`) }}
              </button>
            </div>

            <label class="sr-only" for="monitor-v3-sort">{{ t('channelMonitorV3.page.sortLabel') }}</label>
            <select
              id="monitor-v3-sort"
              v-model="sortMode"
              class="rounded-lg border border-gray-200 bg-white px-2.5 py-1.5 text-xs font-medium text-gray-700 outline-none transition focus:border-primary-500 focus:ring-2 focus:ring-primary-500/20 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200"
              :aria-label="t('channelMonitorV3.page.sortLabel')"
              data-testid="monitor-v3-sort"
            >
              <option value="default">{{ t('channelMonitorV3.page.sortDefault') }}</option>
              <option value="availability">{{ t('channelMonitorV3.page.sortAvailability') }}</option>
              <option value="ttft">{{ t('channelMonitorV3.page.sortTtft') }}</option>
              <option value="status">{{ t('channelMonitorV3.page.sortStatus') }}</option>
            </select>

            <button
              type="button"
              class="inline-flex items-center gap-1.5 rounded-lg bg-gray-900 px-3 py-1.5 text-xs font-semibold text-white shadow-sm transition hover:bg-gray-700 disabled:opacity-60 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
              :disabled="loading"
              data-testid="monitor-v3-refresh"
              @click="emit('refresh')"
            >
              <Icon name="refresh" size="xs" :class="loading ? 'animate-spin' : ''" />
              {{ t('channelMonitorV3.page.refresh') }}
            </button>
          </div>
        </div>

        <!-- Row 2: Category & Platform pills + Window navigator + Legend -->
        <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t border-gray-100 pt-2.5 dark:border-dark-700/80">
          <!-- Category / Platform filter pills -->
          <div class="flex flex-wrap items-center gap-1.5" data-testid="monitor-v3-category-filters">
            <template v-if="categoryOptions.length > 1">
              <button
                type="button"
                class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
                :class="selectedCategoryId === null
                  ? 'bg-primary-500/12 text-primary-700 ring-1 ring-primary-500/30 dark:bg-primary-500/20 dark:text-primary-300'
                  : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
                data-testid="monitor-v3-category-filter-all"
                @click="selectedCategoryId = null"
              >
                {{ t('channelMonitorV3.filters.allCategories') }}
              </button>
              <button
                v-for="cat in categoryOptions"
                :key="cat.id"
                type="button"
                class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium transition"
                :class="selectedCategoryId === cat.id
                  ? 'bg-primary-500/12 text-primary-700 ring-1 ring-primary-500/30 dark:bg-primary-500/20 dark:text-primary-300'
                  : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
                :title="cat.description || cat.name"
                :data-testid="`monitor-v3-category-filter-${cat.id}`"
                @click="selectedCategoryId = selectedCategoryId === cat.id ? null : cat.id"
              >
                <span>{{ cat.name }}</span>
                <span class="tabular-nums text-[10px] opacity-65">{{ cat.count }}</span>
              </button>
            </template>

            <template v-if="platformOptions.length > 1">
              <span v-if="categoryOptions.length > 1" class="mx-0.5 h-3.5 w-px bg-gray-200 dark:bg-dark-600" aria-hidden="true" />
              <button
                v-for="plat in platformOptions"
                :key="plat.key"
                type="button"
                class="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium transition"
                :class="selectedPlatform === plat.key
                  ? `${platformBadgeClass(plat.key)} border`
                  : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
                :data-testid="`monitor-v3-platform-filter-${plat.key}`"
                @click="selectedPlatform = selectedPlatform === plat.key ? null : plat.key"
              >
                <PlatformIcon :platform="plat.key as GroupPlatform" size="xs" />
                <span>{{ platformLabel(plat.key) }}</span>
                <span class="tabular-nums text-[10px] opacity-65">{{ plat.count }}</span>
              </button>
            </template>
          </div>

          <!-- Window navigation + Legend -->
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-xs text-gray-500 dark:text-gray-400">
            <div class="flex items-center gap-0.5 text-gray-600 dark:text-gray-300">
              <button
                type="button"
                class="grid h-7 w-7 shrink-0 place-items-center rounded-md transition hover:bg-gray-100 disabled:cursor-not-allowed disabled:opacity-30 dark:hover:bg-dark-700"
                :disabled="loading || !status.window.has_older"
                :aria-label="t('channelMonitorV3.page.older')"
                data-testid="monitor-v3-older"
                @click="emit('navigate', olderEnd)"
              >
                <Icon name="chevronLeft" size="xs" />
              </button>
              <span class="whitespace-nowrap px-1 tabular-nums" data-testid="monitor-v3-window">{{ windowRange.from }} - {{ windowRange.to }}</span>
              <button
                type="button"
                class="grid h-7 w-7 shrink-0 place-items-center rounded-md transition hover:bg-gray-100 disabled:cursor-not-allowed disabled:opacity-30 dark:hover:bg-dark-700"
                :disabled="loading || status.window.latest"
                :aria-label="t('channelMonitorV3.page.newer')"
                data-testid="monitor-v3-newer"
                @click="emit('navigate', newerEnd)"
              >
                <Icon name="chevronRight" size="xs" />
              </button>
              <button
                v-if="!status.window.latest"
                type="button"
                class="ml-1 font-medium text-primary-600 hover:underline dark:text-primary-400"
                data-testid="monitor-v3-latest"
                @click="emit('navigate', null)"
              >
                {{ t('channelMonitorV3.page.backToLatest') }}
              </button>
            </div>

            <div class="hidden items-center gap-2.5 sm:flex">
              <span v-for="item in legend" :key="item" class="inline-flex items-center gap-1" aria-hidden="true">
                <i class="h-2.5 w-2.5 rounded-[2px]" :class="item === 'empty' ? MONITOR_V3_EMPTY_CELL : MONITOR_V3_COLORS[item]" />{{ t(`channelMonitorV3.legend.${item}`) }}
              </span>
              <span class="inline-flex cursor-help text-gray-400" :title="rules" tabindex="0" :aria-label="rules" data-testid="monitor-v3-rules">
                <Icon name="questionCircle" size="xs" />
              </span>
            </div>
          </div>
        </div>
      </section>

      <!-- Flat 4-column Channel Card Wall -->
      <section data-testid="monitor-v3-system">
        <div
          v-if="!allCards.length"
          class="rounded-2xl border border-gray-200/80 bg-white py-14 text-center text-sm text-gray-500 shadow-sm dark:border-dark-700 dark:bg-dark-800 dark:text-gray-400"
          data-testid="monitor-v3-empty"
        >
          {{ t('channelMonitorV3.page.empty') }}
        </div>
        <div
          v-else-if="!visibleCards.length"
          class="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-gray-200 bg-white py-12 text-center dark:border-dark-700 dark:bg-dark-800"
          data-testid="monitor-v3-filter-empty"
        >
          <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.filters.noMatches') }}</p>
          <button
            type="button"
            class="rounded-lg border border-gray-200 bg-gray-50 px-3 py-1.5 text-xs font-medium text-gray-700 transition hover:bg-gray-100 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-200"
            data-testid="monitor-v3-reset-filters"
            @click="resetFilters"
          >
            {{ t('channelMonitorV3.filters.reset') }}
          </button>
        </div>
        <div
          v-else
          class="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
          data-testid="monitor-v3-grid"
        >
          <ChannelStatusCard
            v-for="card in visibleCards"
            :key="card.component.id"
            :component="card.component"
            :category-name="card.categoryName"
            :availability-range="status.availability_range"
            :cache-window="cacheWindow"
            :interval-minutes="status.interval_minutes"
            :degraded-ttft-ms="status.degraded_ttft_ms"
            :active-index="activeIndex(card.component)"
            :live="status.window.latest"
            @inspect="(event, cell, index) => openDetail(event, card.component, cell, index)"
            @leave="scheduleClose"
            @open-report="openReport(card.component)"
            @cycle-cache-window="cycleCacheWindow"
          />
        </div>
      </section>

      <footer class="flex flex-col items-center gap-3 pb-2 pt-2 text-center">
        <div class="flex flex-wrap items-center justify-center gap-2">
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-gray-200 bg-white px-4 py-2 text-sm font-medium text-gray-700 shadow-sm transition hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200 dark:hover:bg-dark-700"
            data-testid="monitor-v3-incidents"
            @click="emit('open-incidents')"
          >
            <Icon name="document" size="xs" />
            {{ t('channelMonitorV3.page.incidents') }}
            <span v-if="status.open_incidents" class="rounded-full bg-[#f2715a] px-1.5 text-xs font-semibold leading-5 text-white">{{ status.open_incidents }}</span>
          </button>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">
          Powered by <strong class="font-semibold text-gray-700 dark:text-gray-200">{{ siteName }}</strong>
          <template v-if="!status.featured"> · <span data-testid="monitor-v3-data-through">{{ freshness }}</span></template>
        </p>
        <p class="max-w-3xl whitespace-pre-line text-xs leading-relaxed text-gray-500 dark:text-gray-400" data-testid="monitor-v3-footer-note">
          {{ footer }}
        </p>
      </footer>
    </template>

    <!-- Per-channel Report Dialog -->
    <ChannelReportDialog
      v-if="status"
      :show="Boolean(reportComponent)"
      :component="reportComponent"
      :admin="admin"
      :availability-range="status.availability_range"
      :cache-window="cacheWindow"
      :interval-minutes="status.interval_minutes"
      :degraded-ttft-ms="status.degraded_ttft_ms"
      :live="status.window.latest"
      @update:cache-window="setCacheWindow"
      @close="reportComponent = null"
    />

    <!-- Shared Slot Hover/Click Tooltip -->
    <Teleport to="body">
      <div
        v-if="detail && status"
        :id="tooltipId"
        ref="tooltipElement"
        role="tooltip"
        class="fixed z-[100] w-64 max-w-[calc(100vw-24px)] rounded-xl border border-gray-200 bg-white text-xs text-gray-800 shadow-xl dark:border-dark-600 dark:bg-dark-900 dark:text-gray-100"
        :style="{ left: placement.left + 'px', top: placement.top + 'px', visibility: placement.ready ? 'visible' : 'hidden' }"
        data-testid="monitor-v3-tooltip"
        @mouseenter="cancelClose"
        @mouseleave="scheduleClose"
      >
        <div class="px-3 pb-2 pt-2.5">
          <p class="text-[11px] text-gray-500 dark:text-gray-400">{{ formatMonitorV3Slot(detail.cell.start, status.interval_minutes) }}</p>
          <div class="mt-1.5 flex items-center justify-between gap-3">
            <span class="inline-flex items-center gap-1.5 font-medium">
              <StatusDot :status="detail.cell.status" />
              {{ t(`channelMonitorV3.status.${detail.cell.status}`) }}
            </span>
            <span v-if="detail.cell.probed" class="rounded bg-gray-100 px-1.5 py-px text-[10px] text-gray-600 dark:bg-dark-700 dark:text-gray-300" data-testid="monitor-v3-tooltip-probe">{{ t('channelMonitorV3.tooltip.probe') }}</span>
            <span v-else class="font-mono text-[11px] text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.tooltip.successRate', { value: formatMonitorV3Rate(detail.cell.success_rate) }) }}</span>
          </div>
          <p class="mt-1 flex items-center justify-between gap-3 text-[11px] text-gray-500 dark:text-gray-400">
            <span>{{ t(detail.cell.probed ? 'channelMonitorV3.tooltip.probeLatency' : 'channelMonitorV3.tooltip.ttft') }}</span>
            <span class="font-mono">{{ detail.cell.probed ? probeSeconds(detail.cell.probe_latency_ms) : formatMonitorV3Bucket(detail.cell.ttft_p50_ms) }}</span>
          </p>
        </div>
        <div v-if="note(detail)" class="border-t border-gray-100 px-3 py-2 dark:border-dark-700" data-testid="monitor-v3-tooltip-note">
          <p class="text-[11px] font-semibold" :class="detail.cell.status === 'down' ? 'text-[#e2553f]' : detail.cell.status === 'degraded' ? 'text-[#c88a00]' : 'text-gray-500 dark:text-gray-400'">
            {{ t(detail.cell.status === 'down' ? 'channelMonitorV3.tooltip.error' : 'channelMonitorV3.tooltip.note') }}
          </p>
          <p class="mt-0.5 text-gray-700 dark:text-gray-200">{{ note(detail) }}</p>
          <p v-if="detail.cell.probed && detail.cell.status !== 'operational'" class="mt-1 text-[11px] text-gray-500 dark:text-gray-400" data-testid="monitor-v3-tooltip-probe-note">
            {{ t('channelMonitorV3.tooltip.probeNote') }}
          </p>
        </div>
        <div class="flex items-center justify-between gap-2 border-t border-gray-100 px-3 py-1.5 text-[10px] text-gray-400 dark:border-dark-700 dark:text-gray-500">
          <span class="truncate">{{ detail.component.name }}<template v-if="componentModels(detail.component).length"> · {{ componentModels(detail.component).join(', ') }}</template></span>
          <span v-if="detail.cell.probed && detail.cell.probes" class="shrink-0" data-testid="monitor-v3-tooltip-volume">{{ t('channelMonitorV3.tooltip.probeVolume', { probes: detail.cell.probes, requests: detail.cell.requests || 0 }) }}</span>
          <span v-else-if="detail.cell.requests" class="shrink-0" data-testid="monitor-v3-tooltip-volume">{{ t('channelMonitorV3.tooltip.volume', { requests: detail.cell.requests, errors: detail.cell.errors || 0, ignored: detail.cell.ignored_errors || 0 }) }}</span>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type { GroupPlatform } from '@/types'
import { platformBadgeClass, platformLabel } from '@/utils/platformColors'
import { useAppStore } from '@/stores/app'
import {
  MONITOR_V3_CACHE_WINDOWS,
  type MonitorV3CacheWindowKey,
  type MonitorV3Cell,
  type MonitorV3ComponentStatus,
  type MonitorV3Status,
  type MonitorV3StatusPage,
} from '@/api/channelMonitorV3'
import ChannelReportDialog from './ChannelReportDialog.vue'
import ChannelStatusCard from './ChannelStatusCard.vue'
import StatusBar from './StatusBar.vue'
import StatusDot from './StatusDot.vue'
import {
  MONITOR_V3_COLORS,
  MONITOR_V3_EMPTY_CELL,
  componentModels,
  flattenMonitorV3Components,
  formatMonitorV3Availability,
  formatMonitorV3Bucket,
  formatMonitorV3Full,
  formatMonitorV3Multiplier,
  formatMonitorV3Offset,
  formatMonitorV3Rate,
  formatMonitorV3Seconds,
  formatMonitorV3Slot,
  monitorV3TimezoneOffsetHours,
  monitorV3WindowRange,
  sortMonitorV3Cards,
  type MonitorV3SortMode,
} from './monitorV3'

const props = withDefaults(defineProps<{
  status: MonitorV3StatusPage | null
  loading: boolean
  admin?: boolean
}>(), {
  admin: false,
})

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'navigate', end: number | null): void
  (e: 'open-incidents'): void
}>()

const { t, te } = useI18n()
const appStore = useAppStore()

const legend = ['operational', 'degraded', 'down', 'empty'] as const
const siteName = computed(() => appStore.siteName || 'Sub2API')

const CACHE_WINDOW_STORAGE_KEY = 'monitor_v3_cache_window'
function loadInitialCacheWindow(): MonitorV3CacheWindowKey {
  try {
    const saved = window.localStorage.getItem(CACHE_WINDOW_STORAGE_KEY)
    if (saved && (MONITOR_V3_CACHE_WINDOWS as readonly string[]).includes(saved)) {
      return saved as MonitorV3CacheWindowKey
    }
  } catch {
    // Ignore storage access failures in restricted environments.
  }
  return '1h'
}

// Quick filter & sort state
const sortMode = ref<MonitorV3SortMode>('default')
const cacheWindow = ref<MonitorV3CacheWindowKey>(loadInitialCacheWindow())
const statusFilter = ref<'all' | MonitorV3Status>('all')
const selectedCategoryId = ref<number | null>(null)
const selectedPlatform = ref<string | null>(null)
const searchQuery = ref('')
const reportComponent = shallowRef<MonitorV3ComponentStatus | null>(null)

function setCacheWindow(next: MonitorV3CacheWindowKey) {
  cacheWindow.value = next
  try {
    window.localStorage.setItem(CACHE_WINDOW_STORAGE_KEY, next)
  } catch {
    // Ignore storage access failures.
  }
}

function cycleCacheWindow() {
  const idx = MONITOR_V3_CACHE_WINDOWS.indexOf(cacheWindow.value)
  const next = MONITOR_V3_CACHE_WINDOWS[(idx + 1) % MONITOR_V3_CACHE_WINDOWS.length]
  setCacheWindow(next)
}

const allCards = computed(() => flattenMonitorV3Components(props.status?.categories || []))

const statusCounts = computed(() => {
  const counts = { all: allCards.value.length, operational: 0, degraded: 0, down: 0, unknown: 0 }
  for (const card of allCards.value) {
    counts[card.component.status] = (counts[card.component.status] || 0) + 1
  }
  return counts
})

const statusFilterOptions = computed(() => {
  const options: Array<{ key: MonitorV3Status; count: number; activeClass: string }> = [
    { key: 'operational', count: statusCounts.value.operational, activeClass: 'bg-emerald-500/15 text-emerald-700 ring-1 ring-emerald-500/35 dark:bg-emerald-500/20 dark:text-emerald-300' },
    { key: 'degraded', count: statusCounts.value.degraded, activeClass: 'bg-amber-500/15 text-amber-700 ring-1 ring-amber-500/35 dark:bg-amber-500/20 dark:text-amber-300' },
    { key: 'down', count: statusCounts.value.down, activeClass: 'bg-red-500/15 text-red-700 ring-1 ring-red-500/35 dark:bg-red-500/20 dark:text-red-300' },
  ]
  if (statusCounts.value.unknown > 0) {
    options.push({
      key: 'unknown',
      count: statusCounts.value.unknown,
      activeClass: 'bg-gray-200 text-gray-800 ring-1 ring-gray-400/40 dark:bg-dark-600 dark:text-gray-100',
    })
  }
  return options
})

const categoryOptions = computed(() =>
  (props.status?.categories || []).map((cat) => ({
    id: cat.id,
    name: cat.name,
    description: cat.description,
    count: cat.components.length,
  })),
)

const platformOptions = computed(() => {
  const counts = new Map<string, number>()
  for (const card of allCards.value) {
    const plat = card.component.platform?.trim()
    if (!plat) continue
    counts.set(plat, (counts.get(plat) || 0) + 1)
  }
  return Array.from(counts.entries()).map(([key, count]) => ({ key, count }))
})

const visibleCards = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  const filtered = allCards.value.filter((card) => {
    const c = card.component
    if (statusFilter.value !== 'all' && c.status !== statusFilter.value) return false
    if (selectedCategoryId.value !== null && card.categoryId !== selectedCategoryId.value) return false
    if (selectedPlatform.value !== null && c.platform !== selectedPlatform.value) return false
    if (q) {
      const hay = [
        c.name,
        c.description || '',
        c.group_name || '',
        c.platform || '',
        c.platform ? platformLabel(c.platform) : '',
        card.categoryName,
        ...componentModels(c),
      ]
        .join(' ')
        .toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })
  return sortMonitorV3Cards(filtered, sortMode.value)
})

function resetFilters() {
  statusFilter.value = 'all'
  selectedCategoryId.value = null
  selectedPlatform.value = null
  searchQuery.value = ''
}

function openReport(component: MonitorV3ComponentStatus) {
  closeDetail()
  reportComponent.value = component
}

const windowRange = computed(() => (props.status
  ? monitorV3WindowRange(props.status.window.start, props.status.window.end, props.status.generated_at)
  : { from: '—', to: '—' }))
const timezoneLabel = computed(() => {
  const hours = monitorV3TimezoneOffsetHours()
  return hours === 8 ? t('channelMonitorV3.page.beijingTime') : formatMonitorV3Offset(hours)
})
const freshness = computed(() => (props.status?.data_through
  ? t('channelMonitorV3.page.dataThrough', { time: formatMonitorV3Full(props.status.data_through) })
  : t('channelMonitorV3.page.noData')))
const rules = computed(() => {
  if (!props.status) return ''
  const text = t('channelMonitorV3.page.rules', {
    down: formatMonitorV3Rate(props.status.down_error_rate),
    degraded: formatMonitorV3Rate(props.status.degraded_error_rate),
    ttft: props.status.degraded_ttft_ms / 1000,
    min: props.status.min_requests,
  })
  return props.status.idle_probe ? `${text}${t('channelMonitorV3.page.probeRules')}` : text
})
/** An admin's own footer is shown as written; the default one mentions idle probes when they fill slots. */
const footer = computed(() => {
  if (!props.status) return ''
  if (props.status.footer_note) return props.status.footer_note
  const text = t('channelMonitorV3.page.defaultFooter')
  return props.status.idle_probe ? `${text}${t('channelMonitorV3.page.probeFooter')}` : text
})

const intervalSeconds = computed(() => (props.status?.interval_minutes || 1) * 60)
/** The older window ends one slot before the current one starts. */
const olderEnd = computed(() => (props.status ? Math.floor(new Date(props.status.window.start).getTime() / 1000) - intervalSeconds.value : null))
const newerEnd = computed(() => {
  if (!props.status) return null
  const end = Math.floor(new Date(props.status.window.end).getTime() / 1000)
  return end + (props.status.cells - 1) * intervalSeconds.value
})

function multiplier(component: MonitorV3ComponentStatus) {
  return formatMonitorV3Multiplier(component.multiplier)
}

function probeSeconds(ms: number | null | undefined) {
  return ms == null ? '—' : t('channelMonitorV3.tooltip.seconds', { value: formatMonitorV3Seconds(ms) })
}

function errorText(category: string | undefined) {
  const key = `channelMonitorV3.errors.${category}`
  return category && te(key) ? t(key) : t('channelMonitorV3.errors.other')
}

/** What the tooltip explains below the numbers, if anything. */
function note({ component, cell, index }: Detail) {
  if (cell.probed) {
    if (cell.status === 'down') return errorText(cell.top_error)
    return t(cell.status === 'degraded' ? 'channelMonitorV3.tooltip.probeSlow' : 'channelMonitorV3.tooltip.probeNote')
  }
  if (cell.status === 'insufficient') {
    const live = component === props.status?.featured || props.status?.window.latest
    if (live && index === component.cells.length - 1) return t('channelMonitorV3.page.collecting')
    return t('channelMonitorV3.tooltip.insufficient', { min: props.status?.min_requests ?? 1 })
  }
  if (cell.status === 'operational') return ''
  if (cell.top_error) return errorText(cell.top_error)
  return cell.status === 'degraded' ? t('channelMonitorV3.tooltip.slow') : ''
}

type Detail = { component: MonitorV3ComponentStatus; cell: MonitorV3Cell; index: number }
const tooltipId = useId()
const detail = shallowRef<Detail | null>(null)
const anchor = shallowRef<HTMLElement | null>(null)
const tooltipElement = ref<HTMLElement | null>(null)
const placement = ref({ left: 0, top: 0, ready: false })
let closeTimer: ReturnType<typeof setTimeout> | undefined

function activeIndex(component: MonitorV3ComponentStatus) {
  return detail.value?.component === component ? detail.value.index : null
}
function cancelClose() {
  if (closeTimer) clearTimeout(closeTimer)
  closeTimer = undefined
}
function closeDetail() {
  cancelClose()
  detail.value = null
  anchor.value = null
}
function scheduleClose() {
  cancelClose()
  // Leave time to move onto the tooltip (which cancels this) to read it.
  closeTimer = setTimeout(closeDetail, 120)
}
function openDetail(event: Event, component: MonitorV3ComponentStatus, cell: MonitorV3Cell, index: number) {
  cancelClose()
  anchor.value = event.currentTarget as HTMLElement
  detail.value = { component, cell, index }
  placement.value = { ...placement.value, ready: false }
  void nextTick(position)
}
function position() {
  if (!anchor.value || !tooltipElement.value) return
  const rect = anchor.value.getBoundingClientRect()
  const box = tooltipElement.value.getBoundingClientRect()
  const left = Math.max(12, Math.min(window.innerWidth - box.width - 12, rect.left + rect.width / 2 - box.width / 2))
  const above = rect.top - box.height - 8
  const top = above >= 12 ? above : Math.min(window.innerHeight - box.height - 12, rect.bottom + 8)
  placement.value = { left, top, ready: true }
}
function onOutsidePointer(event: Event) {
  if (!(event.target instanceof Node)) return
  if (!anchor.value?.contains(event.target) && !tooltipElement.value?.contains(event.target)) closeDetail()
}
function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') closeDetail()
}
function onViewportChange(event: Event) {
  if (event.target instanceof Node && tooltipElement.value?.contains(event.target)) return
  closeDetail()
}

// Keep report dialog synced with refreshed status data if it is currently open.
watch(() => props.status, (next) => {
  closeDetail()
  if (reportComponent.value && next) {
    const refreshed = flattenMonitorV3Components(next.categories).find((c) => c.component.id === reportComponent.value?.id)
    if (refreshed) reportComponent.value = refreshed.component
  }
  if (selectedCategoryId.value !== null && next && !next.categories.some((c) => c.id === selectedCategoryId.value)) {
    selectedCategoryId.value = null
  }
})

onMounted(() => {
  document.addEventListener('pointerdown', onOutsidePointer, true)
  document.addEventListener('keydown', onKeydown)
  window.addEventListener('resize', onViewportChange)
  window.addEventListener('scroll', onViewportChange, true)
})
onBeforeUnmount(() => {
  cancelClose()
  document.removeEventListener('pointerdown', onOutsidePointer, true)
  document.removeEventListener('keydown', onKeydown)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
})
</script>
