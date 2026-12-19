<template>
  <section class="space-y-3" data-testid="plaza-video-section">
    <!-- Compact Header + Single-Row Controls -->
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <h2 class="text-base font-semibold tracking-[-0.015em] text-gray-900 dark:text-white">
          {{ t('modelPlaza.video.sectionTitle') }}
        </h2>
        <span
          class="inline-flex items-center rounded-full border border-sky-200/80 bg-sky-50/90 px-2 py-0.5 text-[11px] font-medium text-sky-700 dark:border-sky-500/30 dark:bg-sky-500/15 dark:text-sky-300"
        >
          {{ catalog.group_name }}
        </span>
        <span
          v-if="catalog.is_exclusive"
          class="inline-flex items-center gap-1 rounded-full bg-purple-500/10 px-2 py-0.5 text-[11px] font-medium text-purple-700 dark:text-purple-300"
        >
          <Icon name="shield" size="xs" class="h-3 w-3" />
          {{ t('modelPlaza.badges.exclusive') }}
        </span>
        <span class="text-xs tabular-nums text-gray-500 dark:text-dark-400">
          {{ t('modelPlaza.video.modelCount', { count: filteredModels.length }) }}
        </span>
      </div>

      <!-- View Switcher: Cards | Table -->
      <div
        class="inline-flex items-center rounded-xl border border-slate-300/85 bg-white/90 p-0.5 shadow-sm dark:border-white/20 dark:bg-dark-900/70"
        role="group"
      >
        <button
          type="button"
          data-testid="video-view-cards"
          :aria-pressed="viewMode === 'cards'"
          class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
          :class="viewMode === 'cards' ? 'bg-primary-600 text-white shadow-sm' : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'"
          @click="viewMode = 'cards'"
        >
          {{ t('modelPlaza.controls.viewCards') }}
        </button>
        <button
          type="button"
          data-testid="video-view-table"
          :aria-pressed="viewMode === 'table'"
          class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
          :class="viewMode === 'table' ? 'bg-primary-600 text-white shadow-sm' : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'"
          @click="viewMode = 'table'"
        >
          {{ t('modelPlaza.controls.viewTable') }}
        </button>
      </div>
    </div>

    <!-- Single-Row Filter Strip -->
    <div class="glass-card flex flex-wrap items-center gap-2 rounded-2xl p-2.5">
      <div v-if="!hasExternalSearch" class="relative min-w-[12rem] flex-1">
        <Icon
          name="search"
          size="sm"
          class="pointer-events-none absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-gray-400 dark:text-dark-500"
        />
        <input
          v-model="localSearchQuery"
          type="text"
          data-testid="video-search-input"
          :placeholder="t('modelPlaza.video.searchPlaceholder')"
          class="input h-9 w-full rounded-xl py-1 pl-8 pr-8 text-xs"
        />
        <button
          v-if="localSearchQuery"
          type="button"
          class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-white"
          @click="localSearchQuery = ''"
        >
          <Icon name="x" size="xs" class="h-3.5 w-3.5" />
        </button>
      </div>

      <select
        v-if="families.length > 1"
        v-model="selectedFamily"
        :aria-label="t('modelPlaza.video.familyLabel')"
        class="input h-9 w-auto min-w-[8rem] rounded-xl py-1 pl-3 pr-8 text-xs font-medium"
      >
        <option value="">{{ t('modelPlaza.controls.allFamilies') }}</option>
        <option v-for="fam in families" :key="fam.name" :value="fam.name">
          {{ fam.name }} ({{ fam.count }})
        </option>
      </select>

      <select
        v-model="selectedMode"
        :aria-label="t('modelPlaza.video.capabilityLabel')"
        class="input h-9 w-auto min-w-[7.5rem] rounded-xl py-1 pl-3 pr-8 text-xs font-medium"
      >
        <option value="">{{ t('modelPlaza.controls.allCapabilities') }}</option>
        <option v-for="cap in availableCapabilities" :key="cap" :value="cap">
          {{ capabilityShortLabel(cap) }}
        </option>
      </select>

      <div
        class="inline-flex items-center gap-0.5 rounded-xl bg-gray-900/[0.05] p-0.5 dark:bg-white/[0.06]"
        role="group"
        :aria-label="t('modelPlaza.video.billingLabel')"
      >
        <button
          v-for="opt in billingOptions"
          :key="opt.value || 'all'"
          type="button"
          :data-testid="`video-billing-${opt.value || 'all'}`"
          class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
          :class="
            selectedBilling === opt.value
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
              : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
          "
          @click="selectedBilling = opt.value"
        >
          {{ opt.label }}
        </button>
      </div>
    </div>

    <!-- Compact Table View (side-by-side comparison across 80+ models) -->
    <div
      v-if="filteredModels.length > 0 && viewMode === 'table'"
      class="card max-h-[70vh] overflow-auto rounded-2xl"
      data-testid="plaza-video-table"
    >
      <table class="w-full min-w-[760px] table-auto border-collapse text-xs tabular-nums">
        <thead class="sticky top-0 z-10 border-b border-slate-200 bg-[#f7f9fd] text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:border-white/15 dark:bg-[#0e1526] dark:text-dark-400">
          <tr>
            <th class="py-2.5 pl-4 pr-3 text-left">{{ t('modelPlaza.video.table.model') }}</th>
            <th class="px-3 py-2.5 text-left">{{ t('modelPlaza.video.table.family') }}</th>
            <th class="px-3 py-2.5 text-left">{{ t('modelPlaza.video.table.modes') }}</th>
            <th class="px-3 py-2.5 text-left">{{ t('modelPlaza.video.table.unit') }}</th>
            <th class="px-3 py-2.5 text-left">{{ t('modelPlaza.video.table.resolutions') }}</th>
            <th class="px-3 py-2.5 text-right">{{ t('modelPlaza.video.table.starting') }}</th>
            <th class="py-2.5 pl-3 pr-4 text-right">{{ t('modelPlaza.video.table.action') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-200/80 dark:divide-white/10">
          <tr
            v-for="model in filteredModels"
            :key="model.id"
            :data-testid="`video-model-row-${model.id}`"
            class="cursor-pointer transition-colors hover:bg-gray-900/[0.025] dark:hover:bg-white/[0.04]"
            @click="emit('select', model)"
          >
            <td class="py-2.5 pl-4 pr-3">
              <div class="font-semibold text-gray-900 dark:text-white">{{ displayTitle(model) }}</div>
              <div class="mt-0.5 flex items-center gap-1">
                <code class="font-mono text-[11px] text-gray-500 dark:text-dark-400">{{ model.id }}</code>
                <button
                  type="button"
                  class="inline-flex h-5 w-5 items-center justify-center rounded transition hover:bg-gray-900/[0.06] dark:hover:bg-white/10"
                  :class="copiedId === model.id ? 'text-emerald-600 dark:text-emerald-400' : 'text-gray-400 hover:text-primary-600'"
                  :title="t('modelPlaza.video.copyId')"
                  :aria-label="t('modelPlaza.video.copyId')"
                  @click.stop="copyModelId(model.id)"
                >
                  <Icon :name="copiedId === model.id ? 'check' : 'copy'" size="xs" />
                </button>
              </div>
            </td>
            <td class="whitespace-nowrap px-3 py-2.5 text-gray-600 dark:text-dark-300">{{ model.family }}</td>
            <td class="px-3 py-2.5">
              <div class="flex flex-wrap gap-1">
                <span
                  v-for="cap in model.capabilities"
                  :key="cap"
                  class="rounded bg-primary-500/10 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-400/15 dark:text-primary-300"
                >
                  {{ capabilityShortLabel(cap) }}
                </span>
              </div>
            </td>
            <td class="whitespace-nowrap px-3 py-2.5">
              <span
                class="rounded-md px-1.5 py-0.5 text-[10px] font-medium"
                :class="
                  model.billing_unit === 'second'
                    ? 'bg-sky-500/10 text-sky-700 dark:text-sky-300'
                    : 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                "
              >
                {{ model.billing_unit === 'second' ? t('modelPlaza.video.unitSecond') : t('modelPlaza.video.unitGeneration') }}
              </span>
            </td>
            <td class="px-3 py-2.5 font-mono text-[11px] text-gray-600 dark:text-dark-300">
              {{ model.resolutions.join(' · ') }}
            </td>
            <td class="whitespace-nowrap px-3 py-2.5 text-right font-semibold text-gray-900 dark:text-white">
              <template v-if="startingFor(model)">
                {{ formatVideoAmount(startingFor(model)!.amount, priceDisplay) }}
                <span class="font-normal text-gray-500 dark:text-dark-400">/{{ unitSuffix(startingFor(model)!.unit) }}</span>
              </template>
              <span v-else class="font-medium text-amber-600 dark:text-amber-400">{{ t('modelPlaza.video.liveQuote') }}</span>
            </td>
            <td class="whitespace-nowrap py-2.5 pl-3 pr-4 text-right">
              <button
                type="button"
                class="inline-flex items-center gap-1 rounded-lg bg-primary-600/10 px-2.5 py-1 text-[11px] font-semibold text-primary-700 transition hover:bg-primary-600 hover:text-white dark:bg-primary-400/15 dark:text-primary-300 dark:hover:bg-primary-500 dark:hover:text-white"
                @click.stop="emit('select', model)"
              >
                {{ t('modelPlaza.video.estimateAndUse') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Cards Grid View -->
    <div
      v-else-if="filteredModels.length > 0"
      class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3"
      data-testid="plaza-video-grid"
    >
      <article
        v-for="model in filteredModels"
        :key="model.id"
        :data-testid="`video-model-card-${model.id}`"
        class="glass-card card-hover group flex cursor-pointer flex-col justify-between rounded-2xl border border-slate-300/90 p-4 transition-all duration-200 hover:-translate-y-0.5 hover:border-primary-500/70 dark:border-white/20 dark:hover:border-primary-400/60"
        @click="emit('select', model)"
      >
        <div class="space-y-2.5">
          <!-- Badges row -->
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="inline-flex items-center rounded-md bg-gray-900/[0.05] px-2 py-0.5 text-[11px] font-medium text-gray-700 dark:bg-white/[0.07] dark:text-dark-200">
              {{ model.family }}
            </span>
            <span
              class="inline-flex items-center rounded-md px-2 py-0.5 text-[11px] font-medium"
              :class="
                model.billing_unit === 'second'
                  ? 'bg-sky-500/10 text-sky-700 dark:text-sky-300'
                  : 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
              "
            >
              {{
                model.billing_unit === 'second'
                  ? t('modelPlaza.video.unitSecond')
                  : t('modelPlaza.video.unitGeneration')
              }}
            </span>
          </div>

          <!-- Cleaned Title & Copyable Exact ID -->
          <div>
            <h3 class="text-sm font-semibold leading-snug text-gray-900 dark:text-white">
              {{ displayTitle(model) }}
            </h3>
            <div class="mt-0.5 flex items-center gap-1">
              <code class="truncate font-mono text-[11px] text-gray-500 dark:text-dark-400">
                {{ model.id }}
              </code>
              <button
                type="button"
                class="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded transition hover:bg-gray-900/[0.06] dark:hover:bg-white/10"
                :class="copiedId === model.id ? 'text-emerald-600 dark:text-emerald-400' : 'text-gray-400 hover:text-primary-600'"
                :title="t('modelPlaza.video.copyId')"
                :aria-label="t('modelPlaza.video.copyId')"
                @click.stop="copyModelId(model.id)"
              >
                <Icon :name="copiedId === model.id ? 'check' : 'copy'" size="xs" />
              </button>
            </div>
          </div>

          <p
            v-if="model.description"
            class="line-clamp-2 text-xs leading-relaxed text-gray-500 dark:text-dark-400"
          >
            {{ model.description }}
          </p>

          <div class="flex flex-wrap gap-1">
            <span
              v-for="cap in model.capabilities"
              :key="cap"
              class="rounded bg-primary-500/10 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-400/15 dark:text-primary-300"
            >
              {{ capabilityShortLabel(cap) }}
            </span>
            <span
              v-for="res in model.resolutions"
              :key="res"
              class="rounded border border-slate-300/85 px-1.5 py-0.5 font-mono text-[10px] text-slate-700 dark:border-white/20 dark:text-dark-200"
            >
              {{ res }}
            </span>
          </div>
        </div>

        <div class="mt-3 flex items-end justify-between gap-2 border-t border-slate-200 pt-2.5 dark:border-white/15">
          <div class="min-w-0">
            <span class="block text-[10px] uppercase tracking-wider text-gray-400 dark:text-dark-500">
              {{ t('modelPlaza.video.startingFrom') }}
            </span>
            <div class="mt-0.5 font-semibold tabular-nums text-gray-900 dark:text-white">
              <template v-if="startingFor(model)">
                <span class="text-base">{{ formatVideoAmount(startingFor(model)!.amount, priceDisplay) }}</span>
                <span class="ml-0.5 text-xs font-normal text-gray-500 dark:text-dark-400">
                  / {{ unitSuffix(startingFor(model)!.unit) }}
                </span>
              </template>
              <span v-else class="text-sm font-medium text-amber-600 dark:text-amber-400">
                {{ t('modelPlaza.video.liveQuote') }}
              </span>
            </div>
          </div>

          <button
            type="button"
            class="inline-flex shrink-0 items-center gap-1 rounded-xl bg-primary-600/10 px-2.5 py-1.5 text-xs font-semibold text-primary-700 transition group-hover:bg-primary-600 group-hover:text-white dark:bg-primary-400/15 dark:text-primary-300 dark:group-hover:bg-primary-500 dark:group-hover:text-white"
            @click.stop="emit('select', model)"
          >
            <Icon name="play" size="xs" />
            {{ t('modelPlaza.video.estimateAndUse') }}
          </button>
        </div>
      </article>
    </div>

    <div
      v-else
      class="card rounded-2xl border-dashed px-5 py-10 text-center text-sm text-gray-500 dark:text-dark-400"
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
  props.catalog.models.filter((m) =>
    matchesVideoFilter(m, {
      family: selectedFamily.value,
      mode: selectedMode.value,
      billingUnit: selectedBilling.value,
      query: effectiveSearch.value
    })
  )
)

function startingFor(model: VideoPlazaModel) {
  return getVideoStartingPrice(model)
}

function unitSuffix(unit: VideoPlazaBillingUnit): string {
  return unit === 'second'
    ? t('modelPlaza.video.unitSuffixSecond')
    : t('modelPlaza.video.unitSuffixGeneration')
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
