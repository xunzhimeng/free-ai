<template>
  <div class="v6-plaza-content space-y-3">
    <!-- Compact Single-Row Header: Title left | Currency Toggle + Rate Pill right -->
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="flex min-w-0 flex-wrap items-baseline gap-2.5">
        <h1 v-if="!embedded" class="truncate text-xl font-bold tracking-[-0.025em] text-[color:var(--v6-ink,#0F172A)] dark:text-white sm:text-2xl">
          {{ t('modelPlaza.title') }}
        </h1>
        <p v-if="!embedded" class="hidden truncate text-xs text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)] md:block">
          {{ t('modelPlaza.description') }}
        </p>
        <span
          v-if="!isAuthenticated"
          class="inline-flex items-center gap-1 rounded-full bg-[rgba(180,83,9,0.09)] px-2.5 py-0.5 text-[11px] font-medium text-[#B45309] dark:bg-amber-400/15 dark:text-[#FCD34D]"
        >
          <Icon name="infoCircle" size="xs" class="h-3 w-3" />
          {{ t('modelPlaza.anonymousHint') }}
        </span>
      </div>

      <!-- Compact Currency Basis & Visitor USD/CNY Switcher -->
      <div
        v-if="!loading && !error && response"
        class="flex flex-wrap items-center gap-2"
        data-testid="plaza-currency"
      >
        <template v-if="effectivePriceDisplay">
          <div
            class="v6-seg-track text-[11px] font-semibold"
            role="group"
            :aria-label="t('modelPlaza.currency.toggleLabel')"
            data-testid="plaza-currency-toggle"
          >
            <button
              v-for="curr in (['USD', 'CNY'] as const)"
              :key="curr"
              type="button"
              :data-testid="`plaza-currency-${curr.toLowerCase()}`"
              :aria-pressed="activeCustomerCurrency === curr"
              class="v6-seg-btn !px-2.5 !py-1 !text-[11px]"
              :class="{ 'is-active': activeCustomerCurrency === curr }"
              @click="visitorCurrency = curr"
            >
              {{ curr }}
            </button>
          </div>
          <span
            class="inline-flex items-center gap-1 rounded-full border border-[rgba(15,23,42,0.08)] bg-white/75 px-2.5 py-1 text-[11px] font-medium tabular-nums text-[color:var(--v6-ink-2,#334155)] dark:border-white/[0.12] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)]"
            :title="t('modelPlaza.currency.explanation', { value: effectivePriceDisplay.settings.wallet_unit_value, currency: effectivePriceDisplay.settings.wallet_currency })"
          >
            {{ t('modelPlaza.currency.reference', { rate: exchangeRateLabel }) }}
          </span>
          <span class="sr-only">
            {{ t('modelPlaza.currency.customerLabel', { currency: effectivePriceDisplay.settings.customer_currency }) }}
            {{ t('modelPlaza.currency.explanation', { value: effectivePriceDisplay.settings.wallet_unit_value, currency: effectivePriceDisplay.settings.wallet_currency }) }}
          </span>
        </template>
        <span
          v-else
          class="inline-flex items-center gap-1 rounded-full border border-[rgba(15,23,42,0.08)] bg-white/75 px-2.5 py-1 text-[11px] text-[color:var(--v6-ink-3,#5B687E)] dark:border-white/[0.12] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
        >
          {{ t('modelPlaza.currency.unavailable') }}
        </span>
      </div>
    </div>

    <!-- Compact Admin Price Description (Markdown) -->
    <div
      v-if="descriptionHtml"
      class="plaza-description v6-pearl-panel rounded-[20px] px-4 py-2.5 text-xs leading-relaxed"
      v-html="descriptionHtml"
    ></div>

    <!-- Loading / Error -->
    <div v-if="loading" class="flex min-h-[240px] items-center justify-center">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-indigo-600/20 border-t-indigo-600 dark:border-indigo-300/25 dark:border-t-indigo-300"></div>
    </div>
    <div
      v-else-if="error"
      class="rounded-[20px] border border-rose-200 bg-rose-50/90 px-5 py-8 text-center text-sm text-[#BE123C] dark:border-rose-500/30 dark:bg-rose-500/10 dark:text-[#FDA4AF]"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>
    <template v-else>
      <!-- Sticky Compact Control Bar (single-row desktop alignment — never wraps expandAll!) -->
      <div
        class="v6-pearl-panel sticky z-20 flex flex-wrap items-center gap-2 rounded-[20px] p-2 lg:flex-nowrap"
        :class="embedded ? 'top-16' : 'top-14'"
        data-testid="plaza-sticky-toolbar"
      >
        <!-- Modality Switcher -->
        <div
          v-if="hasVideoCatalog"
          class="v6-seg-track shrink-0"
          role="tablist"
          :aria-label="t('modelPlaza.modalities.label')"
          data-testid="plaza-modality-switcher"
        >
          <button
            v-for="tab in modalityTabs"
            :key="tab.id"
            type="button"
            role="tab"
            :aria-selected="activeModality === tab.id"
            :data-testid="`plaza-tab-${tab.id}`"
            class="v6-seg-btn inline-flex items-center gap-1"
            :class="{ 'is-active': activeModality === tab.id }"
            @click="activeModality = tab.id"
          >
            <span>{{ tab.label }}</span>
            <span class="rounded-full bg-black/[0.06] px-1.5 text-[10px] tabular-nums opacity-85 dark:bg-white/[0.12]">
              {{ tab.count }}
            </span>
          </button>
        </div>

        <!-- Single Unified Search Input (filters LLM + Video) -->
        <div class="relative min-w-[9.5rem] flex-1">
          <Icon
            name="search"
            size="sm"
            class="pointer-events-none absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
          />
          <input
            v-model="searchQuery"
            type="text"
            data-testid="plaza-unified-search"
            :placeholder="hasVideoCatalog ? t('modelPlaza.controls.searchAllPlaceholder') : t('modelPlaza.filters.searchPlaceholder')"
            class="v6-search-ctrl h-9 w-full pl-8 pr-8"
          />
          <button
            v-if="searchQuery"
            type="button"
            class="absolute right-2 top-1/2 -translate-y-1/2 text-[color:var(--v6-ink-3,#5B687E)] hover:text-[color:var(--v6-ink,#0F172A)] dark:hover:text-white"
            @click="searchQuery = ''"
          >
            <Icon name="x" size="xs" class="h-3.5 w-3.5" />
          </button>
        </div>

        <!-- Compact LLM Select Dropdowns -->
        <PlazaFilterBar
          v-if="showLlmSection"
          :platforms="platforms"
          :groups="groupOptions"
          :rates="rates"
          :platform="selectedPlatform"
          :group-id="selectedGroupId"
          :rate="selectedRate"
          :search="searchQuery"
          @update:platform="selectedPlatform = $event"
          @update:group-id="selectedGroupId = $event"
          @update:rate="selectedRate = $event"
          @update:search="searchQuery = $event"
        />

        <!-- Expand / Collapse All (locked on same row at lg+) -->
        <button
          v-if="showLlmSection && filteredGroups.length > 1"
          type="button"
          data-testid="plaza-toggle-all"
          class="inline-flex h-9 shrink-0 items-center gap-1 whitespace-nowrap rounded-xl border border-[rgba(15,23,42,0.10)] bg-white/75 px-3 text-xs font-medium text-[color:var(--v6-ink-2,#334155)] transition hover:bg-white dark:border-white/15 dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:hover:bg-white/[0.14]"
          @click="toggleExpandAll"
        >
          {{ allGroupsExpanded ? t('modelPlaza.controls.collapseAll') : t('modelPlaza.controls.expandAll') }}
        </button>
      </div>

      <!-- Equal-Rank LLM & Video Portal Strip on "All" Tab -->
      <div
        v-if="activeModality === 'all' && hasVideoCatalog && filteredGroups.length > 0"
        class="grid gap-3 md:grid-cols-2"
        data-testid="plaza-modality-overview"
      >
        <button
          type="button"
          class="v6-pearl-panel group flex items-center justify-between gap-3 rounded-[20px] px-4 py-3.5 text-left transition hover:-translate-y-0.5"
          @click="activeModality = 'llm'"
        >
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span class="h-[7px] w-[7px] rounded-full bg-indigo-500" aria-hidden="true"></span>
              <span class="text-sm font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">{{ t('modelPlaza.modalities.llm') }}</span>
              <span class="text-xs font-semibold tabular-nums text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">{{ llmModelsCount }}</span>
            </div>
            <p class="mt-0.5 truncate text-xs text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ filteredGroups.slice(0, 3).map((g) => g.name).join(' · ') }}
            </p>
          </div>
          <span class="shrink-0 text-xs font-semibold text-[color:var(--v6-brand,#3730A3)] transition group-hover:translate-x-0.5 dark:text-[color:var(--v6-price-col,#C7D2FE)]">
            →
          </span>
        </button>

        <button
          type="button"
          class="v6-pearl-panel group flex items-center justify-between gap-3 rounded-[20px] px-4 py-3.5 text-left transition hover:-translate-y-0.5"
          @click="activeModality = 'video'"
        >
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span class="h-[7px] w-[7px] rounded-full bg-sky-500" aria-hidden="true"></span>
              <span class="text-sm font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">{{ t('modelPlaza.modalities.video') }}</span>
              <span class="text-xs font-semibold tabular-nums text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">{{ videoModelsCount }}</span>
            </div>
            <p class="mt-0.5 truncate text-xs text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ videoCatalogSummary }}
            </p>
          </div>
          <span class="shrink-0 text-xs font-semibold text-[color:var(--v6-brand,#3730A3)] transition group-hover:translate-x-0.5 dark:text-[color:var(--v6-price-col,#C7D2FE)]">
            →
          </span>
        </button>
      </div>

      <!-- 1-Line Horizontal Jump-to-Group TOC Rail with Fade Masks & Scroll Chevrons -->
      <div v-if="showTocRail" class="relative flex items-center">
        <div
          v-show="tocCanScrollLeft"
          class="pointer-events-none absolute inset-y-0 left-0 z-10 w-10 bg-gradient-to-r from-[var(--v6-canvas,#EEF0F6)] to-transparent dark:from-[var(--v6-canvas,#161824)]"
          aria-hidden="true"
        ></div>
        <button
          v-show="tocCanScrollLeft"
          type="button"
          data-testid="plaza-toc-scroll-left"
          class="absolute left-0 z-20 inline-flex h-6 w-6 items-center justify-center rounded-full border border-[rgba(15,23,42,0.10)] bg-white/95 text-[color:var(--v6-ink-2,#334155)] shadow-sm transition hover:text-[color:var(--v6-ink,#0F172A)] dark:border-white/15 dark:bg-[#1E2233] dark:text-[#E2E8F4] dark:hover:text-white"
          aria-label="Scroll left"
          @click="scrollToc(-220)"
        >
          <Icon name="chevronLeft" size="xs" />
        </button>

        <nav
          ref="tocRef"
          class="scrollbar-hide flex w-full items-center gap-1.5 overflow-x-auto pb-0.5"
          aria-label="Groups"
          data-testid="plaza-toc-rail"
          @scroll="updateTocScrollState"
        >
          <button
            v-for="g in filteredGroups"
            :key="`toc-${g.id}`"
            type="button"
            class="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-[rgba(15,23,42,0.08)] bg-white/65 px-2.5 py-1 text-[11px] font-medium text-[color:var(--v6-ink-2,#334155)] transition hover:bg-white hover:text-[color:var(--v6-ink,#0F172A)] dark:border-white/10 dark:bg-white/[0.07] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:hover:bg-white/[0.14]"
            @click="jumpToGroup(g.id)"
          >
            <span class="max-w-[10rem] truncate">{{ g.name }}</span>
            <span class="tabular-nums opacity-70">{{ g.models.length }}</span>
          </button>
          <button
            v-if="showVideoSection && videoCatalog"
            type="button"
            data-testid="plaza-toc-video"
            class="inline-flex shrink-0 items-center gap-1 rounded-full bg-[var(--v6-dur-bg,rgba(14,165,233,0.11))] px-2.5 py-1 text-[11px] font-semibold text-[color:var(--v6-dur-fg,#0369A1)] transition hover:opacity-85 dark:text-[color:var(--v6-dur-fg,#7DD3FC)]"
            @click="jumpToVideo"
          >
            <Icon name="play" size="xs" class="h-3 w-3" />
            {{ t('modelPlaza.controls.videoJump', { count: videoModelsCount }) }}
          </button>
        </nav>

        <div
          v-show="tocCanScrollRight"
          class="pointer-events-none absolute inset-y-0 right-0 z-10 w-10 bg-gradient-to-l from-[var(--v6-canvas,#EEF0F6)] to-transparent dark:from-[var(--v6-canvas,#161824)]"
          aria-hidden="true"
        ></div>
        <button
          v-show="tocCanScrollRight"
          type="button"
          data-testid="plaza-toc-scroll-right"
          class="absolute right-0 z-20 inline-flex h-6 w-6 items-center justify-center rounded-full border border-[rgba(15,23,42,0.10)] bg-white/95 text-[color:var(--v6-ink-2,#334155)] shadow-sm transition hover:text-[color:var(--v6-ink,#0F172A)] dark:border-white/15 dark:bg-[#1E2233] dark:text-[#E2E8F4] dark:hover:text-white"
          aria-label="Scroll right"
          @click="scrollToc(220)"
        >
          <Icon name="chevronRight" size="xs" />
        </button>
      </div>

      <!-- LLM Groups Section -->
      <div v-if="showLlmSection" class="space-y-3">
        <div v-if="filteredGroups.length > 0" class="space-y-3">
          <PlazaGroupSection
            v-for="g in filteredGroups"
            :key="g.id"
            :group="g"
            :price-display="effectivePriceDisplay"
            :expanded="isGroupExpanded(g.id)"
            @update:expanded="setGroupExpanded(g.id, $event)"
          />
        </div>
        <div
          v-else-if="!showVideoSection"
          class="v6-pearl-panel rounded-[20px] border border-dashed border-[rgba(15,23,42,0.14)] px-5 py-10 text-center text-sm text-[color:var(--v6-ink-3,#5B687E)] dark:border-white/15 dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
        >
          {{ searchActive ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}
        </div>
      </div>

      <!-- Video Generation Section -->
      <div
        v-if="showVideoSection && videoCatalog"
        id="plaza-video-anchor"
        class="scroll-mt-36"
        :class="{ 'border-t border-[rgba(15,23,42,0.08)] pt-5 dark:border-white/10': showLlmSection && filteredGroups.length > 0 }"
      >
        <PlazaVideoSection
          :catalog="videoCatalog"
          :price-display="effectivePriceDisplay"
          :external-search="searchQuery"
          @select="selectedVideoModel = $event"
        />
      </div>

      <PlazaVideoModelModal
        v-if="hasVideoCatalog"
        :model="selectedVideoModel"
        :display-title="selectedVideoDisplayTitle"
        :price-display="effectivePriceDisplay"
        @close="selectedVideoModel = null"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, nextTick, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { routeLocationKey } from 'vue-router'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import PlazaFilterBar from './PlazaFilterBar.vue'
import PlazaGroupSection from './PlazaGroupSection.vue'
import PlazaVideoSection from './PlazaVideoSection.vue'
import PlazaVideoModelModal from './PlazaVideoModelModal.vue'
import type { ModelPlazaGroup, ModelPlazaResponse, VideoPlazaModel } from '@/api/modelPlaza'
import { useAuthStore } from '@/stores/auth'
import { hasPlazaCurrencyRates, type PlazaCurrency, type PlazaPriceDisplay } from '@/utils/plazaCurrency'
import { buildVideoDisplayTitleMap } from '@/utils/videoImport'

type ModalityTab = 'all' | 'llm' | 'video'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  embedded?: boolean
}>()

