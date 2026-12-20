<template>
  <section class="v6-video-section space-y-3" data-testid="plaza-video-section">
    <!-- Compact Header + View Segmented Track -->
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <h2 class="text-base font-bold tracking-[-0.02em] text-[color:var(--v6-ink,#0B1220)] dark:text-white">
          {{ t('modelPlaza.video.sectionTitle') }}
        </h2>
        <span
          class="inline-flex items-center rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 text-[11px] font-medium text-[color:var(--v6-ink-2,#263247)] ring-1 ring-inset ring-slate-900/[0.16] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E6EDF7)] dark:ring-white/20"
        >
          {{ catalog.group_name }}
        </span>
        <span
          v-if="catalog.is_exclusive"
          class="inline-flex items-center gap-1 rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 text-[11px] font-medium text-[color:var(--v6-ink-2,#263247)] ring-1 ring-inset ring-slate-900/[0.16] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E6EDF7)] dark:ring-white/20"
        >
          <Icon name="shield" size="xs" class="h-3 w-3 opacity-75" />
          {{ t('modelPlaza.badges.exclusive') }}
        </span>
        <span class="text-xs font-medium tabular-nums text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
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
      <!-- Row 1: Family pills + Dynamic actual-duration pills (flex-wrap prevents right-edge clipping) -->
      <div v-if="families.length > 1 || durationFilterOptions.length > 0" class="flex flex-wrap items-center justify-between gap-2">
        <div v-if="families.length > 1" class="flex min-w-0 flex-wrap items-center gap-1.5">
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
            class="inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-1 text-xs font-medium transition-all"
            :class="tonePillClass(familyTone(fam.name), selectedFamily === fam.name)"
            @click="selectedFamily = fam.name"
          >
            {{ fam.name }}
            <span class="tabular-nums opacity-80">{{ fam.count }}</span>
          </button>
        </div>

        <div
          v-if="durationFilterOptions.length > 0"
          class="flex flex-wrap items-center gap-1.5"
          role="group"
          :aria-label="t('modelPlaza.videoModal.duration')"
          data-testid="video-duration-filters"
        >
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
            class="inline-flex items-center gap-1 whitespace-nowrap rounded-full border px-2.5 py-1 text-xs font-medium tabular-nums transition-all"
            :class="tonePillClass(durationTone(opt.seconds), selectedDuration === opt.seconds)"
            @click="selectedDuration = opt.seconds"
          >
            {{ opt.seconds }}{{ t('modelPlaza.video.unitSuffixSecond') }}
            <span class="opacity-80">{{ opt.count }}</span>
          </button>
        </div>
      </div>

      <!-- Row 2: Search (when standalone) + Mode Select + Sort Select + Billing track + Reset -->
      <div
        class="flex flex-wrap items-center gap-2"
        :class="{ 'border-t border-slate-900/[0.16] pt-2.5 dark:border-white/[0.18]': families.length > 1 || durationFilterOptions.length > 0 }"
      >
        <div v-if="!hasExternalSearch" class="relative min-w-[12rem] flex-1">
          <Icon
            name="search"
            size="sm"
            class="pointer-events-none absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]"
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
            class="absolute right-2 top-1/2 -translate-y-1/2 text-[color:var(--v6-ink-3,#475569)] hover:text-[color:var(--v6-ink,#0B1220)] dark:hover:text-white"
            @click="localSearchQuery = ''"
          >
            <Icon name="x" size="xs" class="h-3.5 w-3.5" />
          </button>
        </div>

        <Select
          v-model="selectedMode"
          :options="modeSelectOptions"
          :aria-label="t('modelPlaza.video.capabilityLabel')"
          :searchable="false"
          class="v6-video-select w-36 shrink-0"
          data-testid="video-mode-select"
        />

        <Select
          v-model="sortBy"
          :options="sortOptions"
          :aria-label="t('modelPlaza.video.sort.label')"
          :searchable="false"
          class="v6-video-select w-40 shrink-0"
          data-testid="video-sort-select"
        />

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
          class="ml-auto inline-flex h-8 items-center gap-1 rounded-xl px-2.5 text-xs font-medium text-[color:var(--v6-ink-3,#475569)] transition hover:bg-black/[0.05] hover:text-[color:var(--v6-ink,#0B1220)] dark:text-[color:var(--v6-ink-3,#B8C7DC)] dark:hover:bg-white/[0.09] dark:hover:text-white"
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
        <thead class="sticky top-0 z-10 border-b border-[rgba(15,23,42,0.18)] bg-[#ECEFF9]/95 text-[11px] font-bold text-[#0B1220] dark:border-white/[0.18] dark:bg-[#0B101D] dark:text-[color:var(--v6-ink-2,#E6EDF7)]">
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
        <tbody class="divide-y divide-[rgba(15,23,42,0.13)] dark:divide-white/[0.12]">
          <tr
            v-for="model in filteredModels"
            :key="model.id"
            :data-testid="`video-model-row-${model.id}`"
            class="cursor-pointer transition-colors odd:bg-[rgba(255,255,255,0.44)] even:bg-[rgba(241,244,253,0.36)] hover:bg-[rgba(255,255,255,0.74)] dark:odd:bg-[rgba(11,16,28,0.78)] dark:even:bg-[rgba(17,24,40,0.82)] dark:hover:bg-[rgba(56,189,248,0.10)]"
            @click="emit('select', model)"
          >
            <td class="py-2.5 pl-4 pr-3">
              <div class="font-semibold text-[color:var(--v6-ink,#0B1220)] dark:text-white">{{ displayTitle(model) }}</div>
              <div class="mt-0.5 flex items-center gap-1">
                <code class="rounded border border-[rgba(13,148,136,0.24)] bg-[rgba(13,148,136,0.09)] px-1.5 py-0.5 font-mono text-[11px] font-medium text-[#0F766E] dark:border-[rgba(45,212,191,0.30)] dark:bg-[rgba(20,184,166,0.14)] dark:text-[#5EEAD4]">{{ model.id }}</code>
                <button
                  type="button"
                  class="inline-flex h-5 w-5 items-center justify-center rounded transition hover:bg-black/[0.06] dark:hover:bg-white/10"
                  :class="copiedId === model.id ? 'text-[#047857] dark:text-[#4ADE80]' : 'text-[#0F766E] hover:text-[#0B1220] dark:text-[#5EEAD4] dark:hover:text-white'"
                  :title="t('modelPlaza.video.copyId')"
                  :aria-label="t('modelPlaza.video.copyId')"
                  @click.stop="copyModelId(model.id)"
                >
                  <Icon :name="copiedId === model.id ? 'check' : 'copy'" size="xs" />
                </button>
              </div>
            </td>
            <td class="whitespace-nowrap px-3 py-2.5">
              <span
                class="inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium"
                :class="toneRestClass(familyTone(model.family))"
              >
                {{ model.family }}
              </span>
            </td>
            <td class="px-3 py-2.5">
              <div class="flex flex-wrap items-center gap-x-1.5 gap-y-0.5">
                <span
                  v-for="(cap, idx) in model.capabilities"
                  :key="cap"
                  class="inline-flex items-center gap-1.5 text-[11px] font-medium"
                  :class="capabilityTextClass(cap)"
                >
                  <span v-if="idx > 0" class="text-[color:var(--v6-ink-3,#475569)] opacity-45" aria-hidden="true">·</span>
                  {{ capabilityShortLabel(cap) }}
                </span>
              </div>
            </td>
            <td class="whitespace-nowrap px-3 py-2.5">
              <span
                v-if="durationMetaFor(model)"
                class="v6-dur-badge border tabular-nums"
                :class="toneRestClass(durationTone(durationMetaFor(model)!.maxSeconds))"
                :title="durationMetaFor(model)!.title"
              >
                <svg class="shrink-0" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                  <circle cx="12" cy="12" r="9" />
                  <path d="M12 7v5l3 2" />
                </svg>
                <span>{{ durationMetaFor(model)!.label }}</span>
              </span>
              <span v-else class="text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">—</span>
            </td>
            <td class="px-3 py-2.5">
              <div class="flex flex-wrap items-center gap-1">
                <span
                  v-for="res in model.resolutions"
                  :key="res"
                  class="rounded-md border px-1.5 py-0.5 text-[10px] font-semibold uppercase tabular-nums"
                  :class="resolutionChipClass(res)"
                >
                  {{ res }}
                </span>
              </div>
            </td>
            <td class="whitespace-nowrap px-3 py-2.5 text-right tabular-nums">
              <template v-if="startingFor(model)">
                <strong class="text-[14px] font-bold text-[color:var(--v6-price-col,#312E81)] dark:text-[color:var(--v6-price-col,#C7D2FE)]">
                  {{ formatVideoAmount(startingFor(model)!.amount, priceDisplay) }}
                </strong>
                <span class="ml-0.5 text-[11px] text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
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
                <h3 class="break-words text-[14px] font-semibold leading-snug text-[color:var(--v6-ink,#0B1220)] [text-wrap:pretty] dark:text-white">
                  {{ displayTitle(model) }}
                </h3>
                <p class="mt-0.5 truncate text-xs font-medium" :class="toneTextClass(familyTone(model.family))">
                  {{ model.family }}
                </p>
              </div>
            </div>

            <span
              class="mt-0.5 inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-[11px] font-semibold"
              :class="model.billing_unit === 'second'
                ? 'bg-emerald-500/10 text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-300'
                : 'bg-violet-500/10 text-violet-700 dark:bg-violet-400/15 dark:text-violet-300'"
            >
              <span
                class="h-[6px] w-[6px] rounded-full"
                :class="model.billing_unit === 'second' ? 'bg-emerald-600 dark:bg-emerald-400' : 'bg-violet-600 dark:bg-violet-400'"
                aria-hidden="true"
              ></span>
              {{ model.billing_unit === 'second' ? t('modelPlaza.video.unitSecond') : t('modelPlaza.video.unitGeneration') }}
            </span>
          </div>

          <!-- Colorful semantic resolution chips -->
          <div v-if="model.resolutions.length > 0" class="flex flex-wrap items-center gap-1.5 text-xs">
            <span
              v-for="res in model.resolutions"
              :key="res"
              class="rounded-lg border px-2 py-0.5 text-[11px] font-semibold uppercase tabular-nums"
              :class="resolutionChipClass(res)"
            >
              {{ res }}
            </span>
          </div>

          <!-- Copyable Exact Model ID (luminous teal-cyan) -->
          <button
            type="button"
            class="inline-flex w-fit max-w-full items-center gap-1.5 truncate rounded-lg border border-[rgba(13,148,136,0.24)] bg-[rgba(13,148,136,0.09)] px-2.5 py-1 font-mono text-[11px] font-medium text-[#0F766E] transition hover:border-[rgba(13,148,136,0.40)] hover:bg-[rgba(13,148,136,0.14)] dark:border-[rgba(45,212,191,0.30)] dark:bg-[rgba(20,184,166,0.14)] dark:text-[#5EEAD4] dark:hover:border-[rgba(45,212,191,0.48)] dark:hover:bg-[rgba(20,184,166,0.20)]"
            :title="t('modelPlaza.video.copyId')"
            :aria-label="t('modelPlaza.video.copyId')"
            @click.stop="copyModelId(model.id)"
          >
            <span class="truncate">{{ model.id }}</span>
            <Icon
              :name="copiedId === model.id ? 'check' : 'copy'"
              size="xs"
              class="shrink-0"
              :class="copiedId === model.id ? 'text-emerald-600 dark:text-emerald-400' : 'opacity-80'"
            />
          </button>

          <!-- Semantic Color Capability Footer -->
          <div class="flex items-center justify-between gap-2 border-t border-slate-900/[0.14] pt-2 text-xs dark:border-white/[0.14]">
            <div class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5">
              <span
                v-for="(cap, idx) in model.capabilities"
                :key="cap"
                class="inline-flex items-center gap-1.5 font-medium"
                :class="capabilityTextClass(cap)"
              >
                <span v-if="idx > 0" class="text-[color:var(--v6-ink-3,#475569)] opacity-45" aria-hidden="true">·</span>
                {{ capabilityShortLabel(cap) }}
              </span>
            </div>
            <span v-if="model.description" class="hidden shrink-0 text-[11px] text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)] sm:inline" :title="model.description">
              {{ catalog.group_name }}
            </span>
          </div>
        </div>

        <!-- Right: 146px Translucent Quartz Price & Duration Rail -->
        <div class="v6-vrail">
          <div class="min-w-0 sm:w-full">
            <div class="mb-1 text-[11px] font-medium text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
              {{ t('modelPlaza.video.startingFrom') }}
            </div>
            <div class="flex items-baseline gap-0.5 whitespace-nowrap leading-none tabular-nums sm:justify-end">
              <template v-if="startingFor(model)">
                <span class="text-[20px] font-bold tracking-tight text-[color:var(--v6-price-col,#312E81)] dark:text-[color:var(--v6-price-col,#C7D2FE)]">
                  {{ formatVideoAmount(startingFor(model)!.amount, priceDisplay) }}
                </span>
                <span class="ml-0.5 text-[11px] font-medium text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
                  /{{ unitSuffix(startingFor(model)!.unit) }}
                </span>
              </template>
              <span v-else class="text-sm font-semibold text-[#B45309] dark:text-[#FCD34D]">
                {{ t('modelPlaza.video.liveQuote') }}
              </span>
            </div>
          </div>

          <div class="my-2 hidden h-px w-full bg-[rgba(15,23,42,0.16)] sm:block dark:bg-white/[0.18]"></div>

          <div class="flex min-w-0 flex-wrap items-center justify-end gap-2 sm:w-full sm:flex-col sm:items-end">
            <div v-if="durationMetaFor(model)" class="max-w-full text-right">
              <span
                class="v6-dur-badge border tabular-nums"
                :class="toneRestClass(durationTone(durationMetaFor(model)!.maxSeconds))"
                :title="durationMetaFor(model)!.title"
              >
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
      class="v6-pearl-panel rounded-[20px] border border-dashed border-slate-900/[0.18] px-5 py-10 text-center text-sm text-[color:var(--v6-ink-3,#475569)] dark:border-white/20 dark:text-[color:var(--v6-ink-3,#B8C7DC)]"
    >
      {{ catalog.models.length > 0 ? t('modelPlaza.video.noMatch') : t('modelPlaza.video.empty') }}
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Select from '@/components/common/Select.vue'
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

