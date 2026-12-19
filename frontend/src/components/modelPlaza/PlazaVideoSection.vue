<template>
  <section class="v6-video-section space-y-3" data-testid="plaza-video-section">
    <!-- Compact Header + View Segmented Track -->
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <h2 class="text-base font-bold tracking-[-0.02em] text-[color:var(--v6-ink,#0F172A)] dark:text-white">
          {{ t('modelPlaza.video.sectionTitle') }}
        </h2>
        <span
          class="inline-flex items-center rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 text-[11px] font-medium text-[color:var(--v6-ink-2,#334155)] ring-1 ring-inset ring-[rgba(15,23,42,0.075)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15"
        >
          {{ catalog.group_name }}
        </span>
        <span
          v-if="catalog.is_exclusive"
          class="inline-flex items-center gap-1 rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 text-[11px] font-medium text-[color:var(--v6-ink-2,#334155)] ring-1 ring-inset ring-[rgba(15,23,42,0.075)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15"
        >
          <Icon name="shield" size="xs" class="h-3 w-3 opacity-75" />
          {{ t('modelPlaza.badges.exclusive') }}
        </span>
        <span class="text-xs font-medium tabular-nums text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
          {{ t('modelPlaza.video.modelCount', { count: filteredModels.length }) }}
        </span>
      </div>

      <!-- Segmented View Switcher: Cards | Table -->
      <div class="v6-seg-track" role="group">
        <button
          type="button"
          data-testid="video-view-cards"
          :aria-pressed="viewMode === 'cards'"
          class="v6-seg-btn"
          :class="{ 'is-active': viewMode === 'cards' }"
          @click="viewMode = 'cards'"
        >
          {{ t('modelPlaza.controls.viewCards') }}
        </button>
        <button
          type="button"
          data-testid="video-view-table"
          :aria-pressed="viewMode === 'table'"
          class="v6-seg-btn"
          :class="{ 'is-active': viewMode === 'table' }"
          @click="viewMode = 'table'"
        >
          {{ t('modelPlaza.controls.viewTable') }}
        </button>
      </div>
    </div>

    <!-- Clean 2-Row Frosted Glass Filter Dock -->
    <div class="v6-pearl-panel space-y-2.5 rounded-[20px] p-3">
      <!-- Row 1: Family pills + Dynamic actual-duration pills -->
      <div v-if="families.length > 1 || durationFilterOptions.length > 0" class="flex flex-wrap items-center justify-between gap-2">
        <div v-if="families.length > 1" class="scrollbar-hide flex min-w-0 items-center gap-1 overflow-x-auto">
          <button
            type="button"
            class="v6-pill"
            :class="{ 'is-active': selectedFamily === '' }"
            @click="selectedFamily = ''"
          >
            {{ t('modelPlaza.video.all') }}
            <span class="tabular-nums opacity-75">{{ catalog.models.length }}</span>
          </button>
          <button
            v-for="fam in families"
            :key="fam.name"
            type="button"
            class="v6-pill"
            :class="{ 'is-active': selectedFamily === fam.name }"
            @click="selectedFamily = fam.name"
          >
            {{ fam.name }}
            <span class="tabular-nums opacity-75">{{ fam.count }}</span>
          </button>
        </div>

        <div
          v-if="durationFilterOptions.length > 0"
          class="scrollbar-hide flex items-center gap-1 overflow-x-auto"
          role="group"
          :aria-label="t('modelPlaza.videoModal.duration')"
          data-testid="video-duration-filters"
        >
          <span class="mr-0.5 shrink-0 text-xs font-semibold text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
            {{ t('modelPlaza.videoModal.duration') }}
          </span>
          <button
            type="button"
            data-testid="video-duration-all"
            class="v6-pill"
            :class="{ 'is-active': selectedDuration === null }"
            @click="selectedDuration = null"
          >
            {{ t('modelPlaza.video.all') }}
          </button>
          <button
            v-for="opt in durationFilterOptions"
            :key="opt.seconds"
            type="button"
            :data-testid="`video-duration-${opt.seconds}`"
            class="v6-pill tabular-nums"
            :class="{ 'is-active': selectedDuration === opt.seconds }"
            @click="selectedDuration = opt.seconds"
          >
            {{ opt.seconds }}{{ t('modelPlaza.video.unitSuffixSecond') }}
            <span class="opacity-75">{{ opt.count }}</span>
          </button>
        </div>
      </div>

      <!-- Row 2: Search (when standalone) + Mode + Billing track + Reset -->
      <div
        class="flex flex-wrap items-center gap-2"
        :class="{ 'border-t border-[rgba(15,23,42,0.06)] pt-2.5 dark:border-white/[0.08]': families.length > 1 || durationFilterOptions.length > 0 }"
      >
        <div v-if="!hasExternalSearch" class="relative min-w-[12rem] flex-1">
          <Icon
            name="search"
            size="sm"
            class="pointer-events-none absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
          />
          <input
            v-model="localSearchQuery"
            type="text"
            data-testid="video-search-input"
            :placeholder="t('modelPlaza.video.searchPlaceholder')"
            class="v6-ctrl h-9 w-full pl-8 pr-8"
          />
          <button
            v-if="localSearchQuery"
            type="button"
            class="absolute right-2 top-1/2 -translate-y-1/2 text-[color:var(--v6-ink-3,#5B687E)] hover:text-[color:var(--v6-ink,#0F172A)] dark:hover:text-white"
            @click="localSearchQuery = ''"
          >
            <Icon name="x" size="xs" class="h-3.5 w-3.5" />
          </button>
        </div>

        <select
          v-model="selectedMode"
          :aria-label="t('modelPlaza.video.capabilityLabel')"
          class="v6-select h-9 w-auto min-w-[7.5rem]"
        >
          <option value="">{{ t('modelPlaza.controls.allCapabilities') }}</option>
          <option v-for="cap in availableCapabilities" :key="cap" :value="cap">
            {{ capabilityShortLabel(cap) }}
          </option>
        </select>

        <div
          class="v6-seg-track"
          role="group"
          :aria-label="t('modelPlaza.video.billingLabel')"
        >
          <button
            v-for="opt in billingOptions"
            :key="opt.value || 'all'"
            type="button"
            :data-testid="`video-billing-${opt.value || 'all'}`"
            class="v6-seg-btn"
            :class="{ 'is-active': selectedBilling === opt.value }"
            @click="selectedBilling = opt.value"
          >
            {{ opt.label }}
          </button>
        </div>

        <button
          v-if="hasActiveVideoFilter"
          type="button"
          data-testid="video-filter-reset"
          class="ml-auto inline-flex h-8 items-center gap-1 rounded-xl px-2.5 text-xs font-medium text-[color:var(--v6-ink-3,#5B687E)] transition hover:bg-black/[0.05] hover:text-[color:var(--v6-ink,#0F172A)] dark:text-[color:var(--v6-ink-3,#A8B6CC)] dark:hover:bg-white/[0.09] dark:hover:text-white"
          @click="resetVideoFilters"
        >
          <Icon name="x" size="xs" />
          {{ t('modelPlaza.controls.resetFilters') }}
        </button>
      </div>
    </div>

    <!-- Compact Table View -->
    <div
      v-if="filteredModels.length > 0 && viewMode === 'table'"
      class="v6-pearl-panel max-h-[70vh] overflow-auto rounded-[20px]"
      data-testid="plaza-video-table"
    >
      <table class="w-full min-w-[780px] table-auto border-collapse text-xs">
        <thead class="sticky top-0 z-10 border-b border-[rgba(15,23,42,0.08)] bg-[rgba(247,248,252,0.92)] text-[11px] font-semibold text-[color:var(--v6-ink-2,#334155)] backdrop-blur-md dark:border-white/10 dark:bg-[rgba(22,24,36,0.92)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
          <tr>
            <th class="whitespace-nowrap py-2.5 pl-4 pr-3 text-left">{{ t('modelPlaza.video.table.model') }}</th>
            <th class="whitespace-nowrap px-3 py-2.5 text-left">{{ t('modelPlaza.video.table.family') }}</th>
            <th class="whitespace-nowrap px-3 py-2.5 text-left">{{ t('modelPlaza.video.table.modes') }}</th>
            <th class="whitespace-nowrap px-3 py-2.5 text-left">{{ t('modelPlaza.videoModal.duration') }}</th>
            <th class="whitespace-nowrap px-3 py-2.5 text-left">{{ t('modelPlaza.video.table.resolutions') }}</th>
            <th class="whitespace-nowrap px-3 py-2.5 text-right">{{ t('modelPlaza.video.table.starting') }}</th>
            <th class="whitespace-nowrap py-2.5 pl-3 pr-4 text-right">{{ t('modelPlaza.video.table.action') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[rgba(15,23,42,0.055)] dark:divide-white/[0.065]">
          <tr
            v-for="model in filteredModels"
            :key="model.id"
            :data-testid="`video-model-row-${model.id}`"
            class="cursor-pointer transition-colors hover:bg-white/55 dark:hover:bg-white/[0.055]"
            @click="emit('select', model)"
          >
            <td class="py-2.5 pl-4 pr-3">
              <div class="font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">{{ displayTitle(model) }}</div>
              <div class="mt-0.5 flex items-center gap-1">
                <code class="font-mono text-[11px] text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">{{ model.id }}</code>
                <button
                  type="button"
                  class="inline-flex h-5 w-5 items-center justify-center rounded transition hover:bg-black/[0.06] dark:hover:bg-white/10"
                  :class="copiedId === model.id ? 'text-[#047857] dark:text-[#4ADE80]' : 'text-[color:var(--v6-ink-3,#5B687E)] hover:text-[color:var(--v6-ink,#0F172A)] dark:hover:text-white'"
                  :title="t('modelPlaza.video.copyId')"
                  :aria-label="t('modelPlaza.video.copyId')"
                  @click.stop="copyModelId(model.id)"
                >
                  <Icon :name="copiedId === model.id ? 'check' : 'copy'" size="xs" />
                </button>
              </div>
            </td>
            <td class="whitespace-nowrap px-3 py-2.5 text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
              {{ model.family }}
            </td>
            <td class="px-3 py-2.5 text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
              {{ model.capabilities.map(capabilityShortLabel).join(' · ') }}
            </td>
            <td class="whitespace-nowrap px-3 py-2.5">
              <span
                v-if="durationMetaFor(model)"
                class="v6-dur-badge tabular-nums"
                :title="durationMetaFor(model)!.title"
              >
                <svg class="shrink-0" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                  <circle cx="12" cy="12" r="9" />
                  <path d="M12 7v5l3 2" />
                </svg>
                <span>{{ durationMetaFor(model)!.label }}</span>
              </span>
              <span v-else class="text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">—</span>
            </td>
            <td class="px-3 py-2.5 text-[11px] font-medium tabular-nums text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
              {{ model.resolutions.join(' · ') }}
            </td>
            <td class="whitespace-nowrap px-3 py-2.5 text-right tabular-nums">
              <template v-if="startingFor(model)">
                <strong class="text-[14px] font-bold text-[color:var(--v6-price-col,#312E81)] dark:text-[color:var(--v6-price-col,#C7D2FE)]">
                  {{ formatVideoAmount(startingFor(model)!.amount, priceDisplay) }}
                </strong>
                <span class="ml-0.5 text-[11px] text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                  /{{ unitSuffix(startingFor(model)!.unit) }}
                </span>
              </template>
              <span v-else class="font-medium text-[#B45309] dark:text-[#FCD34D]">{{ t('modelPlaza.video.liveQuote') }}</span>
            </td>
            <td class="whitespace-nowrap py-2.5 pl-3 pr-4 text-right">
              <button
                type="button"
                class="v6-btn-soft !px-2.5 !py-1 !text-xs"
                @click.stop="emit('select', model)"
              >
                {{ t('modelPlaza.video.estimateAndUse') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- v6 Pearl Liquid Glass 2-Col Video Cards with 146px Translucent Quartz Right Rail -->
    <div
      v-else-if="filteredModels.length > 0"
      class="v6-video-grid"
      data-testid="plaza-video-grid"
    >
      <article
        v-for="model in filteredModels"
        :key="model.id"
        :data-testid="`video-model-card-${model.id}`"
        class="v6-vcard group cursor-pointer"
        @click="emit('select', model)"
      >
        <!-- Left: Pure Milky Frosted Pearl Body -->
        <div class="relative z-10 flex min-w-0 flex-col justify-between gap-2.5 p-4">
          <div class="flex items-start justify-between gap-2">
            <div class="flex min-w-0 items-start gap-2.5">
              <div
                class="v6-medallion"
                :class="`tone-${medallionKind(model.family)}`"
                aria-hidden="true"
              >
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" v-html="medallionSvg(model.family)" />
              </div>
              <div class="min-w-0">
                <h3 class="break-words text-[14px] font-semibold leading-snug text-[color:var(--v6-ink,#0F172A)] [text-wrap:pretty] dark:text-white">
                  {{ displayTitle(model) }}
                </h3>
                <p class="mt-0.5 truncate text-xs text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                  {{ model.family }}
                </p>
              </div>
            </div>

            <span class="mt-0.5 inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap text-xs font-medium text-[#047857] dark:text-[#4ADE80]">
              <span class="h-[7px] w-[7px] rounded-full bg-[#047857] dark:bg-[#4ADE80]" aria-hidden="true"></span>
              {{ model.billing_unit === 'second' ? t('modelPlaza.video.unitSecond') : t('modelPlaza.video.unitGeneration') }}
            </span>
          </div>

          <!-- Minimal neutral resolution chip -->
          <div v-if="model.resolutions.length > 0" class="flex flex-wrap items-center gap-1.5 text-xs">
            <span
              v-for="res in model.resolutions"
              :key="res"
              class="rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 text-[11px] font-medium uppercase tabular-nums text-[color:var(--v6-ink-2,#334155)] ring-1 ring-inset ring-[rgba(15,23,42,0.075)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15"
            >
              {{ res }}
            </span>
          </div>

          <!-- Copyable Exact Model ID -->
          <button
            type="button"
            class="inline-flex w-fit max-w-full items-center gap-1.5 truncate rounded-lg bg-[rgba(15,23,42,0.048)] px-2.5 py-1 font-mono text-[11px] text-[color:var(--v6-ink-2,#334155)] transition hover:bg-[rgba(15,23,42,0.085)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:hover:bg-white/[0.14]"
            :title="t('modelPlaza.video.copyId')"
            :aria-label="t('modelPlaza.video.copyId')"
            @click.stop="copyModelId(model.id)"
          >
            <span class="truncate">{{ model.id }}</span>
            <Icon
              :name="copiedId === model.id ? 'check' : 'copy'"
              size="xs"
              class="shrink-0"
              :class="copiedId === model.id ? 'text-[#047857] dark:text-[#4ADE80]' : 'opacity-70'"
            />
          </button>

          <!-- Quiet Bottom Metadata Line -->
          <div class="flex items-center justify-between gap-2 border-t border-[rgba(15,23,42,0.055)] pt-2 text-xs text-[color:var(--v6-ink-2,#334155)] dark:border-white/[0.065] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
            <span class="truncate">{{ model.capabilities.map(capabilityShortLabel).join(' · ') }}</span>
            <span v-if="model.description" class="hidden shrink-0 text-[11px] opacity-80 sm:inline" :title="model.description">
              {{ catalog.group_name }}
            </span>
          </div>
        </div>

        <!-- Right: 146px Translucent Quartz Price & Duration Rail -->
        <div class="v6-vrail">
          <div class="min-w-0 sm:w-full">
            <div class="mb-1 text-[11px] font-medium text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ t('modelPlaza.video.startingFrom') }}
            </div>
            <div class="flex items-baseline gap-0.5 whitespace-nowrap leading-none tabular-nums sm:justify-end">
              <template v-if="startingFor(model)">
                <span class="text-[20px] font-bold tracking-tight text-[color:var(--v6-price-col,#312E81)] dark:text-[color:var(--v6-price-col,#C7D2FE)]">
                  {{ formatVideoAmount(startingFor(model)!.amount, priceDisplay) }}
                </span>
                <span class="ml-0.5 text-[11px] font-medium text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                  /{{ unitSuffix(startingFor(model)!.unit) }}
                </span>
              </template>
              <span v-else class="text-sm font-semibold text-[#B45309] dark:text-[#FCD34D]">
                {{ t('modelPlaza.video.liveQuote') }}
              </span>
            </div>
          </div>

          <div class="my-2 hidden h-px w-full bg-[rgba(15,23,42,0.08)] sm:block dark:bg-white/10"></div>

          <div class="flex min-w-0 flex-wrap items-center justify-end gap-2 sm:w-full sm:flex-col sm:items-end">
            <div v-if="durationMetaFor(model)" class="max-w-full text-right">
              <span class="v6-dur-badge tabular-nums" :title="durationMetaFor(model)!.title">
                <svg class="shrink-0" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                  <circle cx="12" cy="12" r="9" />
                  <path d="M12 7v5l3 2" />
                </svg>
                <span>{{ durationMetaFor(model)!.label }}</span>
              </span>
            </div>
            <button
              type="button"
              class="v6-btn-soft whitespace-nowrap !px-3 !py-1 !text-xs font-semibold"
              @click.stop="emit('select', model)"
            >
              {{ t('modelPlaza.video.estimateAndUse') }} →
            </button>
          </div>
        </div>
      </article>
    </div>

    <div
      v-else
      class="v6-pearl-panel rounded-[20px] border border-dashed border-[rgba(15,23,42,0.14)] px-5 py-10 text-center text-sm text-[color:var(--v6-ink-3,#5B687E)] dark:border-white/15 dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
    >
      {{ catalog.models.length > 0 ? t('modelPlaza.video.noMatch') : t('modelPlaza.video.empty') }}
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type {
  VideoPlazaBillingUnit,
  VideoPlazaCapability,
  VideoPlazaCatalog,
  VideoPlazaConstraintRule,
  VideoPlazaModel
} from '@/api/modelPlaza'
import type { PlazaPriceDisplay } from '@/utils/plazaCurrency'
import {
  VIDEO_CAPABILITIES,
  VIDEO_CAPABILITY_KEYS,
  buildVideoDisplayTitleMap,
  formatVideoAmount,
  getVideoStartingPrice,
  matchesVideoFilter,
  stripVideoTitleHash
} from '@/utils/videoImport'

interface DurationMeta {
  label: string
  title: string
  discrete: number[]
  ranges: Array<[number, number]>
}

const props = defineProps<{
  catalog: VideoPlazaCatalog
  priceDisplay?: PlazaPriceDisplay
  externalSearch?: string
}>()

const emit = defineEmits<{
  select: [model: VideoPlazaModel]
}>()

const { t } = useI18n()

const hasExternalSearch = computed(() => props.externalSearch !== undefined)
const localSearchQuery = ref('')
const effectiveSearch = computed(() => (hasExternalSearch.value ? props.externalSearch! : localSearchQuery.value))

const viewMode = ref<'cards' | 'table'>('cards')
const selectedFamily = ref('')
const selectedMode = ref('')
const selectedBilling = ref('')
const selectedDuration = ref<number | null>(null)
const copiedId = ref('')
let copyTimer: ReturnType<typeof setTimeout> | undefined

const billingOptions = computed(() => [
  { value: '', label: t('modelPlaza.video.all') },
  { value: 'second', label: t('modelPlaza.video.unitSecond') },
  { value: 'generation', label: t('modelPlaza.video.unitGeneration') }
])

const families = computed(() => {
  const counts = new Map<string, number>()
  for (const m of props.catalog.models) {
    const key = m.family || 'Other'
    counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  return [...counts.entries()]
    .map(([name, count]) => ({ name, count }))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
})

function isContiguous(nums: number[]): boolean {
  if (nums.length < 2) return false
  for (let i = 1; i < nums.length; i++) {
    if (nums[i] !== nums[i - 1] + 1) return false
  }
  return true
}

function mergeRanges(ranges: Array<[number, number]>): Array<[number, number]> {
  if (ranges.length === 0) return []
  const sorted = [...ranges].sort((a, b) => a[0] - b[0] || a[1] - b[1])
  const merged: Array<[number, number]> = [[sorted[0][0], sorted[0][1]]]
  for (let i = 1; i < sorted.length; i++) {
    const last = merged[merged.length - 1]
    if (sorted[i][0] <= last[1]) {
      if (sorted[i][1] > last[1]) last[1] = sorted[i][1]
    } else {
      merged.push([sorted[i][0], sorted[i][1]])
    }
  }
  return merged
}

function formatDiscreteLabel(vals: number[], secUnit: string): string {
  if (vals.length === 1) return `${vals[0]} ${secUnit}`
  if (isContiguous(vals) && vals.length >= 4) return `${vals[0]}–${vals[vals.length - 1]} ${secUnit}`
  if (vals.length <= 4) return `${vals.join('·')} ${secUnit}`
  return `${vals[0]}·${vals[1]}…${vals[vals.length - 1]} ${secUnit}`
}

function formatRangeSegment([lo, hi]: [number, number]): string {
  return lo === hi ? `${lo}` : `${lo}–${hi}`
}

function collectRuleDurations(rule: VideoPlazaConstraintRule | undefined, discrete: Set<number>, ranges: Array<[number, number]>) {
  if (!rule) return
  let hasDiscrete = false
  if (Array.isArray(rule.supportedDurationSeconds)) {
    for (const sec of rule.supportedDurationSeconds) {
      if (typeof sec === 'number' && Number.isFinite(sec) && sec > 0) {
        discrete.add(sec)
        hasDiscrete = true
      }
    }
  }
  if (!hasDiscrete) {
    const lo = rule.minimumDurationSeconds
    const hi = rule.maximumDurationSeconds
    if (
      typeof lo === 'number' &&
      typeof hi === 'number' &&
      Number.isFinite(lo) &&
      Number.isFinite(hi) &&
      lo > 0 &&
      hi >= lo
    ) {
      ranges.push([lo, hi])
    }
  }
  if (rule.byResolution) {
    for (const sub of Object.values(rule.byResolution)) {
      collectRuleDurations(sub, discrete, ranges)
    }
  }
}

const durationMetaMap = computed(() => {
  const map = new Map<string, DurationMeta>()
  const secUnit = t('modelPlaza.video.unitSuffixSecond')
  for (const model of props.catalog.models) {
    if (!model.constraints) continue
    const discreteSet = new Set<number>()
    const rawRanges: Array<[number, number]> = []
    for (const rule of Object.values(model.constraints)) {
      collectRuleDurations(rule, discreteSet, rawRanges)
    }
    const discrete = [...discreteSet].sort((a, b) => a - b)
    const ranges = mergeRanges(rawRanges)
    if (discrete.length === 0 && ranges.length === 0) continue

    if (ranges.length === 0) {
      const title = `${discrete.join('·')} ${secUnit}`
      const label = formatDiscreteLabel(discrete, secUnit)
      map.set(model.id, { label, title, discrete, ranges })
    } else if (discrete.length === 0) {
      const parts = ranges.map(formatRangeSegment)
      const title = `${parts.join(' · ')} ${secUnit}`
      const overallMin = ranges[0][0]
      const overallMax = ranges[ranges.length - 1][1]
      const label = ranges.length <= 2 ? title : `${overallMin}…${overallMax} ${secUnit}`
      map.set(model.id, { label, title, discrete, ranges })
    } else {
      const extraDiscrete = discrete.filter((sec) => !ranges.some(([lo, hi]) => sec >= lo && sec <= hi))
      if (extraDiscrete.length === 0) {
        const parts = ranges.map(formatRangeSegment)
        const title = `${parts.join(' · ')} ${secUnit}`
        const overallMin = ranges[0][0]
        const overallMax = ranges[ranges.length - 1][1]
        const label = ranges.length <= 2 ? title : `${overallMin}…${overallMax} ${secUnit}`
        map.set(model.id, { label, title, discrete, ranges })
      } else {
        const segments: Array<{ start: number; text: string }> = [
          ...ranges.map((r) => ({ start: r[0], text: formatRangeSegment(r) })),
          ...extraDiscrete.map((s) => ({ start: s, text: `${s}` }))
        ].sort((a, b) => a.start - b.start)
        const title = `${segments.map((s) => s.text).join(' · ')} ${secUnit}`
        const overallMin = Math.min(ranges[0][0], extraDiscrete[0])
        const overallMax = Math.max(ranges[ranges.length - 1][1], extraDiscrete[extraDiscrete.length - 1])
        const label = segments.length <= 2 ? title : `${overallMin}…${overallMax} ${secUnit}`
        map.set(model.id, { label, title, discrete, ranges })
      }
    }
  }
  return map
})

function durationMetaFor(model: VideoPlazaModel): DurationMeta | undefined {
  return durationMetaMap.value.get(model.id)
}

function modelSupportsDuration(model: VideoPlazaModel, target: number): boolean {
  const meta = durationMetaMap.value.get(model.id)
  if (!meta) return false
  return meta.discrete.includes(target) || meta.ranges.some(([lo, hi]) => target >= lo && target <= hi)
}

const FILM_DURATION_ANCHORS = [4, 5, 6, 8, 10, 12, 15, 20, 30, 45, 60]
const CORE_DURATION_ANCHORS = [5, 10, 15, 30, 45, 60]

const durationFilterOptions = computed(() => {
  if (durationMetaMap.value.size === 0) return []
  const candidates = new Set<number>()
  for (const meta of durationMetaMap.value.values()) {
    for (const sec of meta.discrete) candidates.add(sec)
    for (const [lo, hi] of meta.ranges) {
      for (const cp of CORE_DURATION_ANCHORS) {
        if (cp >= lo && cp <= hi) candidates.add(cp)
      }
    }
  }
  const counts = new Map<number, number>()
  for (const sec of candidates) {
    const count = props.catalog.models.filter((m) => modelSupportsDuration(m, sec)).length
    if (count > 0 || sec === selectedDuration.value) {
      counts.set(sec, count)
    }
  }
  let sorted = [...counts.keys()].sort((a, b) => a - b)
  if (sorted.length > 7) {
    const curated = sorted.filter((s) => FILM_DURATION_ANCHORS.includes(s) || s === selectedDuration.value)
    if (curated.length > 0) sorted = curated
  }
  if (sorted.length > 7) {
    const core = sorted.filter((s) => CORE_DURATION_ANCHORS.includes(s) || s === selectedDuration.value)
    sorted = core.length > 0 ? core : sorted.slice(0, 7)
  }
  return sorted.map((seconds) => ({
    seconds,
    count: counts.get(seconds) ?? 0
  }))
})

const hasActiveVideoFilter = computed(
  () =>
    selectedFamily.value !== '' ||
    selectedMode.value !== '' ||
    selectedBilling.value !== '' ||
    selectedDuration.value !== null ||
    (!hasExternalSearch.value && localSearchQuery.value.trim() !== '')
)

function resetVideoFilters() {
  selectedFamily.value = ''
  selectedMode.value = ''
  selectedBilling.value = ''
  selectedDuration.value = null
  if (!hasExternalSearch.value) localSearchQuery.value = ''
}

const availableCapabilities = computed<string[]>(() => {
  const known = VIDEO_CAPABILITIES.filter((cap) =>
    props.catalog.models.some((m) => m.capabilities.includes(cap))
  )
  const extra = new Set<string>()
  for (const m of props.catalog.models) {
    for (const cap of m.capabilities) {
      if (!Object.prototype.hasOwnProperty.call(VIDEO_CAPABILITY_KEYS, cap)) {
        extra.add(cap)
      }
    }
  }
  return [...known, ...[...extra].sort()]
})

function capabilityShortLabel(cap: string): string {
  if (Object.prototype.hasOwnProperty.call(VIDEO_CAPABILITY_KEYS, cap)) {
    const key = VIDEO_CAPABILITY_KEYS[cap as VideoPlazaCapability]
    return t(`modelPlaza.video.capabilitiesShort.${key}`)
  }
  return cap
}

const displayTitleMap = computed(() => buildVideoDisplayTitleMap(props.catalog.models))

function displayTitle(model: VideoPlazaModel): string {
  return displayTitleMap.value.get(model.id) ?? stripVideoTitleHash(model.name)
}

const filteredModels = computed(() =>
  props.catalog.models.filter((m) => {
    if (selectedDuration.value !== null && !modelSupportsDuration(m, selectedDuration.value)) {
      return false
    }
    return matchesVideoFilter(m, {
      family: selectedFamily.value,
      mode: selectedMode.value,
      billingUnit: selectedBilling.value,
      query: effectiveSearch.value
    })
  })
)

function startingFor(model: VideoPlazaModel) {
  return getVideoStartingPrice(model)
}

function unitSuffix(unit: VideoPlazaBillingUnit): string {
  return unit === 'second'
    ? t('modelPlaza.video.unitSuffixSecond')
    : t('modelPlaza.video.unitSuffixGeneration')
}

function medallionKind(family: string): 'arch' | 'wave' | 'diamond' | 'blocks' | 'chevron' | 'spark' {
  const f = family.toLowerCase()
  if (f.includes('happy')) return 'arch'
  if (f.includes('wan')) return 'wave'
  if (f.includes('seedance') || f.includes('dance')) return 'diamond'
  if (f.includes('minimax') || f.includes('hailuo')) return 'blocks'
  if (f.includes('kling')) return 'chevron'
  return 'spark'
}

function medallionSvg(family: string): string {
  const kind = medallionKind(family)
  const paths: Record<typeof kind, string> = {
    arch: '<path d="M4 16c2-6 5-10 8-10s6 4 8 10"/><circle cx="12" cy="14" r="2.5"/>',
    wave: '<path d="M4 7l4 10 4-7 4 7 4-10"/>',
    diamond: '<polygon points="12 3 21 12 12 21 3 12"/><circle cx="12" cy="12" r="2.5"/>',
    blocks: '<rect x="4" y="4" width="7" height="7" rx="2"/><rect x="13" y="4" width="7" height="7" rx="2"/><rect x="8.5" y="13" width="7" height="7" rx="2"/>',
    chevron: '<path d="M6 4v16M18 4l-9 8 9 8"/>',
    spark: '<path d="M12 3l2.4 5.6L20 11l-5.6 2.4L12 19l-2.4-5.6L4 11l5.6-2.4z"/>'
  }
  return paths[kind]
}

async function copyModelId(id: string) {
  try {
    await navigator.clipboard.writeText(id)
    copiedId.value = id
    if (copyTimer) clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      if (copiedId.value === id) copiedId.value = ''
    }, 1500)
  } catch {
    // Clipboard unavailable; ID remains selectable inline.
  }
}

onUnmounted(() => {
  if (copyTimer) clearTimeout(copyTimer)
})
</script>

<style scoped>
.v6-pearl-panel {
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.88) 0%, rgba(255, 255, 255, 0.68) 58%, rgba(255, 255, 255, 0.80) 100%));
  backdrop-filter: blur(28px) saturate(200%);
  -webkit-backdrop-filter: blur(28px) saturate(200%);
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.96),
    inset 1px 0 0 rgba(255, 255, 255, 0.38),
    0 0 0 1px rgba(15, 23, 42, 0.068),
    0 14px 34px -16px rgba(32, 28, 76, 0.14),
    0 2px 6px -1px rgba(15, 23, 42, 0.045);
}

