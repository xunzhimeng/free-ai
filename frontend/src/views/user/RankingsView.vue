<template>
  <AppLayout>
    <div class="mx-auto max-w-5xl space-y-6 py-2" data-testid="rankings-page">
      <div class="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 class="text-2xl font-semibold tracking-tight text-gray-900 dark:text-white">
            {{ t('rankings.adminTitle') }}
          </h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
            {{ t('rankings.adminDescription') }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <div class="inline-flex items-center rounded-lg border border-gray-200 bg-white p-0.5 dark:border-dark-700 dark:bg-dark-800">
            <button
              v-for="opt in LIMIT_OPTIONS"
              :key="opt"
              type="button"
              class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
              :class="activeLimit === opt
                ? 'bg-primary-600 text-white shadow-sm'
                : 'text-gray-600 hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-700'"
              :data-testid="`rankings-limit-${opt}`"
              @click="selectLimit(opt)"
            >
              {{ t('rankings.limitLabel', { count: opt }) }}
            </button>
          </div>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="loading"
            @click="loadRankings"
          >
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
            <span>{{ t('common.refresh') }}</span>
          </button>
        </div>
      </div>

      <div v-if="disabled" class="card p-8 text-center text-sm text-gray-500 dark:text-dark-400">
        {{ t('rankings.disabled') }}
      </div>

      <template v-else>
        <!-- Admin Overview Summary -->
        <section class="card p-5 sm:p-6" data-testid="rankings-me-card">
          <div class="flex flex-wrap items-center justify-between gap-5">
            <div class="flex items-center gap-4">
              <div class="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-primary-500/10 text-primary-600 dark:bg-primary-400/15 dark:text-primary-300">
                <Icon name="trophy" size="lg" />
              </div>
              <div>
                <p class="text-xs font-medium uppercase tracking-wide text-gray-500 dark:text-dark-400">
                  {{ t('rankings.totalParticipants') }} · {{ periodLabel(activePeriod) }}
                </p>
                <p class="mt-1 text-3xl font-bold tabular-nums text-gray-900 dark:text-white" data-testid="rankings-total-participants">
                  {{ data ? data.total_participants.toLocaleString() : '—' }}
                </p>
                <p v-if="data" class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                  <span>{{ data.start_date }} ~ {{ data.end_date }}</span>
                  <span v-if="data.timezone" class="ml-1.5">({{ data.timezone }})</span>
                </p>
              </div>
            </div>

            <div v-if="data?.me?.rank" class="flex flex-wrap items-center gap-5 text-sm">
              <div>
                <p class="text-xs text-gray-500 dark:text-dark-400">
                  {{ t('rankings.myRankLabel', { period: periodLabel(activePeriod) }) }}
                </p>
                <p class="mt-1 text-xl font-bold tabular-nums text-primary-600 dark:text-primary-300" data-testid="rankings-my-rank">
                  #{{ data.me.rank }}
                  <span class="ml-1 text-xs font-normal text-gray-500 dark:text-dark-400">
                    / {{ data.total_participants.toLocaleString() }}
                  </span>
                </p>
              </div>
              <div>
                <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('rankings.columns.spend') }}</p>
                <p class="mt-1 font-mono font-semibold tabular-nums text-gray-900 dark:text-white">
                  {{ formatMoney(data.me.value) }}
                </p>
              </div>
              <div>
                <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('rankings.columns.requests') }}</p>
                <p class="mt-1 font-semibold tabular-nums text-gray-900 dark:text-white">
                  {{ data.me.requests.toLocaleString() }}
                </p>
              </div>
            </div>
          </div>
        </section>

        <!-- Period Tabs & Leaderboard -->
        <section class="card overflow-hidden">
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-200 px-4 py-3 dark:border-dark-700 sm:px-5">
            <nav class="flex flex-wrap gap-1.5" :aria-label="t('rankings.periodLabel')">
              <button
                v-for="period in periods"
                :key="period"
                type="button"
                class="rounded-lg px-3 py-1.5 text-sm font-medium transition-colors"
                :class="activePeriod === period
                  ? 'bg-primary-600 text-white shadow-sm'
                  : 'text-gray-600 hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-800'"
                :data-testid="`rankings-tab-${period}`"
                @click="selectPeriod(period)"
              >
                {{ periodLabel(period) }}
              </button>
            </nav>
            <div v-if="data" class="text-xs text-gray-500 dark:text-dark-400">
              <span>{{ data.start_date }} ~ {{ data.end_date }}</span>
              <span v-if="data.timezone" class="ml-2">({{ data.timezone }})</span>
            </div>
          </div>

          <div v-if="error" class="flex flex-wrap items-center justify-between gap-3 bg-rose-50/70 px-5 py-4 text-sm text-rose-700 dark:bg-rose-500/10 dark:text-rose-200" role="alert">
            <span>{{ error }}</span>
            <button type="button" class="underline" @click="loadRankings">{{ t('common.tryAgain') }}</button>
          </div>

          <div v-if="loading && !data" class="flex justify-center py-14">
            <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent" />
          </div>

          <RankingTable
            v-else-if="data"
            :items="data.items"
            :me="data.me"
            :show-amount="data.show_amount"
          />

          <div v-if="data?.updated_at" class="border-t border-gray-100 px-5 py-2.5 text-right text-xs text-gray-400 dark:border-dark-800 dark:text-dark-500">
            {{ t('rankings.updatedAt', { time: formatDateTime(data.updated_at) }) }}
          </div>
        </section>

        <p class="text-xs text-gray-500 dark:text-dark-400">
          {{ t('rankings.adminScopeNote') }}
        </p>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import RankingTable from '@/components/rankings/RankingTable.vue'
