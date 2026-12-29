<template>
  <AppLayout>
    <div class="space-y-6">
      <div v-if="loading && !stats" data-testid="summary-skeleton" role="status" :aria-label="t('common.loading')" class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div v-for="n in 4" :key="n" class="card h-36 space-y-4 p-6 motion-safe:animate-pulse" aria-hidden="true">
          <div class="h-4 w-24 rounded-lg bg-slate-900/[0.06] dark:bg-white/[0.08]" />
          <div class="h-8 w-32 rounded-lg bg-slate-900/[0.06] dark:bg-white/[0.08]" />
        </div>
      </div>
      <div v-if="error" class="card flex flex-wrap items-center justify-between gap-3 border border-rose-200/70 bg-rose-50/70 bg-none p-4 text-rose-800 dark:border-rose-400/20 dark:bg-rose-500/10 dark:text-rose-200" role="alert" data-testid="summary-error">
        <p>{{ t(error) }} <span v-if="stats">{{ t('dashboard.retainedSnapshot') }}</span></p>
        <button class="btn btn-secondary" :disabled="loading" @click="refresh(true)">{{ t('dashboard.retryLoad') }}</button>
      </div>
      <FirstRechargePromoBanner
        v-if="showFirstRechargeBanner && user?.first_recharge_promo"
        compact
        :eligible="user.first_recharge_promo.eligible"
        :expires-at="user.first_recharge_promo.expires_at"
        :server-time="user.first_recharge_promo.server_time"
        :max-percent="user.first_recharge_promo.max_percent"
        :validity-days="user.first_recharge_promo.validity_days"
      />
      <UserDashboardStats
        v-if="stats"
        :stats="stats"
        :balance="user?.balance || 0"
        :rebate-balance="user?.rebate_balance || 0"
        :rebate-next-expire-amount="user?.rebate_next_expire_amount || 0"
        :rebate-next-expire-at="user?.rebate_next_expire_at || null"
        :rebate-breakdown="user?.rebate_balance_breakdown ?? null"
        :is-simple="authStore.isSimpleMode"
        :rankings-enabled="rankingsEnabled"
        :platform-quotas="quotas"
      />
      <div v-if="quotaError" role="alert" class="card flex flex-wrap items-center justify-between gap-3 border border-rose-200/70 bg-rose-50/70 bg-none p-4 text-rose-800 dark:border-rose-400/20 dark:bg-rose-500/10 dark:text-rose-200" data-testid="quota-error">
        <p>{{ t('dashboard.quotaLoadError') }}</p>
        <button class="btn btn-secondary" :disabled="loadingQuotas" @click="loadQuotas()">{{ t('dashboard.retryLoad') }}</button>
      </div>

      <UserDashboardQuickActions
        :has-yesterday-rank="yesterdayRanks.length > 0"
        :rank-expanded="rankExpanded"
        @toggle-yesterday-rank="rankExpanded = !rankExpanded"
      />
      <section v-if="yesterdayRanks.length" v-show="rankExpanded" id="dashboard-yesterday-rank" :aria-label="t('usageDiscount.viewYesterday')" class="space-y-2">
        <PrivateUsageRankStrip v-for="rank in yesterdayRanks" :key="`${rank.group_id}:${rank.day}`" :snapshot="rank" />
      </section>
      <section :aria-label="t('dashboard.timeRange')" class="space-y-3">
        <div v-if="chartsError" role="alert" class="card flex flex-wrap items-center justify-between gap-3 border border-rose-200/70 bg-rose-50/70 bg-none p-4 text-rose-800 dark:border-rose-400/20 dark:bg-rose-500/10 dark:text-rose-200" data-testid="charts-error">
          <p>{{ t('dashboard.chartsLoadError') }} <span v-if="charts">{{ t('dashboard.retainedSnapshot') }}</span></p>
          <button class="btn btn-secondary" :disabled="loadingCharts" @click="loadCharts()">{{ t('dashboard.retryLoad') }}</button>
        </div>
        <UserDashboardCharts v-model:startDate="startDate" v-model:endDate="endDate" v-model:granularity="granularity" :loading="loadingCharts" :trend="charts?.trend || []" :models="charts?.models || []" @refresh="refreshAll" />
      </section>
      <div class="space-y-3">
          <div v-if="recentError" role="alert" class="card flex flex-wrap items-center justify-between gap-3 border border-rose-200/70 bg-rose-50/70 bg-none p-4 text-rose-800 dark:border-rose-400/20 dark:bg-rose-500/10 dark:text-rose-200" data-testid="recent-error">
            <p>{{ t('dashboard.recentLoadError') }} <span v-if="recent">{{ t('dashboard.retainedSnapshot') }}</span></p>
            <button class="btn btn-secondary" :disabled="loadingUsage" @click="loadRecent()">{{ t('dashboard.retryLoad') }}</button>
          </div>
          <UserDashboardRecentUsage v-if="!recentError || recent" :data="recent || []" :loading="loadingUsage" :start-date="startDate" :end-date="endDate" />
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { FeatureFlags, isFeatureFlagEnabled, resolveFeatureFlag } from '@/utils/featureFlags'
import { usageAPI } from '@/api/usage'
import { getMyPlatformQuotas } from '@/api/user'
import { useCustomerSummary } from '@/composables/useCustomerSummary'
import { useDashboardRequest } from '@/composables/useDashboardRequest'
import { formatDateLocalInput } from '@/utils/format'
import AppLayout from '@/components/layout/AppLayout.vue'
import PrivateUsageRankStrip from '@/components/user/dashboard/PrivateUsageRankStrip.vue'
import FirstRechargePromoBanner from '@/components/payment/FirstRechargePromoBanner.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardRecentUsage from '@/components/user/dashboard/UserDashboardRecentUsage.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'

