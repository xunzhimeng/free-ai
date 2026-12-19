<template>
  <div
    class="grid grid-cols-2 gap-3.5"
    :class="showRate ? 'md:grid-cols-3 xl:grid-cols-5' : 'lg:grid-cols-4'"
  >
    <div class="card flex items-center gap-3.5 border-l-2 border-l-blue-500/80 p-4">
      <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-blue-200 bg-blue-50 text-blue-600 dark:border-blue-500/30 dark:bg-blue-900/30 dark:text-blue-400">
        <Icon name="document" size="md" />
      </div>
      <div class="min-w-0">
        <p class="text-xs font-medium text-slate-600 dark:text-slate-300">{{ t('usage.totalRequests') }}</p>
        <p class="mt-0.5 text-xl font-bold tracking-tight tabular-nums text-slate-900 dark:text-white">{{ stats?.total_requests?.toLocaleString() || '0' }}</p>
        <p class="mt-0.5 truncate text-[11px] text-slate-500 dark:text-slate-400">{{ t('usage.inSelectedRange') }}</p>
      </div>
    </div>
    <div class="card flex items-center gap-3.5 border-l-2 border-l-amber-500/80 p-4">
      <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-amber-200 bg-amber-50 text-amber-600 dark:border-amber-500/30 dark:bg-amber-900/30 dark:text-amber-400"><svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="m21 7.5-9-5.25L3 7.5m18 0-9 5.25m9-5.25v9l-9 5.25M3 7.5l9 5.25M3 7.5v9l9 5.25m0-9v9" /></svg></div>
      <div class="min-w-0">
        <p class="text-xs font-medium text-slate-600 dark:text-slate-300">{{ t('usage.totalTokens') }}</p>
        <p class="mt-0.5 text-xl font-bold tracking-tight tabular-nums text-slate-900 dark:text-white">{{ formatTokens(stats?.total_tokens || 0) }}</p>
        <p class="mt-0.5 flex flex-wrap items-center gap-x-1 text-[11px] text-slate-500 dark:text-slate-400">
          <span>{{ t('usage.in') }}: {{ formatTokens(stats?.total_input_tokens || 0) }}</span>
          <span>/</span>
          <span>{{ t('usage.out') }}: {{ formatTokens(stats?.total_output_tokens || 0) }}</span>
          <span>/</span>
          <HelpTooltip width-class="w-56">
            <template #trigger>
              <span class="inline-flex cursor-help items-center gap-0.5">
                <span>{{ cacheLabel() }}: {{ formatTokens(stats?.total_cache_tokens || 0) }}</span>
                <svg
                  class="h-3.5 w-3.5 text-slate-400 dark:text-slate-500"
                  fill="none"
                  stroke="currentColor"
                  viewBox="0 0 24 24"
                >
                  <path
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    stroke-width="2"
                    d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                  />
                </svg>
              </span>
            </template>
            <span class="mb-2 block font-medium">{{ cacheDetailLabel() }}</span>
            <span class="flex items-center justify-between gap-3 text-gray-300">
              <span>{{ t('usage.cacheCreationTokensLabel') }}</span>
              <span class="tabular-nums">
                {{ formatTokens(stats?.total_cache_creation_tokens || 0) }}
              </span>
            </span>
            <span class="mt-1 flex items-center justify-between gap-3 text-gray-300">
              <span>{{ t('usage.cacheReadTokensLabel') }}</span>
              <span class="tabular-nums">
                {{ formatTokens(stats?.total_cache_read_tokens || 0) }}
              </span>
            </span>
          </HelpTooltip>
        </p>
      </div>
    </div>
    <div
      v-if="showRate"
      class="card flex flex-col justify-center gap-1.5 border-l-2 border-l-cyan-500/80 p-4"
      data-testid="usage-rate-card"
      :title="t('usage.rateCardHint')"
    >
      <p class="flex items-baseline justify-between gap-3">
        <span class="flex items-center gap-1.5 text-xs font-medium text-slate-600 dark:text-slate-300">
          RPM
          <NewFeatureBadge
            v-if="showBadges && noticeUserId != null"
            :notice-id="NEW_FEATURE_NOTICES.usageRateCard"
            :user-id="noticeUserId"
            compact
          />
        </span>
        <span class="text-lg font-bold tracking-tight tabular-nums text-slate-900 dark:text-white" data-testid="usage-rpm">{{ formatUsageRate(rpm) }}</span>
      </p>
      <div class="border-t border-slate-200 dark:border-dark-700" />
      <p class="flex items-baseline justify-between gap-3">
        <span class="text-xs font-medium text-slate-600 dark:text-slate-300">TPM</span>
        <span class="text-lg font-bold tracking-tight tabular-nums text-slate-900 dark:text-white" data-testid="usage-tpm">{{ formatUsageRate(tpm) }}</span>
      </p>
    </div>
    <div class="card flex items-center gap-3.5 border-l-2 border-l-emerald-500/80 p-4">
      <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-emerald-200 bg-emerald-50 text-emerald-600 dark:border-emerald-500/30 dark:bg-emerald-900/30 dark:text-emerald-400">
        <Icon name="dollar" size="md" />
      </div>
      <div class="min-w-0 flex-1">
        <p class="text-xs font-medium text-slate-600 dark:text-slate-300">{{ t('usage.totalCost') }}</p>
        <p class="mt-0.5 text-xl font-bold tracking-tight tabular-nums text-emerald-700 dark:text-emerald-400">
          ${{ (stats?.total_actual_cost || 0).toFixed(4) }}
        </p>
        <p class="mt-0.5 text-[11px] text-slate-500 dark:text-slate-400">
          <template v-if="showAccountCost && totalAccountCost != null">
            <span class="font-medium text-orange-600 dark:text-orange-400">{{ t('usage.accountCost') }} ${{ totalAccountCost.toFixed(4) }}</span>
            <span> · </span>
          </template>
          <span>
            {{ t('usage.standardCost') }}
            <span :class="{ 'line-through': strikeStandardCost }">${{ (stats?.total_cost || 0).toFixed(4) }}</span>
          </span>
        </p>
      </div>
    </div>
    <div class="card flex items-center gap-3.5 border-l-2 border-l-violet-500/80 p-4">
      <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-violet-200 bg-violet-50 text-violet-600 dark:border-violet-500/30 dark:bg-violet-900/30 dark:text-violet-400">
        <Icon name="clock" size="md" />
      </div>
      <div class="min-w-0">
        <p class="text-xs font-medium text-slate-600 dark:text-slate-300">{{ t('usage.avgDuration') }}</p>
        <p class="mt-0.5 text-xl font-bold tracking-tight tabular-nums text-slate-900 dark:text-white">{{ formatDuration(stats?.average_duration_ms || 0) }}</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminUsageStatsResponse } from '@/api/admin/usage'