.v6-video-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(430px, 1fr));
  gap: 1rem;
}

@media (max-width: 1180px) {
  .v6-video-grid {
    grid-template-columns: repeat(auto-fill, minmax(360px, 1fr));
  }
}

@media (max-width: 779px) {
  .v6-video-grid {
    grid-template-columns: 1fr;
  }
}

.v6-vcard {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 146px;
  position: relative;
  overflow: hidden;
  border-radius: 20px;
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.88) 0%, rgba(255, 255, 255, 0.68) 58%, rgba(255, 255, 255, 0.80) 100%));
  backdrop-filter: blur(28px) saturate(200%);
  -webkit-backdrop-filter: blur(28px) saturate(200%);
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.96),
    inset 1px 0 0 rgba(255, 255, 255, 0.38),
    0 0 0 1px rgba(15, 23, 42, 0.068),
    0 14px 34px -16px rgba(32, 28, 76, 0.16),
    0 2px 6px -1px rgba(15, 23, 42, 0.045);
  transition: transform 0.22s cubic-bezier(0.22, 1, 0.36, 1), box-shadow 0.22s ease;
}

.v6-vcard:hover {
  transform: translateY(-2px);
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.98),
    0 0 0 1px rgba(99, 102, 241, 0.22),
    0 22px 44px -16px rgba(99, 102, 241, 0.22),
    0 4px 12px -2px rgba(15, 23, 42, 0.06);
}

