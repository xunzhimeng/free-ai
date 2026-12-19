<template>
  <div>
    <!-- Loading state -->
    <div v-if="props.loading && !props.stats" class="space-y-0.5">
      <div class="h-3 w-12 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
      <div class="h-3 w-16 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
      <div class="h-3 w-10 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
    </div>

    <!-- Stats data -->
    <div v-else-if="props.stats" class="grid grid-cols-2 gap-x-3 gap-y-1 text-xs tabular-nums sm:block sm:space-y-0.5">
      <div class="flex min-w-0 items-center gap-1">
        <span class="min-w-0 truncate text-[#5B687E] dark:text-[#A8B6CC]">{{ t('admin.accounts.stats.todayTokens') }}:</span>
        <span class="whitespace-nowrap font-medium text-[#047857] dark:text-[#4ADE80]">{{
          formatTokens(props.stats.tokens)
        }}</span>
      </div>
      <div class="flex min-w-0 items-center gap-1">
        <span class="min-w-0 truncate text-[#5B687E] dark:text-[#A8B6CC]">{{ t('admin.accounts.stats.lifetimeTokens') }}:</span>
        <span class="whitespace-nowrap font-medium text-[#0F172A] dark:text-white">{{
          ['ready', 'stale'].includes(props.stats.lifetime_status ?? '') || props.stats.lifetime_tokens != null ? formatTokens(props.stats.lifetime_tokens ?? 0) : '—'
        }}</span>
      </div>
      <div class="flex min-w-0 items-center gap-1">
        <span class="min-w-0 truncate text-[#5B687E] dark:text-[#A8B6CC]">{{ t('admin.accounts.stats.todayCost') }}:</span>
        <span class="whitespace-nowrap font-semibold text-[color:var(--v6-price-col,#312E81)]">{{
          formatCurrency(props.stats.cost)
        }}</span>
      </div>
      <div class="flex min-w-0 items-center gap-1">
        <span class="min-w-0 truncate text-[#5B687E] dark:text-[#A8B6CC]">{{ t('admin.accounts.stats.lifetimeCost') }}:</span>
        <span class="whitespace-nowrap font-semibold text-[#0F172A] dark:text-white">{{
          ['ready', 'stale'].includes(props.stats.lifetime_status ?? '') || props.stats.lifetime_cost != null ? formatCurrency(props.stats.lifetime_cost ?? 0) : '—'
        }}</span>
      </div>
      <!-- Upstream errors (absent when ops monitoring is disabled) -->
      <div
        v-if="props.stats.upstream_errors != null"
        class="flex items-center gap-1"
        data-testid="today-upstream-errors"
      >
        <span class="text-gray-500 dark:text-gray-400"
          >{{ t('admin.accounts.stats.upstreamErrors') }}:</span
        >
        <span
          :class="[
            'font-medium',
            props.stats.upstream_errors > 0
              ? 'text-red-600 dark:text-red-400'
              : 'text-gray-700 dark:text-gray-300'
          ]"
          >{{ formatNumber(props.stats.upstream_errors) }}</span
        >
      </div>
    </div>

    <!-- No data -->
    <div v-else class="text-xs text-gray-400">-</div>
    <AccountStatsReadStatus :stats="stats" :error="error" :loading="loading" @retry="$emit('retry')" />
    <p v-if="stats?.lifetime_status && stats.lifetime_status !== 'ready'" class="text-xs text-amber-600" :title="stats.lifetime_updated_at">
      {{ t('admin.accounts.statsRead.' + (stats.lifetime_status === 'loading' ? 'lifetimePending' : stats.lifetime_status === 'stale' ? 'lifetimeStale' : 'lifetimeUnknown')) }}
    </p>
  </div>
</template>

<script setup lang="ts">
import AccountStatsReadStatus from './AccountStatsReadStatus.vue'
defineEmits<{ (e: 'retry'): void }>()
import { useI18n } from 'vue-i18n'
import type { WindowStats } from '@/types'
import { formatCurrency, formatNumber } from '@/utils/format'

const props = withDefaults(
  defineProps<{
    stats?: WindowStats | null
    loading?: boolean
    error?: string | null
  }>(),
  {
    stats: null,
    loading: false,
    error: null
  }
)

const { t } = useI18n()

// Format large token numbers (e.g., 1234567 -> 1.23M)
const formatTokens = (tokens: number): string => {
  if (tokens >= 1000000) {
    return `${(tokens / 1000000).toFixed(2)}M`
  } else if (tokens >= 1000) {
    return `${(tokens / 1000).toFixed(1)}K`
  }
  return tokens.toString()
}
</script>
