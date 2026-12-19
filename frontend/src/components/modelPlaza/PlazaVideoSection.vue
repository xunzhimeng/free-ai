<template>
  <section class="space-y-4" data-testid="plaza-video-section">
    <!-- Section Header -->
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('modelPlaza.video.sectionTitle') }}
          </h2>
          <span
            class="inline-flex items-center rounded-full border border-primary-200/70 bg-primary-50/80 px-2.5 py-0.5 text-xs font-medium text-primary-700 dark:border-primary-500/30 dark:bg-primary-500/15 dark:text-primary-300"
          >
            {{ catalog.group_name }}
          </span>
          <span
            v-if="catalog.is_exclusive"
            class="inline-flex items-center gap-1 rounded-full bg-purple-50/90 px-2.5 py-0.5 text-xs font-medium text-purple-700 dark:bg-purple-900/30 dark:text-purple-300"
          >
            <Icon name="shield" size="xs" class="h-3 w-3" />
            {{ t('modelPlaza.badges.exclusive') }}
          </span>
        </div>
        <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
          {{ catalog.group_description || t('modelPlaza.video.sectionSubtitle') }}
        </p>
      </div>
      <span class="text-xs font-medium tabular-nums text-gray-500 dark:text-dark-400">
        {{ t('modelPlaza.video.modelCount', { count: filteredModels.length }) }}
      </span>
    </div>

    <!-- Glass Filter Toolbar -->
    <div
      class="glass-card space-y-3 rounded-2xl p-4"
    >
      <!-- Search + Billing Unit Toggle -->
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="relative w-full sm:w-80">
          <Icon
            name="search"
            size="sm"
            class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 dark:text-dark-500"
          />
          <input
            v-model="searchQuery"
            type="text"
            data-testid="video-search-input"
            :placeholder="t('modelPlaza.video.searchPlaceholder')"
            class="input rounded-xl py-1.5 pl-9 pr-9"
          />
          <button
            v-if="searchQuery"
            type="button"
            class="absolute right-2.5 top-1/2 -translate-y-1/2 text-gray-400 transition-colors hover:text-gray-600 dark:text-dark-500 dark:hover:text-gray-300"
            @click="searchQuery = ''"
          >
            <Icon name="x" size="xs" class="h-3.5 w-3.5" />
          </button>
        </div>

        <div
          class="inline-flex items-center gap-1 rounded-xl border border-gray-200/70 bg-gray-100/75 p-1 dark:border-white/10 dark:bg-dark-900/60"
          role="group"
          :aria-label="t('modelPlaza.video.billingLabel')"
        >
          <button
            v-for="opt in billingOptions"
            :key="opt.value || 'all'"
            type="button"
            :data-testid="`video-billing-${opt.value || 'all'}`"
            class="rounded-lg px-3 py-1 text-xs font-medium transition"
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

      <!-- Family Filter Pills -->
      <div v-if="families.length > 1" class="flex items-start gap-2">
        <span
          class="min-w-[3.5rem] shrink-0 whitespace-nowrap pt-1.5 text-xs font-semibold uppercase tracking-wider text-gray-400 dark:text-dark-500"
        >
          {{ t('modelPlaza.video.familyLabel') }}
        </span>
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
            :class="pillClass(selectedFamily === '')"
            @click="selectedFamily = ''"
          >
            {{ t('modelPlaza.video.all') }}
          </button>
          <button
            v-for="fam in families"
            :key="fam.name"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium transition"
            :class="pillClass(selectedFamily === fam.name)"
            @click="selectedFamily = fam.name"
          >
            <span>{{ fam.name }}</span>
            <span class="tabular-nums opacity-70">{{ fam.count }}</span>
          </button>
        </div>
      </div>

      <!-- Capability Filter Pills -->
      <div class="flex items-start gap-2">
        <span
          class="min-w-[3.5rem] shrink-0 whitespace-nowrap pt-1.5 text-xs font-semibold uppercase tracking-wider text-gray-400 dark:text-dark-500"
        >
          {{ t('modelPlaza.video.capabilityLabel') }}
        </span>
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
            :class="pillClass(selectedMode === '')"
            @click="selectedMode = ''"
          >
            {{ t('modelPlaza.video.all') }}
          </button>
          <button
            v-for="cap in availableCapabilities"
            :key="cap"
            type="button"
            :data-testid="`video-cap-${cap}`"
            class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
            :class="pillClass(selectedMode === cap)"
            @click="selectedMode = cap"
          >
            {{ capabilityShortLabel(cap) }}
          </button>
        </div>
      </div>
    </div>

    <!-- Model Cards Grid -->
    <div
      v-if="filteredModels.length > 0"
      class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3"
      data-testid="plaza-video-grid"
    >
      <article
        v-for="model in filteredModels"
        :key="model.id"
        :data-testid="`video-model-card-${model.id}`"
        class="glass-card card-hover group flex cursor-pointer flex-col justify-between rounded-2xl p-4 transition-all duration-200 hover:-translate-y-0.5 hover:border-primary-300/80 dark:hover:border-primary-500/40"
        @click="emit('select', model)"
      >
        <div class="space-y-3">
          <!-- Badges row -->
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span
              class="inline-flex items-center rounded-md bg-gray-100/90 px-2 py-0.5 text-[11px] font-medium text-gray-700 dark:bg-dark-700/80 dark:text-dark-200"
            >
              {{ model.family }}
            </span>
            <span
              class="inline-flex items-center rounded-md px-2 py-0.5 text-[11px] font-medium"
              :class="
                model.billing_unit === 'second'
                  ? 'bg-sky-50 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300'
                  : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
              "
            >
              {{
                model.billing_unit === 'second'
                  ? t('modelPlaza.video.unitSecond')
                  : t('modelPlaza.video.unitGeneration')
              }}
            </span>
          </div>

          <!-- Title & ID -->
          <div>
            <h3 class="text-sm font-semibold leading-snug text-gray-900 dark:text-white">
              {{ model.name }}
            </h3>
            <div class="mt-1 flex items-center gap-1.5">
              <code class="truncate font-mono text-[11px] text-gray-500 dark:text-dark-400">
                {{ model.id }}
              </code>
              <button
                type="button"
                class="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded text-gray-400 transition hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                :title="t('modelPlaza.video.copyId')"
                :aria-label="t('modelPlaza.video.copyId')"
                @click.stop="copyModelId(model.id)"
              >
                <Icon :name="copiedId === model.id ? 'check' : 'copy'" size="xs" />
              </button>
            </div>
          </div>

          <!-- Description -->
          <p
            v-if="model.description"
            class="line-clamp-2 text-xs leading-relaxed text-gray-500 dark:text-dark-400"
          >
            {{ model.description }}
          </p>

          <!-- Capability & Resolution Chips -->
          <div class="flex flex-wrap gap-1.5">
            <span
              v-for="cap in model.capabilities"
              :key="cap"
              class="rounded-md bg-primary-50/80 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-500/15 dark:text-primary-300"
            >
              {{ capabilityShortLabel(cap) }}
            </span>
            <span
              v-for="res in model.resolutions"
              :key="res"
              class="rounded-md border border-gray-200/80 bg-white/60 px-1.5 py-0.5 font-mono text-[10px] text-gray-600 dark:border-white/10 dark:bg-dark-900/40 dark:text-dark-300"
            >
              {{ res }}
            </span>
          </div>
        </div>

        <!-- Price Footer -->
        <div
          class="mt-4 flex items-end justify-between gap-2 border-t border-gray-100/90 pt-3 dark:border-white/10"
        >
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
            class="inline-flex shrink-0 items-center gap-1 rounded-xl border border-primary-200/80 bg-primary-50/80 px-3 py-1.5 text-xs font-medium text-primary-700 transition group-hover:bg-primary-600 group-hover:text-white dark:border-primary-500/30 dark:bg-primary-500/15 dark:text-primary-300 dark:group-hover:bg-primary-500 dark:group-hover:text-white"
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
      class="rounded-2xl border border-dashed border-gray-300/80 bg-white/40 px-5 py-12 text-center text-sm text-gray-500 dark:border-dark-600 dark:bg-dark-800/30 dark:text-dark-400"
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
  formatVideoAmount,
  getVideoStartingPrice,
  matchesVideoFilter
} from '@/utils/videoImport'

const props = defineProps<{
  catalog: VideoPlazaCatalog
  priceDisplay?: PlazaPriceDisplay
}>()

const emit = defineEmits<{
  select: [model: VideoPlazaModel]
}>()

const { t } = useI18n()

const searchQuery = ref('')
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

const filteredModels = computed(() =>
  props.catalog.models.filter((m) =>
    matchesVideoFilter(m, {
      family: selectedFamily.value,
      mode: selectedMode.value,
      billingUnit: selectedBilling.value,
      query: searchQuery.value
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

function pillClass(active: boolean): string {
  return active
    ? 'bg-gradient-to-r from-primary-500 to-primary-600 text-white shadow-sm shadow-primary-500/25'
    : 'bg-white/80 text-gray-600 ring-1 ring-inset ring-gray-200/80 hover:bg-white hover:text-gray-900 dark:bg-dark-900/50 dark:text-dark-300 dark:ring-white/10 dark:hover:bg-dark-800 dark:hover:text-white'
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