const { t } = useI18n()
const authStore = useAuthStore()
const route = inject(routeLocationKey, null)
const isAuthenticated = computed(() => authStore.isAuthenticated)

const basePriceDisplay = computed<PlazaPriceDisplay | undefined>(() => {
  const usdToCny = props.response?.usd_to_cny_rate
  const settings = props.response?.currency
  if (!hasPlazaCurrencyRates(usdToCny, settings)) return undefined
  return { usdToCny: usdToCny!, settings: settings! }
})

const visitorCurrency = ref<PlazaCurrency | null>(null)
const activeCustomerCurrency = computed<PlazaCurrency>(
  () => visitorCurrency.value ?? basePriceDisplay.value?.settings.customer_currency ?? 'USD'
)

// Respects site defaults until visitor toggles USD <-> CNY, which converts LLM + Video + Modal uniformly.
const effectivePriceDisplay = computed<PlazaPriceDisplay | undefined>(() => {
  const base = basePriceDisplay.value
  if (!base) return undefined
  if (!visitorCurrency.value || visitorCurrency.value === base.settings.customer_currency) {
    return base
  }
  return {
    usdToCny: base.usdToCny,
    settings: {
      ...base.settings,
      customer_currency: visitorCurrency.value
    }
  }
})

const exchangeRateLabel = computed(() =>
  effectivePriceDisplay.value?.usdToCny.toLocaleString('en-US', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 6
  })
)