.v6-vrail {
  position: relative;
  z-index: 2;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  justify-content: space-between;
  padding: 1rem;
  text-align: right;
  border-left: 1px solid var(--v6-line, rgba(15, 23, 42, 0.08));
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.52) 0%, rgba(248, 249, 252, 0.34) 100%);
}

@media (max-width: 639px) {
  .v6-vcard {
    grid-template-columns: 1fr;
  }

  .v6-vrail {
    border-left: 0;
    border-top: 1px solid var(--v6-line, rgba(15, 23, 42, 0.08));
    flex-direction: row;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
    text-align: left;
  }
}

.v6-medallion {
  width: 32px;
  height: 32px;
  border-radius: 10px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.72), 0 6px 14px -8px rgba(15, 23, 42, 0.25);
}

.v6-medallion.tone-arch {
  background: linear-gradient(135deg, rgba(99, 102, 241, 0.18), rgba(168, 85, 247, 0.16));
  color: #4f46e5;
}

.v6-medallion.tone-wave {
  background: linear-gradient(135deg, rgba(14, 165, 233, 0.18), rgba(56, 189, 248, 0.16));
  color: #0284c7;
}

.v6-medallion.tone-diamond {
  background: linear-gradient(135deg, rgba(236, 72, 153, 0.16), rgba(139, 92, 246, 0.16));
  color: #be185d;
}

