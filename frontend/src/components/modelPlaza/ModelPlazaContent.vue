<template>
  <div class="space-y-3">
    <!-- Compact Single-Row Header: Title left | Currency Toggle + Rate Pill right -->
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="flex min-w-0 flex-wrap items-baseline gap-2.5">
        <h1 v-if="!embedded" class="truncate text-xl font-bold tracking-[-0.025em] text-gray-900 dark:text-white sm:text-2xl">
          {{ t('modelPlaza.title') }}
        </h1>
        <p v-if="!embedded" class="hidden truncate text-xs text-gray-500 dark:text-dark-400 md:block">
          {{ t('modelPlaza.description') }}
        </p>
        <span
          v-if="!isAuthenticated"
          class="inline-flex items-center gap-1 rounded-full bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-300"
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
            class="inline-flex items-center rounded-xl border border-gray-900/[0.08] bg-white/80 p-0.5 text-[11px] font-semibold dark:border-white/10 dark:bg-dark-900/70"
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
              class="rounded-lg px-2.5 py-1 transition"
              :class="
                activeCustomerCurrency === curr
                  ? 'bg-primary-600 text-white shadow-sm'
                  : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
              "
              @click="visitorCurrency = curr"
            >
              {{ curr }}
            </button>
          </div>
          <span
            class="inline-flex items-center gap-1 rounded-full border border-gray-900/[0.08] bg-white/75 px-2.5 py-1 text-[11px] font-medium tabular-nums text-gray-600 dark:border-white/10 dark:bg-dark-900/60 dark:text-dark-300"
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
          class="inline-flex items-center gap-1 rounded-full border border-gray-900/[0.08] bg-white/75 px-2.5 py-1 text-[11px] text-gray-500 dark:border-white/10 dark:bg-dark-900/60 dark:text-dark-400"
        >
          {{ t('modelPlaza.currency.unavailable') }}
        </span>
      </div>
    </div>

    <!-- Compact Admin Price Description (Markdown) -->
    <div
      v-if="descriptionHtml"
      class="plaza-description glass-card rounded-2xl px-4 py-2.5 text-xs leading-relaxed"
      v-html="descriptionHtml"
    ></div>

    <!-- Loading / Error -->
    <div v-if="loading" class="flex min-h-[240px] items-center justify-center">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
    </div>
    <div
      v-else-if="error"
      class="rounded-2xl border border-red-200 bg-red-50 px-5 py-8 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>
    <template v-else>
      <!-- Sticky Compact Control Bar (~52px) -->
      <div
        class="glass-card sticky z-20 flex flex-wrap items-center gap-2 rounded-2xl p-2"
        :class="embedded ? 'top-16' : 'top-14'"
        data-testid="plaza-sticky-toolbar"
      >
        <!-- Modality Switcher -->
        <div
          v-if="hasVideoCatalog"
          class="inline-flex shrink-0 items-center gap-0.5 rounded-xl bg-gray-900/[0.05] p-0.5 dark:bg-white/[0.06]"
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
            class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition"
            :class="
              activeModality === tab.id
                ? 'bg-primary-600 text-white shadow-sm'
                : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
            "
            @click="activeModality = tab.id"
          >
            <span>{{ tab.label }}</span>
            <span
              class="rounded-full px-1.5 text-[10px] tabular-nums"
              :class="activeModality === tab.id ? 'bg-white/20 text-white' : 'bg-gray-900/[0.06] text-gray-500 dark:bg-white/[0.08] dark:text-dark-300'"
            >
              {{ tab.count }}
            </span>
          </button>
        </div>

        <!-- Single Unified Search Input (filters LLM + Video) -->
        <div class="relative min-w-[11rem] flex-1">
          <Icon
            name="search"
            size="sm"
            class="pointer-events-none absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-gray-400 dark:text-dark-500"
          />
          <input
            v-model="searchQuery"
            type="text"
            data-testid="plaza-unified-search"
            :placeholder="hasVideoCatalog ? t('modelPlaza.controls.searchAllPlaceholder') : t('modelPlaza.filters.searchPlaceholder')"
            class="input h-9 w-full rounded-xl py-1 pl-8 pr-8 text-xs"
          />
          <button
            v-if="searchQuery"
            type="button"
            class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-700 dark:hover:text-white"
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

        <!-- Expand / Collapse All -->
        <button
          v-if="showLlmSection && filteredGroups.length > 1"
          type="button"
          data-testid="plaza-toggle-all"
          class="inline-flex h-9 shrink-0 items-center gap-1 rounded-xl border border-gray-900/[0.08] bg-white/75 px-2.5 text-xs font-medium text-gray-700 transition hover:bg-white dark:border-white/10 dark:bg-dark-900/60 dark:text-dark-200 dark:hover:bg-dark-800"
          @click="toggleExpandAll"
        >
          {{ allGroupsExpanded ? t('modelPlaza.controls.collapseAll') : t('modelPlaza.controls.expandAll') }}
        </button>
      </div>

      <!-- 1-Line Horizontal Jump-to-Group TOC Rail with Fade Masks & Scroll Chevrons -->
      <div v-if="showTocRail" class="relative flex items-center">
        <div
          v-show="tocCanScrollLeft"
          class="pointer-events-none absolute inset-y-0 left-0 z-10 w-10 bg-gradient-to-r from-[#f2f5fb] to-transparent dark:from-[#070b14]"
          aria-hidden="true"
        ></div>
        <button
          v-show="tocCanScrollLeft"
          type="button"
          data-testid="plaza-toc-scroll-left"
          class="absolute left-0 z-20 inline-flex h-6 w-6 items-center justify-center rounded-full border border-gray-900/10 bg-white/95 text-gray-600 shadow-sm transition hover:text-gray-900 dark:border-white/15 dark:bg-dark-800/95 dark:text-dark-200 dark:hover:text-white"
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
            class="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-gray-900/[0.08] bg-white/70 px-2.5 py-1 text-[11px] font-medium text-gray-700 transition hover:border-primary-400 hover:text-primary-700 dark:border-white/10 dark:bg-dark-900/55 dark:text-dark-200 dark:hover:border-primary-400/50 dark:hover:text-primary-300"
            @click="jumpToGroup(g.id)"
          >
            <span class="max-w-[10rem] truncate">{{ g.name }}</span>
            <span class="tabular-nums text-gray-400 dark:text-dark-500">{{ g.models.length }}</span>
          </button>
          <button
            v-if="showVideoSection && videoCatalog"
            type="button"
            data-testid="plaza-toc-video"
            class="inline-flex shrink-0 items-center gap-1 rounded-full border border-sky-200/80 bg-sky-50/90 px-2.5 py-1 text-[11px] font-semibold text-sky-700 transition hover:bg-sky-100 dark:border-sky-500/30 dark:bg-sky-500/15 dark:text-sky-300"
            @click="jumpToVideo"
          >
            <Icon name="play" size="xs" class="h-3 w-3" />
            {{ t('modelPlaza.controls.videoJump', { count: videoModelsCount }) }}
          </button>
        </nav>

        <div
          v-show="tocCanScrollRight"
          class="pointer-events-none absolute inset-y-0 right-0 z-10 w-10 bg-gradient-to-l from-[#f2f5fb] to-transparent dark:from-[#070b14]"
          aria-hidden="true"
        ></div>
        <button
          v-show="tocCanScrollRight"
          type="button"
          data-testid="plaza-toc-scroll-right"
          class="absolute right-0 z-20 inline-flex h-6 w-6 items-center justify-center rounded-full border border-gray-900/10 bg-white/95 text-gray-600 shadow-sm transition hover:text-gray-900 dark:border-white/15 dark:bg-dark-800/95 dark:text-dark-200 dark:hover:text-white"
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
          class="card rounded-2xl border-dashed px-5 py-10 text-center text-sm text-gray-500 dark:text-dark-400"
        >
          {{ searchActive ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}
        </div>
      </div>

      <!-- Video Generation Section -->
      <div
        v-if="showVideoSection && videoCatalog"
        id="plaza-video-anchor"
        class="scroll-mt-36"
        :class="{ 'border-t border-gray-900/[0.08] pt-5 dark:border-white/10': showLlmSection && filteredGroups.length > 0 }"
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