const videoCatalog = computed(() => props.response?.video_catalog ?? null)
const videoModelsCount = computed(() => videoCatalog.value?.models?.length ?? 0)
const videoCatalogSummary = computed(() => {
  const models = videoCatalog.value?.models ?? []
  const families = [...new Set(models.map((m) => m.family).filter(Boolean))]
  return families.length > 0 ? families.slice(0, 4).join(' · ') : videoCatalog.value?.group_name || ''
})
const hasVideoCatalog = computed(() => videoModelsCount.value > 0)
const videoDisplayTitleMap = computed(() => buildVideoDisplayTitleMap(videoCatalog.value?.models ?? []))
const selectedVideoDisplayTitle = computed(() =>
  selectedVideoModel.value ? videoDisplayTitleMap.value.get(selectedVideoModel.value.id) : undefined
)
const llmModelsCount = computed(() =>
  (props.response?.groups ?? []).reduce((sum, g) => sum + g.models.length, 0)
)

const initialTabFromRoute = (): ModalityTab => {
  const tab = route?.query?.tab
  if (tab === 'video' || tab === 'llm' || tab === 'all') return tab
  return 'all'
}

const activeModality = ref<ModalityTab>(initialTabFromRoute())
const selectedVideoModel = ref<VideoPlazaModel | null>(null)