type VideoSortKey = 'default' | 'price_asc' | 'price_desc' | 'duration_desc' | 'name_asc'
type ColorTone = 'violet' | 'rose' | 'fuchsia' | 'amber' | 'sky' | 'teal' | 'indigo' | 'emerald' | 'cyan' | 'purple'

interface DurationMeta {
  label: string
  title: string
  discrete: number[]
  ranges: Array<[number, number]>
  maxSeconds: number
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
const sortBy = ref<VideoSortKey>('default')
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
      map.set(model.id, { label, title, discrete, ranges, maxSeconds: discrete[discrete.length - 1] })
    } else if (discrete.length === 0) {
      const parts = ranges.map(formatRangeSegment)
      const title = `${parts.join(' · ')} ${secUnit}`
      const overallMin = ranges[0][0]
      const overallMax = ranges[ranges.length - 1][1]
      const label = ranges.length <= 2 ? title : `${overallMin}…${overallMax} ${secUnit}`
      map.set(model.id, { label, title, discrete, ranges, maxSeconds: overallMax })
    } else {
      const extraDiscrete = discrete.filter((sec) => !ranges.some(([lo, hi]) => sec >= lo && sec <= hi))
      if (extraDiscrete.length === 0) {
        const parts = ranges.map(formatRangeSegment)
        const title = `${parts.join(' · ')} ${secUnit}`
        const overallMin = ranges[0][0]
        const overallMax = ranges[ranges.length - 1][1]
        const label = ranges.length <= 2 ? title : `${overallMin}…${overallMax} ${secUnit}`
        map.set(model.id, { label, title, discrete, ranges, maxSeconds: overallMax })
      } else {
        const segments: Array<{ start: number; text: string }> = [
          ...ranges.map((r) => ({ start: r[0], text: formatRangeSegment(r) })),
          ...extraDiscrete.map((s) => ({ start: s, text: `${s}` }))
        ].sort((a, b) => a.start - b.start)
        const title = `${segments.map((s) => s.text).join(' · ')} ${secUnit}`
        const overallMin = Math.min(ranges[0][0], extraDiscrete[0])
        const overallMax = Math.max(ranges[ranges.length - 1][1], extraDiscrete[extraDiscrete.length - 1])
        const label = segments.length <= 2 ? title : `${overallMin}…${overallMax} ${secUnit}`
        map.set(model.id, { label, title, discrete, ranges, maxSeconds: overallMax })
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
    sortBy.value !== 'default' ||
    selectedBilling.value !== '' ||
    selectedDuration.value !== null ||
    (!hasExternalSearch.value && localSearchQuery.value.trim() !== '')
)

function resetVideoFilters() {
  selectedFamily.value = ''
  selectedMode.value = ''
  sortBy.value = 'default'
  selectedBilling.value = ''
  selectedDuration.value = null
  if (!hasExternalSearch.value) localSearchQuery.value = ''
}

const modeSelectOptions = computed(() => [
  { value: '', label: t('modelPlaza.controls.allCapabilities') },
  ...availableCapabilities.value.map((cap) => ({ value: cap, label: capabilityShortLabel(cap) }))
])

const sortOptions = computed(() => [
  { value: 'default', label: t('modelPlaza.video.sort.default') },
  { value: 'price_asc', label: t('modelPlaza.video.sort.priceAsc') },
  { value: 'price_desc', label: t('modelPlaza.video.sort.priceDesc') },
  { value: 'duration_desc', label: t('modelPlaza.video.sort.durationDesc') },
  { value: 'name_asc', label: t('modelPlaza.video.sort.nameAsc') }
])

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

function numericStartingPrice(model: VideoPlazaModel): number | null {
  const raw = startingFor(model)?.amount
  if (raw == null) return null
  const num = Number(raw)
  return Number.isFinite(num) ? num : null
}

const filteredModels = computed(() => {
  const list = props.catalog.models.filter((m) => {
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
  if (sortBy.value === 'default') return list
  const sorted = [...list]
  sorted.sort((a, b) => {
    if (sortBy.value === 'name_asc') {
      return displayTitle(a).localeCompare(displayTitle(b))
    }
    if (sortBy.value === 'duration_desc') {
      const ad = durationMetaFor(a)?.maxSeconds ?? -1
      const bd = durationMetaFor(b)?.maxSeconds ?? -1
      return bd - ad || displayTitle(a).localeCompare(displayTitle(b))
    }
    const ap = numericStartingPrice(a)
    const bp = numericStartingPrice(b)
    if (ap === null && bp === null) return displayTitle(a).localeCompare(displayTitle(b))
    if (ap === null) return 1
    if (bp === null) return -1
    const diff = sortBy.value === 'price_asc' ? ap - bp : bp - ap
    return diff !== 0 ? diff : displayTitle(a).localeCompare(displayTitle(b))
  })
  return sorted
})

const TONE_CLASSES: Record<ColorTone, { rest: string; active: string; text: string }> = {
  violet: {
    rest: 'border-violet-500/25 bg-violet-500/[0.09] text-violet-700 hover:bg-violet-500/15 dark:border-violet-400/30 dark:bg-violet-400/15 dark:text-violet-200 dark:hover:bg-violet-400/25',
    active: 'border-violet-600 bg-violet-600 text-white shadow-[0_6px_16px_-6px_rgba(124,58,237,0.55)] dark:border-violet-500 dark:bg-violet-500 dark:text-white',
    text: 'text-violet-700 dark:text-violet-300'
  },
  rose: {
    rest: 'border-rose-500/25 bg-rose-500/[0.09] text-rose-700 hover:bg-rose-500/15 dark:border-rose-400/30 dark:bg-rose-400/15 dark:text-rose-200 dark:hover:bg-rose-400/25',
    active: 'border-rose-600 bg-rose-600 text-white shadow-[0_6px_16px_-6px_rgba(225,29,72,0.55)] dark:border-rose-500 dark:bg-rose-500 dark:text-white',
    text: 'text-rose-700 dark:text-rose-300'
  },
  fuchsia: {
    rest: 'border-fuchsia-500/25 bg-fuchsia-500/[0.09] text-fuchsia-700 hover:bg-fuchsia-500/15 dark:border-fuchsia-400/30 dark:bg-fuchsia-400/15 dark:text-fuchsia-200 dark:hover:bg-fuchsia-400/25',
    active: 'border-fuchsia-600 bg-fuchsia-600 text-white shadow-[0_6px_16px_-6px_rgba(192,38,211,0.55)] dark:border-fuchsia-500 dark:bg-fuchsia-500 dark:text-white',
    text: 'text-fuchsia-700 dark:text-fuchsia-300'
  },
  amber: {
    rest: 'border-amber-500/30 bg-amber-500/10 text-amber-800 hover:bg-amber-500/15 dark:border-amber-400/30 dark:bg-amber-400/15 dark:text-amber-200 dark:hover:bg-amber-400/25',
    active: 'border-amber-600 bg-amber-600 text-white shadow-[0_6px_16px_-6px_rgba(217,119,6,0.55)] dark:border-amber-500 dark:bg-amber-500 dark:text-slate-950',
    text: 'text-amber-700 dark:text-amber-300'
  },
  sky: {
    rest: 'border-sky-500/25 bg-sky-500/[0.09] text-sky-700 hover:bg-sky-500/15 dark:border-sky-400/30 dark:bg-sky-400/15 dark:text-sky-200 dark:hover:bg-sky-400/25',
    active: 'border-sky-600 bg-sky-600 text-white shadow-[0_6px_16px_-6px_rgba(2,132,199,0.55)] dark:border-sky-500 dark:bg-sky-500 dark:text-white',
    text: 'text-sky-700 dark:text-sky-300'
  },
  teal: {
    rest: 'border-teal-500/25 bg-teal-500/[0.09] text-teal-700 hover:bg-teal-500/15 dark:border-teal-400/30 dark:bg-teal-400/15 dark:text-teal-200 dark:hover:bg-teal-400/25',
    active: 'border-teal-600 bg-teal-600 text-white shadow-[0_6px_16px_-6px_rgba(13,148,136,0.55)] dark:border-teal-500 dark:bg-teal-500 dark:text-white',
    text: 'text-teal-700 dark:text-teal-300'
  },
  indigo: {
    rest: 'border-indigo-500/25 bg-indigo-500/[0.09] text-indigo-700 hover:bg-indigo-500/15 dark:border-indigo-400/30 dark:bg-indigo-400/15 dark:text-indigo-200 dark:hover:bg-indigo-400/25',
    active: 'border-indigo-600 bg-indigo-600 text-white shadow-[0_6px_16px_-6px_rgba(79,70,229,0.55)] dark:border-indigo-500 dark:bg-indigo-500 dark:text-white',
    text: 'text-indigo-700 dark:text-indigo-300'
  },
  emerald: {
    rest: 'border-emerald-500/25 bg-emerald-500/[0.09] text-emerald-700 hover:bg-emerald-500/15 dark:border-emerald-400/30 dark:bg-emerald-400/15 dark:text-emerald-200 dark:hover:bg-emerald-400/25',
    active: 'border-emerald-600 bg-emerald-600 text-white shadow-[0_6px_16px_-6px_rgba(5,150,105,0.55)] dark:border-emerald-500 dark:bg-emerald-500 dark:text-white',
    text: 'text-emerald-700 dark:text-emerald-300'
  },
  cyan: {
    rest: 'border-cyan-500/25 bg-cyan-500/[0.09] text-cyan-800 hover:bg-cyan-500/15 dark:border-cyan-400/30 dark:bg-cyan-400/15 dark:text-cyan-200 dark:hover:bg-cyan-400/25',
    active: 'border-cyan-600 bg-cyan-600 text-white shadow-[0_6px_16px_-6px_rgba(8,145,178,0.55)] dark:border-cyan-500 dark:bg-cyan-500 dark:text-white',
    text: 'text-cyan-700 dark:text-cyan-300'
  },
  purple: {
    rest: 'border-purple-500/25 bg-purple-500/[0.09] text-purple-700 hover:bg-purple-500/15 dark:border-purple-400/30 dark:bg-purple-400/15 dark:text-purple-200 dark:hover:bg-purple-400/25',
    active: 'border-purple-600 bg-purple-600 text-white shadow-[0_6px_16px_-6px_rgba(147,51,234,0.55)] dark:border-purple-500 dark:bg-purple-500 dark:text-white',
    text: 'text-purple-700 dark:text-purple-300'
  }
}

function familyTone(family: string): ColorTone {
  const f = family.toLowerCase()
  if (f.includes('happywan') || f.includes('happy')) return 'violet'
  if (/(seedance|dance).*flash/.test(f)) return 'emerald'
  if (/(seedance|dance).*(2\.5|2\.6)/.test(f)) return 'rose'
  if (f.includes('seedance') || f.includes('dance')) return 'fuchsia'
  if (f.includes('minimax') || f.includes('hailuo')) return 'amber'
  if (f.includes('wan')) return 'sky'
  if (f.includes('kling')) return 'teal'
  const fallback: ColorTone[] = ['indigo', 'emerald', 'cyan', 'purple']
  let hash = 0
  for (let i = 0; i < f.length; i++) hash = (hash * 31 + f.charCodeAt(i)) >>> 0
  return fallback[hash % fallback.length]
}

function durationTone(seconds: number): ColorTone {
  if (seconds <= 5) return 'sky'
  if (seconds <= 10) return 'teal'
  if (seconds <= 15) return 'emerald'
  if (seconds <= 30) return 'indigo'
  if (seconds <= 45) return 'violet'
  return 'amber'
}

function tonePillClass(tone: ColorTone, active: boolean): string {
  return active ? TONE_CLASSES[tone].active : TONE_CLASSES[tone].rest
}

function toneRestClass(tone: ColorTone): string {
  return TONE_CLASSES[tone].rest
}

function toneTextClass(tone: ColorTone): string {
  return TONE_CLASSES[tone].text
}

function resolutionChipClass(res: string): string {
  const r = res.toLowerCase()
  if (r.includes('480')) return 'border-sky-500/25 bg-sky-500/[0.09] text-sky-700 dark:border-sky-400/30 dark:bg-sky-400/15 dark:text-sky-200'
  if (r.includes('720')) return 'border-indigo-500/25 bg-indigo-500/[0.09] text-indigo-700 dark:border-indigo-400/30 dark:bg-indigo-400/15 dark:text-indigo-200'
  if (r.includes('1080')) return 'border-violet-500/25 bg-violet-500/[0.09] text-violet-700 dark:border-violet-400/30 dark:bg-violet-400/15 dark:text-violet-200'
  if (r.includes('2k') || r.includes('4k') || r.includes('1440') || r.includes('2160')) {
    return 'border-amber-500/30 bg-amber-500/10 text-amber-800 dark:border-amber-400/30 dark:bg-amber-400/15 dark:text-amber-200'
  }
  return 'border-teal-500/25 bg-teal-500/[0.09] text-teal-700 dark:border-teal-400/30 dark:bg-teal-400/15 dark:text-teal-200'
}

function capabilityTextClass(cap: string): string {
  const c = cap.toLowerCase()
  if (c.includes('text')) return 'text-blue-700 dark:text-sky-300'
  if (c.includes('image')) return 'text-emerald-700 dark:text-emerald-300'
  if (c.includes('reference') || c.includes('ref')) return 'text-violet-700 dark:text-violet-300'
  if (c.includes('frame')) return 'text-amber-700 dark:text-amber-300'
  if (c.includes('audio')) return 'text-rose-700 dark:text-rose-300'
  return 'text-[color:var(--v6-ink-2,#263247)] dark:text-[color:var(--v6-ink-2,#E6EDF7)]'
}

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
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.82) 0%, rgba(250, 251, 255, 0.66) 58%, rgba(252, 253, 255, 0.76) 100%));
  backdrop-filter: blur(18px) saturate(180%);
  -webkit-backdrop-filter: blur(18px) saturate(180%);
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.94),
    inset 1px 0 0 rgba(255, 255, 255, 0.45),
    0 0 0 1px rgba(15, 23, 42, 0.16),
    0 14px 34px -16px rgba(32, 28, 76, 0.16),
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
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.82) 0%, rgba(250, 251, 255, 0.66) 58%, rgba(252, 253, 255, 0.76) 100%));
  backdrop-filter: blur(18px) saturate(180%);
  -webkit-backdrop-filter: blur(18px) saturate(180%);
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.94),
    inset 1px 0 0 rgba(255, 255, 255, 0.45),
    0 0 0 1px rgba(15, 23, 42, 0.16),
    0 14px 34px -16px rgba(32, 28, 76, 0.16),
    0 2px 6px -1px rgba(15, 23, 42, 0.045);
  transition: transform 0.22s cubic-bezier(0.22, 1, 0.36, 1), box-shadow 0.22s ease;
}

