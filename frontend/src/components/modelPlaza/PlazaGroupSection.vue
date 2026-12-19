<template>
  <section
    :id="`plaza-group-${group.id}`"
    class="card relative scroll-mt-36 overflow-hidden rounded-2xl"
    :style="{ '--group-accent': platformAccentColor(group.platform) }"
  >
    <!-- Crisp 3px platform accent bar on left edge -->
    <span
      class="pointer-events-none absolute inset-y-0 left-0 w-[3px]"
      :style="{ backgroundColor: 'var(--group-accent)' }"
      aria-hidden="true"
    ></span>

    <!-- Collapsible Group Header -->
    <header :class="{ 'border-b border-gray-900/[0.06] dark:border-white/[0.07]': isExpanded }">
      <button
        type="button"
        class="flex w-full items-center justify-between gap-3 px-4 py-3 pl-5 text-left transition-colors hover:bg-gray-900/[0.025] dark:hover:bg-white/[0.03]"
        :aria-expanded="isExpanded"
        :data-testid="`plaza-group-toggle-${group.id}`"
        @click="toggle"
      >
        <div class="min-w-0 flex-1 space-y-1">
          <div class="flex flex-wrap items-center gap-2">
            <GroupBadge
              :name="group.name"
              :platform="group.platform as GroupPlatform"
              :subscription-type="(group.subscription_type || 'standard') as SubscriptionType"
              :rate-multiplier="group.rate_multiplier"
              :user-rate-multiplier="group.user_rate_multiplier ?? null"
              :peak-rate-enabled="group.peak_rate_enabled"
              :peak-start="group.peak_start"
              :peak-end="group.peak_end"
              :peak-rate-multiplier="group.peak_rate_multiplier"
              always-show-rate
            />
            <span
              v-if="group.is_exclusive"
              class="inline-flex items-center gap-1 rounded-md bg-purple-50 px-1.5 py-0.5 text-[11px] font-medium text-purple-600 dark:bg-purple-900/25 dark:text-purple-300"
            >
              <Icon name="shield" size="xs" class="h-3 w-3" />
              {{ t('modelPlaza.badges.exclusive') }}
            </span>
            <span
              v-if="group.subscription_type === 'subscription'"
              class="inline-flex items-center rounded-md bg-violet-50 px-1.5 py-0.5 text-[11px] font-medium text-violet-600 dark:bg-violet-900/25 dark:text-violet-300"
            >
              {{ t('modelPlaza.badges.subscription') }}
            </span>
            <span class="rounded-md bg-gray-900/[0.05] px-1.5 py-0.5 text-[11px] font-medium tabular-nums text-gray-600 dark:bg-white/[0.07] dark:text-dark-300">
              {{ group.models.length }}
            </span>
            <span
              v-if="minInputLabel"
              class="text-xs tabular-nums text-gray-500 dark:text-dark-400"
            >
              {{ t('modelPlaza.controls.minInputFrom', { price: minInputLabel }) }}
            </span>
          </div>
          <p v-if="isExpanded && group.description" class="line-clamp-2 text-xs text-gray-500 dark:text-dark-400">
            {{ group.description }}
          </p>
          <div v-if="isExpanded && (peakNote || longContextNote)" class="flex flex-wrap items-center gap-x-4 gap-y-1">
            <p
              v-if="peakNote"
              class="inline-flex items-center gap-1 text-[11px] text-amber-600 dark:text-amber-400"
            >
              <Icon name="clock" size="xs" class="h-3 w-3" />
              {{ peakNote }}
            </p>
            <p
              v-if="longContextNote"
              class="inline-flex items-center gap-1 text-[11px] text-gray-500 dark:text-dark-400"
            >
              <Icon name="infoCircle" size="xs" class="h-3 w-3" />
              {{ longContextNote }}
            </p>
          </div>
        </div>

        <Icon
          name="chevronDown"
          size="sm"
          class="shrink-0 text-gray-400 transition-transform duration-200 dark:text-dark-400"
          :class="{ '-rotate-90': !isExpanded }"
        />
      </button>
    </header>

    <!-- Model Pricing Table -->
    <div v-if="isExpanded">
      <PlazaModelPricingTable
        v-if="group.models.length > 0"
        :models="group.models"
        :price-display="priceDisplay"
        :platform="group.platform"
        :rate-multiplier="group.rate_multiplier"
        :user-rate-multiplier="group.user_rate_multiplier ?? null"
        :image-rate-independent="group.image_rate_independent"
        :image-rate-multiplier="group.image_rate_multiplier"
        :video-rate-independent="group.video_rate_independent"
        :video-rate-multiplier="group.video_rate_multiplier"
        :peak-window="peakWindow"
        :peak-rate-multiplier="group.peak_rate_multiplier"
      />
      <p v-else class="px-5 py-4 text-center text-sm text-gray-400 dark:text-dark-500">
        {{ t('modelPlaza.detail.noModels') }}
      </p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import PlazaModelPricingTable from './PlazaModelPricingTable.vue'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
import { formatPlazaPrice, type PlazaPriceDisplay } from '@/utils/plazaCurrency'
import type { GroupPlatform, SubscriptionType } from '@/types'
import { platformAccentColor } from '@/utils/platformColors'
import { hasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { useAppStore } from '@/stores/app'

const props = withDefaults(
  defineProps<{
    group: ModelPlazaGroup
    priceDisplay?: PlazaPriceDisplay
    expanded?: boolean
  }>(),
  {
    expanded: true
  }
)

const emit = defineEmits<{
  'update:expanded': [value: boolean]
}>()

const { t } = useI18n()
const appStore = useAppStore()

const isExpanded = ref(props.expanded)
watch(
  () => props.expanded,
  (val) => {
    isExpanded.value = val
  }
)

function toggle() {
  const next = !isExpanded.value
  isExpanded.value = next
  emit('update:expanded', next)
}

const effectiveRate = computed(() => props.group.user_rate_multiplier ?? props.group.rate_multiplier)

const minInputLabel = computed(() => {
  let minVal: number | null = null
  for (const m of props.group.models) {
    const p = m.pricing?.input_price
    if (typeof p === 'number' && Number.isFinite(p) && p > 0) {
      const eff = p * effectiveRate.value
      if (minVal === null || eff < minVal) minVal = eff
    }
  }
  if (minVal === null) return ''
  return formatPlazaPrice(minVal, 1_000_000, 'credit', props.priceDisplay)
})

const peakWindow = computed(() => {
  if (!hasPeakRate(props.group)) return ''
  return formatPeakRateWindow(
    props.group,
    serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset)
  )
})

const peakNote = computed(() => {
  if (!peakWindow.value) return ''
  return t('modelPlaza.detail.peakNote', {
    window: peakWindow.value,
    multiplier: props.group.peak_rate_multiplier
  })
})

const longContextNote = computed(() => {
  if (props.group.long_context_pricing_enabled !== false) return ''
  const hasOfficialLadder = props.group.models.some(
    (m) => (m.official_pricing?.intervals?.length ?? 0) > 1
  )
  return hasOfficialLadder ? t('modelPlaza.detail.longContextDisabledNote') : ''
})
</script>