.v6-medallion.tone-blocks {
  background: linear-gradient(135deg, rgba(245, 158, 11, 0.18), rgba(249, 115, 11, 0.15));
  color: #c2410c;
}

.v6-medallion.tone-chevron {
  background: linear-gradient(135deg, rgba(16, 185, 129, 0.18), rgba(20, 184, 166, 0.15));
  color: #047857;
}

.v6-medallion.tone-spark {
  background: linear-gradient(135deg, rgba(99, 102, 241, 0.16), rgba(56, 189, 248, 0.16));
  color: #4338ca;
}

.v6-dur-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  padding: 3px 9px;
  border-radius: 9999px;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
  background: var(--v6-dur-bg, rgba(14, 165, 233, 0.11));
  color: var(--v6-dur-fg, #0369a1);
}

.v6-dur-badge > span {
  overflow: hidden;
  text-overflow: ellipsis;
}

.v6-seg-track {
  display: inline-flex;
  align-items: center;
  padding: 3px;
  border-radius: 13px;
  background: rgba(15, 23, 42, 0.048);
  border: 1px solid rgba(15, 23, 42, 0.075);
}

.v6-seg-btn {
  padding: 5px 11px;
  border-radius: 10px;
  font-size: 12px;
  font-weight: 500;
  color: var(--v6-ink-2, #334155);
  white-space: nowrap;
  transition: all 0.16s ease;
}

.v6-seg-btn.is-active {
  background: rgba(255, 255, 255, 0.94);
  color: var(--v6-ink, #0f172a);
  font-weight: 600;
  box-shadow: 0 6px 18px -6px rgba(30, 27, 75, 0.16), 0 1px 2px rgba(15, 23, 42, 0.05);
}

.v6-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 11px;
  border-radius: 9999px;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  color: var(--v6-ink-2, #334155);
  background: transparent;
  transition: all 0.16s ease;
}

.v6-pill:hover {
  background: rgba(255, 255, 255, 0.72);
  color: var(--v6-ink, #0f172a);
}

.v6-pill.is-active {
  background: linear-gradient(180deg, #252a3a 0%, #10131c 100%);
  color: #ffffff;
  font-weight: 600;
  box-shadow: 0 8px 18px -6px rgba(15, 23, 42, 0.42), inset 0 1px 0 rgba(255, 255, 255, 0.28);
}

.v6-btn-soft {
  background: rgba(255, 255, 255, 0.74);
  border: 1px solid rgba(15, 23, 42, 0.10);
  color: var(--v6-ink, #0f172a);
  border-radius: 11px;
  font-size: 12px;
  font-weight: 600;
  padding: 5px 11px;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.96);
  transition: all 0.16s ease;
}

.v6-btn-soft:hover {
  background: rgba(255, 255, 255, 0.96);
  border-color: rgba(67, 56, 202, 0.34);
}

.v6-ctrl {
  background: rgba(255, 255, 255, 0.74);
  border: 1px solid rgba(15, 23, 42, 0.10);
  color: var(--v6-ink, #0f172a);
  border-radius: 12px;
  font-size: 12px;
  outline: none;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.96);
  transition: border-color 0.16s ease, box-shadow 0.16s ease, background-color 0.16s ease;
}

.v6-ctrl:focus {
  background: rgba(255, 255, 255, 0.96);
  border-color: rgba(99, 102, 241, 0.55);
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.14);
}

.v6-select {
  appearance: none;
  -webkit-appearance: none;
  border-radius: 12px;
  border: 1px solid rgba(15, 23, 42, 0.10);
  background-color: rgba(255, 255, 255, 0.78);
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='14' height='14' viewBox='0 0 24 24' fill='none' stroke='%235B687E' stroke-width='2.2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E");
  background-repeat: no-repeat;
  background-position: right 0.625rem center;
  background-size: 0.875rem;
  padding: 0.25rem 2rem 0.25rem 0.75rem;
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--v6-ink, #0f172a);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.96);
  outline: none;
}

.v6-select option {
  background-color: #ffffff;
  color: #0b0e17;
}

@media (prefers-reduced-motion: reduce) {
  .v6-vcard,
  .v6-vcard:hover {
    transition: none;
    transform: none;
  }
}
</style>

<style>
.dark .v6-video-section .v6-pearl-panel {
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.115) 0%, rgba(255, 255, 255, 0.065) 58%, rgba(255, 255, 255, 0.085) 100%));
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.22),
    0 0 0 1px rgba(255, 255, 255, 0.08),
    0 18px 42px -18px rgba(0, 0, 0, 0.54);
}