watch(
  () => route?.query?.tab,
  (tab) => {
    if (tab === 'video' || tab === 'llm' || tab === 'all') {
      activeModality.value = tab
    }
  }
)

watch(hasVideoCatalog, (hasVideo) => {
  if (!hasVideo && activeModality.value === 'video') {
    activeModality.value = 'all'
  }
})

const modalityTabs = computed(() => [
  { id: 'all' as const, label: t('modelPlaza.modalities.all'), count: llmModelsCount.value + videoModelsCount.value },
  { id: 'llm' as const, label: t('modelPlaza.modalities.llm'), count: llmModelsCount.value },
  { id: 'video' as const, label: t('modelPlaza.modalities.video'), count: videoModelsCount.value }
])

const showLlmSection = computed(() => !hasVideoCatalog.value || activeModality.value !== 'video')
const showVideoSection = computed(() => hasVideoCatalog.value && activeModality.value !== 'llm')

const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const selectedRate = ref<number | 'all'>('all')
const searchQuery = ref('')

const searchActive = computed(() => searchQuery.value.trim() !== '')
const filterNarrowed = computed(
  () => searchActive.value || selectedPlatform.value !== 'all' || selectedGroupId.value !== 'all' || selectedRate.value !== 'all'
)

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

function effectiveRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? g.rate_multiplier
}