import { getSiteRankings, type RankingPeriod, type SiteRankingsResponse } from '@/api/rankings'
import { useAppStore } from '@/stores/app'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { formatDateTime } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'

const DEFAULT_PERIODS: RankingPeriod[] = ['today', 'yesterday', 'week', 'month']
const LIMIT_OPTIONS = [20, 50, 100] as const

const { t } = useI18n()
const appStore = useAppStore()

const activePeriod = ref<RankingPeriod>('month')
const activeLimit = ref<number>(20)
const data = ref<SiteRankingsResponse | null>(null)
const loading = ref(false)
const error = ref<string | null>(null)
let controller: AbortController | null = null

const disabled = computed(
  () => !resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.rankings)
)

const periods = computed<RankingPeriod[]>(() => {
  const available = data.value?.available_periods
  return available && available.length > 0 ? available : DEFAULT_PERIODS
})

function periodLabel(period: RankingPeriod): string {
  switch (period) {
    case 'today': return t('rankings.periods.today')
    case 'yesterday': return t('rankings.periods.yesterday')
    case 'week': return t('rankings.periods.week')
    case 'month': return t('rankings.periods.month')
  }
}

function formatMoney(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value)) return '—'
  return `$${value.toFixed(4)}`
}

function selectPeriod(period: RankingPeriod): void {
  if (period === activePeriod.value && data.value) return
  activePeriod.value = period
  void loadRankings()
}

function selectLimit(limit: number): void {
  if (limit === activeLimit.value && data.value) return
  activeLimit.value = limit
  void loadRankings()
}

async function loadRankings(): Promise<void> {
  if (disabled.value) return
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  error.value = null
  try {
    const resp = await getSiteRankings({ period: activePeriod.value, limit: activeLimit.value }, { signal: current.signal })
    if (controller !== current) return
    data.value = resp
  } catch (err) {
    if (current.signal.aborted) return
    error.value = extractApiErrorMessage(err, t('rankings.loadFailed'))
  } finally {
    if (controller === current) {
      loading.value = false
      controller = null
    }
  }
}

watch(disabled, (isDisabled, wasDisabled) => {
  if (isDisabled) {
    controller?.abort()
    controller = null
    loading.value = false
    return
  }
  if (wasDisabled && !data.value) {
    void loadRankings()
  }
})

onMounted(() => {
  void loadRankings()
})

onBeforeUnmount(() => {
  controller?.abort()
})
</script>