.dark .v6-video-section .v6-vcard {
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.115) 0%, rgba(255, 255, 255, 0.065) 58%, rgba(255, 255, 255, 0.085) 100%));
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.22),
    0 0 0 1px rgba(255, 255, 255, 0.08),
    0 18px 42px -18px rgba(0, 0, 0, 0.56);
}

.dark .v6-video-section .v6-vcard:hover {
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.28),
    0 0 0 1px rgba(255, 255, 255, 0.18),
    0 24px 52px -16px rgba(0, 0, 0, 0.68);
}

.dark .v6-video-section .v6-vrail {
  border-left-color: rgba(255, 255, 255, 0.10);
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.08) 0%, rgba(255, 255, 255, 0.03) 100%);
}

@media (max-width: 639px) {
  .dark .v6-video-section .v6-vrail {
    border-top-color: rgba(255, 255, 255, 0.10);
  }
}

.dark .v6-video-section .v6-medallion {
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22), 0 6px 14px -8px rgba(0, 0, 0, 0.48);
}

.dark .v6-video-section .v6-medallion.tone-arch {
  color: #a5b4fc;
}

.dark .v6-video-section .v6-medallion.tone-wave {
  color: #7dd3fc;
}

.dark .v6-video-section .v6-medallion.tone-diamond {
  color: #f9a8d4;
}