import type { UsageStatsResponse } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import NewFeatureBadge from '@/components/common/NewFeatureBadge.vue'
import { NEW_FEATURE_NOTICES } from '@/constants/newFeatureNotices'
import { formatUsageRate, usagePerMinute, type UsageRateWindow } from '@/utils/usageRate'
import HelpTooltip from '@/components/common/HelpTooltip.vue'

const props = withDefaults(defineProps<{
  stats: (AdminUsageStatsResponse | UsageStatsResponse) | null
  showAccountCost?: boolean
  strikeStandardCost?: boolean
  /** Show the RPM/TPM card, averaged over rateWindow (the range the stats were loaded for). */
  showRate?: boolean
  rateWindow?: UsageRateWindow | null
  /** Admin who owns the new-feature badge dismissal; omit to hide the badge. */
  noticeUserId?: number | null
  showBadges?: boolean
}>(), {
  showAccountCost: true,
  strikeStandardCost: false,
  showRate: false,
  rateWindow: null,
  noticeUserId: null,
  showBadges: true,
})

const { t } = useI18n()

const totalAccountCost = computed(() => {
  const stats = props.stats as (AdminUsageStatsResponse & { total_account_cost?: number }) | null
  return stats?.total_account_cost ?? null
})
const showAccountCost = computed(() => props.showAccountCost)
const strikeStandardCost = computed(() => props.strikeStandardCost)

// Stats arrive after the window is captured; until then there is nothing to average.
const rpm = computed(() => props.stats ? usagePerMinute(props.stats.total_requests, props.rateWindow) : null)
const tpm = computed(() => props.stats ? usagePerMinute(props.stats.total_tokens, props.rateWindow) : null)

const formatDuration = (ms: number) =>
  ms < 1000 ? `${ms.toFixed(0)}ms` : `${(ms / 1000).toFixed(2)}s`

const formatTokens = (value: number) => {
  if (value >= 1e9) return (value / 1e9).toFixed(2) + 'B'
  if (value >= 1e6) return (value / 1e6).toFixed(2) + 'M'
  if (value >= 1e3) return (value / 1e3).toFixed(2) + 'K'
  return value.toLocaleString()
}

const cacheLabel = () => t('usage.cacheTotal')
const cacheDetailLabel = () => t('usage.cacheBreakdown')
</script>