const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const user = computed(() => authStore.user)
const showFirstRechargeBanner = computed(() =>
  !authStore.isSimpleMode &&
  Boolean(appStore.cachedPublicSettings) &&
  isFeatureFlagEnabled(FeatureFlags.payment) &&
  !appStore.cachedPublicSettings?.payment_balance_disabled &&
  Boolean(user.value?.first_recharge_promo?.eligible)
)
const rankingsEnabled = computed(() =>
  !authStore.isSimpleMode && resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.rankings)
)
const { stats, loading, error, refresh } = useCustomerSummary()
const rankExpanded = ref(false)
const yesterdayRanks = computed(() => (stats.value?.usage_discount_ranks ?? []).filter(rank => Number.isSafeInteger(rank.rank) && rank.rank > 0))
watch(() => user.value?.id, () => { rankExpanded.value = false }, { flush: 'sync' })
const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = ref(formatDateLocalInput(new Date()))
const granularity = ref('day')

const chartRequest = useDashboardRequest(async (signal) => {
  const params = { start_date: startDate.value, end_date: endDate.value }
  const [trend, models] = await Promise.all([
    usageAPI.getDashboardTrend({ ...params, granularity: granularity.value === 'hour' ? 'hour' : 'day' }, { signal }),
    usageAPI.getDashboardModels(params, { signal })
  ])
  return { trend: trend.trend ?? [], models: models.models ?? [] }
})
const { data: charts, loading: loadingCharts, error: chartsError, load: loadCharts } = chartRequest
const recentRequest = useDashboardRequest(async (signal) => {
  const result = await usageAPI.query({ start_date: startDate.value, end_date: endDate.value, page: 1, page_size: 5, sort_by: 'created_at', sort_order: 'desc' }, { signal })
  return result.items ?? []
})
const { data: recent, loading: loadingUsage, error: recentError, load: loadRecent } = recentRequest
const quotaRequest = useDashboardRequest(async () => (await getMyPlatformQuotas()).platform_quotas ?? [])
const { data: quotas, loading: loadingQuotas, error: quotaError, load: loadQuotas } = quotaRequest

function refreshAll() {
  void refresh(true)
  void authStore.refreshUser().catch(() => { /* Auth owns balance refresh; summary remains independent. */ })
  void loadCharts()
  void loadRecent()
  void loadQuotas()
}

watch([startDate, endDate], () => {
  if (!authStore.isAuthenticated) return
  // Previous range is no longer valid for the selected dates.
  void loadCharts(true)
  void loadRecent(true)
})
watch(granularity, () => { if (authStore.isAuthenticated) void loadCharts(true) })
watch([() => user.value?.id, () => authStore.isAuthenticated], () => {
  chartRequest.reset()
  recentRequest.reset()
  quotaRequest.reset()
  if (!authStore.isAuthenticated) return
  void refresh()
  void loadCharts()
  void loadRecent()
  void loadQuotas()
}, { immediate: true, flush: 'sync' })
</script>