.dark .v6-video-section .v6-medallion.tone-blocks {
  color: #fcd34d;
}

.dark .v6-video-section .v6-medallion.tone-chevron {
  color: #6ee7b7;
}

.dark .v6-video-section .v6-medallion.tone-spark {
  color: #c7d2fe;
}

.dark .v6-video-section .v6-dur-badge {
  background: var(--v6-dur-bg, rgba(56, 189, 248, 0.16));
  color: var(--v6-dur-fg, #7dd3fc);
}

.dark .v6-video-section .v6-seg-track {
  background: rgba(255, 255, 255, 0.085);
  border-color: rgba(255, 255, 255, 0.13);
}

.dark .v6-video-section .v6-seg-btn {
  color: #e2e8f4;
}

.dark .v6-video-section .v6-seg-btn.is-active {
  background: rgba(255, 255, 255, 0.16);
  color: #ffffff;
  box-shadow: 0 8px 20px -8px rgba(0, 0, 0, 0.45), inset 0 1px 0 rgba(255, 255, 255, 0.28);
}

.dark .v6-video-section .v6-pill {
  color: #e2e8f4;
}

.dark .v6-video-section .v6-pill:hover {
  background: rgba(255, 255, 255, 0.10);
  color: #ffffff;
}

.dark .v6-video-section .v6-pill.is-active {
  background: linear-gradient(180deg, #ffffff 0%, #e8ecf5 100%);
  color: #0b0e17;
  box-shadow: 0 8px 20px -8px rgba(0, 0, 0, 0.45), inset 0 1px 0 #ffffff;
}

.dark .v6-video-section .v6-btn-soft {
  background: rgba(255, 255, 255, 0.085);
  border-color: rgba(255, 255, 255, 0.15);
  color: #ffffff;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22);
}

.dark .v6-video-section .v6-btn-soft:hover {
  background: rgba(255, 255, 255, 0.15);
}

.dark .v6-video-section .v6-ctrl {
  background: rgba(255, 255, 255, 0.085);
  border-color: rgba(255, 255, 255, 0.15);
  color: #ffffff;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22);
}

.dark .v6-video-section .v6-select {
  border-color: rgba(255, 255, 255, 0.15);
  background-color: rgba(255, 255, 255, 0.085);
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='14' height='14' viewBox='0 0 24 24' fill='none' stroke='%23A8B6CC' stroke-width='2.2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E");
  color: #ffffff;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22);
}

.dark .v6-video-section .v6-select option {
  background-color: #1e2233;
  color: #f8fafc;
}
</style>