const platforms = computed(() =>
  [...new Set((props.response?.groups ?? []).map((g) => g.platform).filter(Boolean))].sort()
)

const groupOptions = computed(() =>
  (props.response?.groups ?? []).map((g) => ({
    id: g.id,
    name: g.name,
    platform: g.platform,
    rate: effectiveRate(g)
  }))
)

const rates = computed(() =>
  [...new Set((props.response?.groups ?? []).map(effectiveRate))].sort((a, b) => a - b)
)

watch(rates, (list) => {
  if (selectedRate.value !== 'all' && !list.includes(selectedRate.value)) {
    selectedRate.value = 'all'
  }
})

const filteredGroups = computed(() => {
  let groups = props.response?.groups ?? []
  if (selectedPlatform.value !== 'all') {
    groups = groups.filter((g) => g.platform === selectedPlatform.value)
  }
  if (selectedGroupId.value !== 'all') {
    groups = groups.filter((g) => g.id === selectedGroupId.value)
  }
  if (selectedRate.value !== 'all') {
    groups = groups.filter((g) => effectiveRate(g) === selectedRate.value)
  }
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    groups = groups
      .map((g) => ({ ...g, models: g.models.filter((m) => m.name.toLowerCase().includes(q)) }))
      .filter((g) => g.models.length > 0)
  }
  return [...groups].sort(
    (a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name)
  )
})