.v6-vcard:hover {
  transform: translateY(-2px);
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.94),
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
  border-left: 1px solid var(--v6-line, rgba(15, 23, 42, 0.16));
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.48) 0%, rgba(244, 246, 254, 0.28) 100%);
}

@media (max-width: 639px) {
  .v6-vcard {
    grid-template-columns: 1fr;
  }

  .v6-vrail {
    border-left: 0;
    border-top: 1px solid var(--v6-line, rgba(15, 23, 42, 0.16));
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
  background: rgba(15, 23, 42, 0.085);
  border: 1px solid rgba(15, 23, 42, 0.17);
}

.v6-seg-btn {
  padding: 5px 11px;
  border-radius: 10px;
  font-size: 12px;
  font-weight: 500;
  color: var(--v6-ink-2, #263247);
  white-space: nowrap;
  transition: all 0.16s ease;
}

.v6-seg-btn.is-active {
  background: #ffffff;
  color: rgb(var(--c-primary-700, 29 78 216));
  font-weight: 600;
  box-shadow: 0 2px 8px -2px rgb(var(--c-primary-600, 37 99 235) / 0.24), 0 0 0 1px rgb(var(--c-primary-500, 59 130 246) / 0.38);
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
  color: var(--v6-ink-2, #263247);
  background: transparent;
  transition: all 0.16s ease;
}

.v6-pill:hover {
  background: rgba(255, 255, 255, 0.78);
  color: var(--v6-ink, #0b1220);
}

.v6-pill.is-active {
  background: linear-gradient(180deg, #252a3a 0%, #10131c 100%);
  color: #ffffff;
  font-weight: 600;
  box-shadow: 0 8px 18px -6px rgba(15, 23, 42, 0.42), inset 0 1px 0 rgba(255, 255, 255, 0.28);
}

.v6-btn-soft {
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(15, 23, 42, 0.22);
  color: var(--v6-ink, #0b1220);
  border-radius: 11px;
  font-size: 12px;
  font-weight: 600;
  padding: 5px 11px;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.94);
  transition: all 0.16s ease;
}

.v6-btn-soft:hover {
  background: #ffffff;
  border-color: rgb(var(--c-primary-500, 59 130 246) / 0.55);
}

.v6-ctrl {
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(15, 23, 42, 0.22);
  color: var(--v6-ink, #0b1220);
  border-radius: 12px;
  font-size: 12px;
  outline: none;
  box-shadow: inset 0 1px 2px rgba(15, 23, 42, 0.05);
  transition: border-color 0.16s ease, box-shadow 0.16s ease, background-color 0.16s ease;
}

.v6-ctrl:hover {
  background: #ffffff;
  border-color: rgb(var(--c-primary-500, 59 130 246) / 0.55);
}

.v6-ctrl:focus {
  background: #ffffff;
  border-color: rgb(var(--c-primary-600, 37 99 235));
  box-shadow: 0 0 0 3px rgb(var(--c-primary-500, 59 130 246) / 0.18);
}

.v6-video-select :deep(.select-trigger) {
  height: 2.25rem;
  min-height: 2.25rem;
  border-radius: 12px;
  padding: 0.25rem 0.625rem 0.25rem 0.75rem;
  font-size: 0.75rem;
  font-weight: 500;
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
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(15, 22, 36, 0.78) 0%, rgba(12, 18, 30, 0.70) 58%, rgba(15, 22, 36, 0.76) 100%));
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.26),
    0 0 0 1px rgba(255, 255, 255, 0.22),
    0 18px 42px -18px rgba(0, 0, 0, 0.62);
}

.dark .v6-video-section .v6-vcard {
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(15, 22, 36, 0.78) 0%, rgba(12, 18, 30, 0.70) 58%, rgba(15, 22, 36, 0.76) 100%));
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.26),
    0 0 0 1px rgba(255, 255, 255, 0.22),
    0 18px 42px -18px rgba(0, 0, 0, 0.62);
}

