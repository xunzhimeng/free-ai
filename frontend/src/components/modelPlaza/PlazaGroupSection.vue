<template>
  <section
    :id="`plaza-group-${group.id}`"
    class="v6-group-card relative scroll-mt-44 lg:scroll-mt-32 overflow-hidden rounded-[20px]"
  >
    <!-- Collapsible Group Header -->
    <header :class="{ 'border-b border-slate-900/[0.16] dark:border-white/[0.18]': isExpanded }">
      <button
        type="button"
        class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition-colors hover:bg-white/45 dark:hover:bg-white/[0.04] sm:px-5"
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
              :discount-enabled="group.discount_enabled"
              :discount-rate-multiplier="group.discount_rate_multiplier ?? null"
              :discount-starts-at="group.discount_starts_at ?? null"
              :discount-expires-at="group.discount_expires_at ?? null"
              :discount-active="group.discount_active"
              :server-time="group.server_time ?? null"
              :peak-rate-enabled="group.peak_rate_enabled"
              :peak-start="group.peak_start"
              :peak-end="group.peak_end"
              :peak-rate-multiplier="group.peak_rate_multiplier"
              always-show-rate
            />
            <span
              v-if="group.is_exclusive"
              class="inline-flex items-center gap-1 rounded-lg bg-slate-900/[0.06] px-2 py-0.5 text-[11px] font-medium text-[color:var(--v6-ink-2,#263247)] dark:bg-white/[0.10] dark:text-[color:var(--v6-ink-2,#E6EDF7)]"
            >
              <Icon name="shield" size="xs" class="h-3 w-3 opacity-75" />
              {{ t('modelPlaza.badges.exclusive') }}
            </span>
            <span
              v-if="group.subscription_type === 'subscription'"
              class="inline-flex items-center rounded-lg bg-slate-900/[0.06] px-2 py-0.5 text-[11px] font-medium text-[color:var(--v6-ink-2,#263247)] dark:bg-white/[0.10] dark:text-[color:var(--v6-ink-2,#E6EDF7)]"
            >
              {{ t('modelPlaza.badges.subscription') }}
            </span>
            <span class="rounded-lg bg-indigo-500/[0.09] px-2 py-0.5 text-[11px] font-semibold tabular-nums text-indigo-700 dark:bg-indigo-400/15 dark:text-indigo-200">
              {{ group.models.length }}
            </span>
            <span
              v-if="minInputLabel"
              class="text-xs font-semibold tabular-nums text-[color:var(--v6-price-col,#312E81)] dark:text-[color:var(--v6-price-col,#C7D2FE)]"
            >
              {{ t('modelPlaza.controls.minInputFrom', { price: minInputLabel }) }}
            </span>
          </div>
          <p v-if="isExpanded && group.description" class="line-clamp-2 text-xs text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
            {{ group.description }}
          </p>
          <div v-if="isExpanded && (discountNote || peakNote || longContextNote)" class="flex flex-wrap items-center gap-x-4 gap-y-1">
            <p
              v-if="discountNote"
              class="inline-flex items-center gap-1 text-[11px] font-medium text-orange-600 dark:text-orange-300"
              data-testid="plaza-discount-note"
            >
              <Icon name="clock" size="xs" class="h-3 w-3" />
              {{ discountNote }}
            </p>
            <p
              v-if="peakNote"
              class="inline-flex items-center gap-1 text-[11px] font-medium text-[#B45309] dark:text-[#FCD34D]"
            >
              <Icon name="clock" size="xs" class="h-3 w-3" />
              {{ peakNote }}
            </p>
            <p
              v-if="longContextNote"
              class="inline-flex items-center gap-1 text-[11px] text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]"
            >
              <Icon name="infoCircle" size="xs" class="h-3 w-3" />
              {{ longContextNote }}
            </p>
          </div>
        </div>

        <Icon
          name="chevronDown"
          size="sm"
          class="shrink-0 text-[color:var(--v6-ink-3,#475569)] transition-transform duration-200 dark:text-[color:var(--v6-ink-3,#B8C7DC)]"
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
        :rate-multiplier="tableRateMultiplier"
        :user-rate-multiplier="tableUserRateMultiplier"
        :discount-active="hasTimedDiscount"
        :image-rate-independent="group.image_rate_independent"
        :image-rate-multiplier="group.image_rate_multiplier"
        :video-rate-independent="group.video_rate_independent"
        :video-rate-multiplier="group.video_rate_multiplier"
        :peak-window="peakWindow"
        :peak-rate-multiplier="group.peak_rate_multiplier"
      />
      <p v-else class="px-5 py-5 text-center text-sm text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
        {{ t('modelPlaza.detail.noModels') }}
      </p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import PlazaModelPricingTable from './PlazaModelPricingTable.vue'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