// Smart auto-expand: skip empty-price groups (e.g. muse) and open first 2 priced groups by default.
const expandedOverrides = ref<Record<number, boolean>>({})

function groupHasPricing(g: ModelPlazaGroup): boolean {
  return g.models.some((m) => {
    const p = m.pricing
    if (!p) return false
    return (
      (p.input_price != null && p.input_price > 0) ||
      (p.output_price != null && p.output_price > 0) ||
      (p.per_request_price != null && p.per_request_price > 0) ||
      (p.cache_read_price != null && p.cache_read_price > 0) ||
      (p.cache_write_price != null && p.cache_write_price > 0) ||
      (p.intervals?.some((iv) =>
        (iv.input_price != null && iv.input_price > 0) ||
        (iv.output_price != null && iv.output_price > 0) ||
        (iv.per_request_price != null && iv.per_request_price > 0)
      ) ?? false)
    )
  })
}

const defaultExpandedIds = computed<Set<number>>(() => {
  const groups = filteredGroups.value
  const priced = groups.filter(groupHasPricing).slice(0, 2).map((g) => g.id)
  if (priced.length >= 2) return new Set(priced)
  const chosen = new Set(priced)
  for (const g of groups) {
    if (chosen.size >= 2) break
    chosen.add(g.id)
  }
  return chosen
})

function isGroupExpanded(id: number): boolean {
  if (filterNarrowed.value) {
    return expandedOverrides.value[id] ?? true
  }
  if (Object.prototype.hasOwnProperty.call(expandedOverrides.value, id)) {
    return expandedOverrides.value[id]
  }
  return defaultExpandedIds.value.has(id)
}

function setGroupExpanded(id: number, value: boolean) {
  expandedOverrides.value = { ...expandedOverrides.value, [id]: value }
}

const allGroupsExpanded = computed(
  () => filteredGroups.value.length > 0 && filteredGroups.value.every((g) => isGroupExpanded(g.id))
)