.dark .v6-video-section .v6-vcard:hover {
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.34),
    0 0 0 1px rgba(255, 255, 255, 0.32),
    0 24px 52px -16px rgba(0, 0, 0, 0.72);
}

.dark .v6-video-section .v6-vrail {
  border-left-color: rgba(255, 255, 255, 0.18);
  background: linear-gradient(180deg, rgba(8, 13, 24, 0.56) 0%, rgba(8, 13, 24, 0.42) 100%);
}

@media (max-width: 639px) {
  .dark .v6-video-section .v6-vrail {
    border-top-color: rgba(255, 255, 255, 0.18);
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

.dark .v6-video-section .v6-seg-track {
  background: rgba(255, 255, 255, 0.08);
  border-color: rgba(255, 255, 255, 0.18);
}

.dark .v6-video-section .v6-seg-btn {
  color: #e6edf7;
}

.dark .v6-video-section .v6-seg-btn.is-active {
  background: rgb(var(--c-primary-500, 59 130 246) / 0.24);
  color: #ffffff;
  font-weight: 600;
  box-shadow: 0 2px 10px -2px rgba(0, 0, 0, 0.48), 0 0 0 1px rgb(var(--c-primary-400, 96 165 250) / 0.50);
}

.dark .v6-video-section .v6-pill {
  color: #e6edf7;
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
  background: rgba(8, 13, 24, 0.84);
  border-color: rgba(255, 255, 255, 0.22);
  color: #f8fafc;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22);
}

.dark .v6-video-section .v6-btn-soft:hover {
  background: rgba(255, 255, 255, 0.15);
}

.dark .v6-video-section .v6-ctrl {
  background: rgba(8, 13, 24, 0.84);
  border-color: rgba(255, 255, 255, 0.22);
  color: #f8fafc;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22);
}
</style>
