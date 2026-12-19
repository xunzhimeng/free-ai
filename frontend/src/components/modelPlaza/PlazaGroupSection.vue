<template>
  <section
    :id="`plaza-group-${group.id}`"
    class="v6-group-card relative scroll-mt-36 overflow-hidden rounded-[20px]"
  >
    <!-- Collapsible Group Header -->
    <header :class="{ 'border-b border-[rgba(15,23,42,0.08)] dark:border-white/10': isExpanded }">
      <button
        type="button"
        class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition-colors hover:bg-white/40 dark:hover:bg-white/[0.04] sm:px-5"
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
              class="inline-flex items-center gap-1 rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 text-[11px] font-medium text-[color:var(--v6-ink-2,#334155)] ring-1 ring-inset ring-[rgba(15,23,42,0.075)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15"
            >
              <Icon name="shield" size="xs" class="h-3 w-3 opacity-75" />
              {{ t('modelPlaza.badges.exclusive') }}
            </span>
            <span
              v-if="group.subscription_type === 'subscription'"
              class="inline-flex items-center rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 text-[11px] font-medium text-[color:var(--v6-ink-2,#334155)] ring-1 ring-inset ring-[rgba(15,23,42,0.075)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15"
            >
              {{ t('modelPlaza.badges.subscription') }}
            </span>
            <span class="rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 text-[11px] font-semibold tabular-nums text-[color:var(--v6-ink-2,#334155)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
              {{ group.models.length }}
            </span>
            <span
              v-if="minInputLabel"
              class="text-xs font-semibold tabular-nums text-[color:var(--v6-price-col,#312E81)] dark:text-[color:var(--v6-price-col,#C7D2FE)]"
            >
              {{ t('modelPlaza.controls.minInputFrom', { price: minInputLabel }) }}
            </span>
          </div>
          <p v-if="isExpanded && group.description" class="line-clamp-2 text-xs text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
            {{ group.description }}
          </p>
          <div v-if="isExpanded && (peakNote || longContextNote)" class="flex flex-wrap items-center gap-x-4 gap-y-1">
            <p
              v-if="peakNote"
              class="inline-flex items-center gap-1 text-[11px] font-medium text-[#B45309] dark:text-[#FCD34D]"
            >
              <Icon name="clock" size="xs" class="h-3 w-3" />
              {{ peakNote }}
            </p>
            <p
              v-if="longContextNote"
              class="inline-flex items-center gap-1 text-[11px] text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
            >
              <Icon name="infoCircle" size="xs" class="h-3 w-3" />
              {{ longContextNote }}
            </p>
          </div>
        </div>

        <Icon
          name="chevronDown"
          size="sm"
          class="shrink-0 text-[color:var(--v6-ink-3,#5B687E)] transition-transform duration-200 dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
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
      <p v-else class="px-5 py-5 text-center text-sm text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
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

<style scoped>
.v6-group-card {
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
</style>

<style>
.dark .v6-group-card {
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.115) 0%, rgba(255, 255, 255, 0.065) 58%, rgba(255, 255, 255, 0.085) 100%));
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.22),
    0 0 0 1px rgba(255, 255, 255, 0.08),
    0 18px 42px -18px rgba(0, 0, 0, 0.54);
}
</style>