import { formatPlazaPrice, type PlazaPriceDisplay } from '@/utils/plazaCurrency'
import type { GroupPlatform, SubscriptionType } from '@/types'
import { hasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import {
  computeEffectiveMultiplier,
  formatDiscountFold,
  formatMultiplierValue,
  getDiscountOriginalMultiplier,
  isTimedDiscountAppliedForUser,
  isUserRateBetterOrEqualToDiscount,
  resolveGroupDiscountState,
} from '@/utils/group-discount'
import { getServerNowMs } from '@/utils/serverClock'
import { formatDateTime } from '@/utils/format'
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

const { t, locale } = useI18n()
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

const nowMs = ref(Date.now())
let discountTimer: ReturnType<typeof setInterval> | null = null

const discountNowMs = computed(() => getServerNowMs(nowMs.value))
const discountState = computed(() => resolveGroupDiscountState(props.group, discountNowMs.value))
const userRateSupersedesDiscount = computed(() => isUserRateBetterOrEqualToDiscount(props.group))
const hasTimedDiscount = computed(() => isTimedDiscountAppliedForUser(props.group, discountNowMs.value))
const isDiscountScheduledForUser = computed(() =>
  discountState.value === 'scheduled' && !userRateSupersedesDiscount.value
)
const effectiveRate = computed(() => computeEffectiveMultiplier(props.group, discountNowMs.value))
const discountOriginalRate = computed(() => getDiscountOriginalMultiplier(props.group, discountNowMs.value))
const tableRateMultiplier = computed(() =>
  hasTimedDiscount.value ? discountOriginalRate.value : props.group.rate_multiplier
)
const tableUserRateMultiplier = computed(() =>
  hasTimedDiscount.value ? effectiveRate.value : (props.group.user_rate_multiplier ?? null)
)
const discountNote = computed(() => {
  if (hasTimedDiscount.value && props.group.discount_expires_at) {
    return t('groupDiscount.plazaActiveNote', {
      original: `${formatMultiplierValue(discountOriginalRate.value)}x`,
      target: `${formatMultiplierValue(effectiveRate.value)}x`,
      fold: formatDiscountFold(discountOriginalRate.value, effectiveRate.value, locale.value),
      expiresAt: formatDateTime(props.group.discount_expires_at),
    })
  }
  if (isDiscountScheduledForUser.value && props.group.discount_starts_at && props.group.discount_expires_at) {
    return t('groupDiscount.scheduledTooltip', {
      startsAt: formatDateTime(props.group.discount_starts_at),
      expiresAt: formatDateTime(props.group.discount_expires_at),
    })
  }
  return ''
})

function syncDiscountTimer(): void {
  const needsTick = Boolean(
    props.group.discount_enabled &&
    !userRateSupersedesDiscount.value &&
    (discountState.value === 'active' || discountState.value === 'scheduled')
  )
  if (needsTick && !discountTimer) {
    nowMs.value = Date.now()
    discountTimer = setInterval(() => {
      nowMs.value = Date.now()
    }, 1000)
  } else if (!needsTick && discountTimer) {
    clearInterval(discountTimer)
    discountTimer = null
  }
}

watch(
  () => [
    props.group.discount_enabled,
    props.group.discount_starts_at,
    props.group.discount_expires_at,
    props.group.discount_rate_multiplier,
    props.group.user_rate_multiplier,
  ],
  () => {
    nowMs.value = Date.now()
    syncDiscountTimer()
  }
)
watch(discountState, syncDiscountTimer)
onMounted(syncDiscountTimer)
onBeforeUnmount(() => {
  if (discountTimer) {
    clearInterval(discountTimer)
    discountTimer = null
  }
})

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
</style>

<style>
.dark .v6-group-card {
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(15, 22, 36, 0.78) 0%, rgba(12, 18, 30, 0.70) 58%, rgba(15, 22, 36, 0.76) 100%));
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.26),
    0 0 0 1px rgba(255, 255, 255, 0.22),
    0 18px 42px -18px rgba(0, 0, 0, 0.62);
}
</style>