function toggleExpandAll() {
  const next = !allGroupsExpanded.value
  const map: Record<number, boolean> = {}
  for (const g of filteredGroups.value) {
    map[g.id] = next
  }
  expandedOverrides.value = map
}

watch(filterNarrowed, () => {
  expandedOverrides.value = {}
})

const showTocRail = computed(
  () => showLlmSection.value && (filteredGroups.value.length > 2 || (showVideoSection.value && videoModelsCount.value > 0))
)

const tocRef = ref<HTMLElement | null>(null)
const tocCanScrollLeft = ref(false)
const tocCanScrollRight = ref(false)
let tocObserver: ResizeObserver | undefined

function updateTocScrollState() {
  const el = tocRef.value
  if (!el) {
    tocCanScrollLeft.value = false
    tocCanScrollRight.value = false
    return
  }
  tocCanScrollLeft.value = el.scrollLeft > 4
  tocCanScrollRight.value = el.scrollLeft + el.clientWidth < el.scrollWidth - 4
}

function scrollToc(delta: number) {
  tocRef.value?.scrollBy({ left: delta, behavior: 'smooth' })
}

watch([showTocRail, () => filteredGroups.value.length, videoModelsCount], () => {
  void nextTick(updateTocScrollState)
})

watch(
  tocRef,
  (el) => {
    tocObserver?.disconnect()
    tocObserver = undefined
    void nextTick(() => {
      updateTocScrollState()
      if (el && typeof ResizeObserver !== 'undefined') {
        tocObserver = new ResizeObserver(updateTocScrollState)
        tocObserver.observe(el)
      }
    })
  },
  { immediate: true }
)

onUnmounted(() => {
  tocObserver?.disconnect()
})

async function jumpToGroup(id: number) {
  setGroupExpanded(id, true)
  await nextTick()
  document.getElementById(`plaza-group-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

function jumpToVideo() {
  document.getElementById('plaza-video-anchor')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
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

.v6-search-ctrl {
  border-radius: 12px;
  border: 1px solid rgba(15, 23, 42, 0.10);
  background: rgba(255, 255, 255, 0.78);
  font-size: 12px;
  color: var(--v6-ink, #0f172a);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.96);
  outline: none;
  transition: border-color 0.16s ease, box-shadow 0.16s ease, background-color 0.16s ease;
}

.v6-search-ctrl::placeholder {
  color: var(--v6-ink-3, #5b687e);
}

.v6-search-ctrl:focus {
  background: rgba(255, 255, 255, 0.96);
  border-color: rgba(99, 102, 241, 0.55);
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.14);
}

.plaza-description {
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-1.5 mt-2 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-1 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-1 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-1 list-decimal pl-5;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1 py-0.5 font-mono text-[11px] dark:bg-dark-800;
}
</style>

<style>
.dark .v6-plaza-content .v6-pearl-panel {
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.115) 0%, rgba(255, 255, 255, 0.065) 58%, rgba(255, 255, 255, 0.085) 100%));
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.22),
    0 0 0 1px rgba(255, 255, 255, 0.08),
    0 18px 42px -18px rgba(0, 0, 0, 0.54);
}

.dark .v6-plaza-content .v6-seg-track {
  background: rgba(255, 255, 255, 0.085);
  border-color: rgba(255, 255, 255, 0.13);
}

.dark .v6-plaza-content .v6-seg-btn {
  color: #e2e8f4;
}

.dark .v6-plaza-content .v6-seg-btn.is-active {
  background: rgba(255, 255, 255, 0.16);
  color: #ffffff;
  box-shadow: 0 8px 20px -8px rgba(0, 0, 0, 0.45), inset 0 1px 0 rgba(255, 255, 255, 0.28);
}

.dark .v6-plaza-content .v6-search-ctrl {
  border-color: rgba(255, 255, 255, 0.15);
  background: rgba(255, 255, 255, 0.085);
  color: #ffffff;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22);
}

.dark .v6-plaza-content .v6-search-ctrl::placeholder {
  color: #a8b6cc;
}
</style>
