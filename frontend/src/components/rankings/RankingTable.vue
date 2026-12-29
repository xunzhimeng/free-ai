<template>
  <div class="overflow-x-auto">
    <table class="w-full min-w-[540px] text-left text-sm" data-testid="ranking-table">
      <thead>
        <tr class="border-b border-gray-200 text-xs font-medium text-gray-500 dark:border-dark-700 dark:text-dark-400">
          <th class="w-20 px-4 py-3">{{ t('rankings.columns.rank') }}</th>
          <th class="px-4 py-3">{{ t('rankings.columns.user') }}</th>
          <th v-if="showAmount" class="px-4 py-3 text-right">{{ t('rankings.columns.spend') }}</th>
          <th class="px-4 py-3 text-right">{{ t('rankings.columns.requests') }}</th>
          <th class="px-4 py-3 text-right">{{ t('rankings.columns.tokens') }}</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
        <tr v-if="items.length === 0">
          <td :colspan="showAmount ? 5 : 4" class="px-4 py-10 text-center text-sm text-gray-500 dark:text-dark-400">
            {{ t('rankings.empty') }}
          </td>
        </tr>
        <tr
          v-for="item in items"
          :key="item.user_id ?? `${item.rank}-${item.display_name}`"
          :class="item.is_me ? 'bg-primary-50/70 dark:bg-primary-900/20' : 'hover:bg-gray-50/70 dark:hover:bg-dark-800/40'"
          :data-testid="item.is_me ? 'ranking-row-me' : undefined"
        >
          <td class="px-4 py-3">
            <span
              class="inline-flex h-7 min-w-[1.75rem] items-center justify-center rounded-full px-2 text-xs font-bold tabular-nums"
              :class="rankBadgeClass(item.rank)"
            >
              {{ item.rank }}
            </span>
          </td>
          <td class="px-4 py-3">
            <div class="flex flex-col gap-0.5">
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-medium text-gray-900 dark:text-white">{{ item.display_name }}</span>
                <span
                  v-if="item.user_id"
                  class="text-[11px] font-mono text-gray-400 dark:text-dark-400"
                >
                  #{{ item.user_id }}
                </span>
                <span
                  v-if="item.is_me"
                  class="rounded-full bg-primary-100 px-2 py-0.5 text-[11px] font-semibold text-primary-700 dark:bg-primary-900/50 dark:text-primary-200"
                >
                  {{ t('rankings.meBadge') }}
                </span>
              </div>
              <span
                v-if="item.email && item.email !== item.display_name"
                class="text-xs text-gray-500 dark:text-dark-400"
              >
                {{ item.email }}
              </span>
            </div>
          </td>
          <td v-if="showAmount" class="px-4 py-3 text-right font-mono font-medium tabular-nums text-gray-900 dark:text-white">
            {{ formatMoney(item.value) }}
          </td>
          <td class="px-4 py-3 text-right tabular-nums text-gray-700 dark:text-gray-300">
            {{ item.requests.toLocaleString() }}
          </td>
          <td class="px-4 py-3 text-right tabular-nums text-gray-700 dark:text-gray-300">
            {{ formatTokens(item.tokens) }}
          </td>
        </tr>
      </tbody>
      <tfoot v-if="pinnedMe">
        <tr class="border-t-2 border-primary-200 bg-primary-50/70 dark:border-primary-800/60 dark:bg-primary-900/20" data-testid="ranking-pinned-me">
          <td class="px-4 py-3">
            <span class="inline-flex h-7 min-w-[1.75rem] items-center justify-center rounded-full bg-primary-600 px-2 text-xs font-bold tabular-nums text-white">
              {{ pinnedMe.rank }}
            </span>
          </td>
          <td class="px-4 py-3">
            <div class="flex items-center gap-2">
              <span class="font-semibold text-gray-900 dark:text-white">{{ t('rankings.yourPosition') }}</span>
              <span class="rounded-full bg-primary-100 px-2 py-0.5 text-[11px] font-semibold text-primary-700 dark:bg-primary-900/50 dark:text-primary-200">
                {{ t('rankings.meBadge') }}
              </span>
            </div>
          </td>
          <td v-if="showAmount" class="px-4 py-3 text-right font-mono font-semibold tabular-nums text-gray-900 dark:text-white">
            {{ formatMoney(pinnedMe.value) }}
          </td>
          <td class="px-4 py-3 text-right tabular-nums text-gray-800 dark:text-gray-200">
            {{ pinnedMe.requests.toLocaleString() }}
          </td>
          <td class="px-4 py-3 text-right tabular-nums text-gray-800 dark:text-gray-200">
            {{ formatTokens(pinnedMe.tokens) }}
          </td>
        </tr>
      </tfoot>
    </table>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RankingItem, RankingMe } from '@/api/rankings'

const props = defineProps<{
  items: RankingItem[]
  me: RankingMe | null
  showAmount: boolean
}>()

const { t } = useI18n()

const pinnedMe = computed(() => {
  if (!props.me || props.me.rank === null || props.me.rank <= 0) return null
  if (props.items.some((item) => item.is_me)) return null
  return props.me
})

function rankBadgeClass(rank: number): string {
  if (rank === 1) return 'bg-amber-400/90 text-amber-950 shadow-sm'
  if (rank === 2) return 'bg-slate-300 text-slate-900 shadow-sm'
  if (rank === 3) return 'bg-orange-400/80 text-orange-950 shadow-sm'
  return 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-200'
}

function formatMoney(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value)) return '—'
  return `$${value.toFixed(4)}`
}

function formatTokens(tokens: number): string {
  if (!Number.isFinite(tokens)) return '0'
  if (tokens >= 1_000_000) return `${(tokens / 1_000_000).toFixed(2)}M`
  if (tokens >= 1_000) return `${(tokens / 1_000).toFixed(1)}K`
  return tokens.toLocaleString()
}
</script>
