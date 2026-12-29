<template>
  <section class="card p-6" data-testid="affiliate-tier-progress">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h3 class="text-base font-semibold text-gray-900 dark:text-white">
          {{ t('affiliate.tiers.title') }}
        </h3>
        <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
          {{ qualificationHint }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <span
          v-if="rebateRateCustom"
          class="rounded-full bg-indigo-100 px-2.5 py-0.5 text-xs font-semibold text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-200"
        >
          {{ t('affiliate.tiers.customBadge', { rate: formattedRate(effectiveRate) }) }}
        </span>
        <span
          v-if="unlimited"
          class="rounded-full bg-emerald-100 px-2.5 py-0.5 text-xs font-semibold text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-200"
        >
          {{ t('affiliate.tiers.unlimitedBadge') }}
        </span>
      </div>
    </div>

    <!-- Progress bar to next tier -->
    <div class="mt-5">
      <div class="mb-2 flex flex-wrap items-baseline justify-between gap-2 text-sm">
        <span class="font-medium text-gray-900 dark:text-white">
          {{ t('affiliate.tiers.currentCount', { count: qualifiedCount }) }}
        </span>
        <span v-if="nextTier" class="text-xs font-medium text-primary-600 dark:text-primary-400">
          {{ t('affiliate.tiers.nextHint', { remaining: nextTier.remaining_invites, rate: `${formattedRate(nextTier.rate_percent)}%` }) }}
        </span>
        <span v-else class="text-xs font-medium text-emerald-600 dark:text-emerald-400">
          {{ t('affiliate.tiers.maxReached') }}
        </span>
      </div>
      <div class="h-2.5 w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-800">
        <div
          class="h-full rounded-full bg-gradient-to-r from-primary-500 to-emerald-500 transition-all duration-300"
          :style="{ width: `${progressPercent}%` }"
        />
      </div>
    </div>

    <!-- Tier Cards -->
    <div v-if="tiers.length > 0" class="mt-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <div
        v-for="(tier, idx) in tiers"
        :key="`${tier.min_invites}-${tier.max_invites ?? 'max'}`"
        class="rounded-xl border p-4 transition-colors"
        :class="isActiveTier(tier)
          ? 'border-primary-400 bg-primary-50/70 dark:border-primary-500/60 dark:bg-primary-900/20'
          : 'border-gray-200 bg-gray-50/50 dark:border-dark-700 dark:bg-dark-900/50'"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="text-xs font-medium text-gray-500 dark:text-dark-400">
            {{ tierRangeLabel(tier, idx) }}
          </span>
          <span
            v-if="isActiveTier(tier)"
            class="rounded-full bg-primary-600 px-2 py-0.5 text-[10px] font-semibold text-white"
          >
            {{ t('affiliate.tiers.currentBadge') }}
          </span>
        </div>
        <p class="mt-2 text-2xl font-bold tabular-nums text-gray-900 dark:text-white">
          {{ formattedRate(tier.rate_percent) }}<span class="ml-0.5 text-sm font-medium text-gray-500">%</span>
        </p>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type {
  AffiliateRebateNextTier,
  AffiliateRebateTier,
  AffiliateTierQualification,
} from '@/types'

const props = defineProps<{
  tiers: AffiliateRebateTier[]
  nextTier: AffiliateRebateNextTier | null
  qualifiedCount: number
  effectiveRate: number
  tierQualification: AffiliateTierQualification
  rebateRateCustom?: boolean
  unlimited: boolean
}>()

const { t } = useI18n()

const qualificationHint = computed(() =>
  props.tierQualification === 'registered'
    ? t('affiliate.tiers.qualificationRegistered')
    : t('affiliate.tiers.qualificationPaid')
)

const progressPercent = computed(() => {
  if (!props.nextTier || props.nextTier.min_invites <= 0) return 100
  const ratio = Math.min(1, Math.max(0, props.qualifiedCount / props.nextTier.min_invites))
  return Math.round(ratio * 100)
})

function formattedRate(value: number): string {
  const rounded = Math.round(Number(value ?? 0) * 100) / 100
  return Number.isInteger(rounded) ? String(rounded) : String(rounded)
}

function isActiveTier(tier: AffiliateRebateTier): boolean {
  if (props.rebateRateCustom) return false
  const count = props.qualifiedCount
  const minOk = tier.min_invites <= 1 ? count >= 0 : count >= tier.min_invites
  const maxOk = tier.max_invites === null || count <= tier.max_invites
  return minOk && maxOk
}

function tierRangeLabel(tier: AffiliateRebateTier, idx: number): string {
  if (tier.max_invites === null) {
    return t('affiliate.tiers.rangeOpen', { min: Math.max(1, tier.min_invites) })
  }
  if (idx === 0 && tier.min_invites <= 1) {
    return t('affiliate.tiers.rangeUpTo', { max: tier.max_invites })
  }
  return t('affiliate.tiers.rangeBetween', { min: tier.min_invites, max: tier.max_invites })
}
</script>
