<template>
  <AppLayout>
    <div class="mx-auto max-w-5xl space-y-8 py-2 sm:py-5" data-testid="billing-page">
      <div class="flex items-center gap-2">
        <h1 class="text-2xl font-semibold tracking-tight text-gray-900 dark:text-white">{{ t('billing.title') }}</h1>
        <NewFeatureBadge v-if="authStore.isAdmin" :notice-id="NEW_FEATURE_NOTICES.customerBilling" :user-id="authStore.user?.id" />
      </div>
      <p v-if="authStore.isSimpleMode" class="card p-5" role="status">{{ t('billing.simpleMode') }}</p>
      <template v-else>
        <section :aria-label="t('billing.management')">
          <header class="mb-4 flex items-center justify-between gap-3">
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('billing.management') }}</h2>
            <RouterLink class="text-sm text-gray-500 hover:text-primary-600 dark:text-dark-300" to="/usage">{{ t('billing.usage') }}</RouterLink>
          </header>
          <div class="card overflow-hidden">
            <div class="p-5 sm:p-6">
              <div class="flex flex-wrap items-start justify-between gap-5">
                <div>
                  <h3 class="font-semibold text-gray-900 dark:text-white">{{ t('billing.balance') }}</h3>
                  <p class="mt-2 text-sm text-gray-500 dark:text-dark-300">{{ t('billing.description') }}</p>
                </div>
                <div class="min-w-0 sm:text-right">
                  <p class="break-words font-mono text-3xl font-semibold tracking-tight text-gray-900 dark:text-white sm:text-4xl" data-testid="billing-balance">{{ balance }}</p>
                  <p class="mt-2 text-sm text-gray-500 dark:text-dark-300">{{ t('billing.todayCost') }} <span class="font-mono tabular-nums" data-testid="billing-today">{{ stats ? formatCost(stats.today_actual_cost) : '—' }}</span></p>
                </div>
              </div>
              <dl v-if="authStore.user?.frozen_balance" class="mt-5 flex flex-wrap gap-x-6 gap-y-2 text-sm text-gray-500 dark:text-dark-300">
                <div class="flex gap-2"><dt>{{ t('billing.frozen') }}</dt><dd class="font-mono" data-testid="billing-frozen">{{ frozenBalance }}</dd></div>
                <div class="flex gap-2"><dt>{{ t('billing.total') }}</dt><dd class="font-mono" data-testid="billing-total">{{ totalBalance }}</dd></div>
              </dl>
              <div
                v-if="showRebateSection"
                class="mt-5 flex flex-wrap items-center justify-between gap-4 rounded-xl border border-emerald-200/80 bg-emerald-50/60 px-4 py-3.5 dark:border-emerald-800/50 dark:bg-emerald-950/25"
                data-testid="billing-rebate-card"
              >
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-sm font-semibold text-emerald-800 dark:text-emerald-200">{{ t('common.rebateBalance') }}</span>
                    <span class="rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-200">
                      {{ t('affiliate.rebateWallet.nonWithdrawableBadge') }}
                    </span>
                  </div>
                  <p v-if="rebateNextExpireAt" class="mt-1 text-xs font-medium text-amber-700 dark:text-amber-300" data-testid="billing-rebate-expire">
                    {{ t('common.rebateNextExpire', { amount: formatMoney(rebateNextExpireAmount), time: formatDateTime(rebateNextExpireAt) }) }}
                  </p>
                  <p v-else class="mt-1 text-xs text-emerald-700/80 dark:text-emerald-300/80">
                    {{ t('affiliate.rebateWallet.nonWithdrawableHint') }}
                  </p>
                  <p v-if="showRebateBreakdown" class="mt-1 flex flex-wrap gap-x-4 gap-y-0.5 text-[11px] text-emerald-800/80 dark:text-emerald-200/80">
                    <span>{{ t('common.rebateBreakdownAffiliate') }}: {{ formatMoney(rebateBreakdown.affiliate) }}</span>
                    <span>{{ t('common.rebateBreakdownFirstRecharge') }}: {{ formatMoney(rebateBreakdown.first_recharge) }}</span>
                  </p>
                </div>
                <div class="flex items-center gap-4">
                  <span class="font-mono text-2xl font-semibold tabular-nums text-emerald-700 dark:text-emerald-300" data-testid="billing-rebate-balance">
                    {{ formatMoney(rebateBalance) }}
                  </span>
                  <RouterLink to="/affiliate" class="btn btn-secondary btn-sm shrink-0">
                    {{ t('affiliate.rebateWallet.viewDetails') }}
                  </RouterLink>
                </div>
              </div>
              <div class="mt-6 border-t border-gray-100 pt-5 dark:border-dark-700">
                <h3 class="mb-3 text-sm text-gray-500 dark:text-dark-300">{{ t('billing.actions') }}</h3>
                <nav class="grid gap-3 sm:grid-cols-2" :aria-label="t('billing.actions')">
                  <RouterLink v-if="canRecharge" class="billing-option" to="/purchase?tab=recharge" data-testid="billing-recharge">
                    <span class="billing-option-icon bg-primary-50 text-primary-600 dark:bg-primary-900/20 dark:text-primary-400"><Icon name="creditCard" size="lg" /></span>
                    <span class="min-w-0 flex-1"><span class="billing-option-title">{{ t('billing.recharge') }}</span><span class="billing-option-description">{{ t('billing.rechargeHint') }}</span></span>
                    <Icon name="arrowRight" size="md" class="shrink-0 text-gray-400" />
                  </RouterLink>
                  <RouterLink class="billing-option" to="/billing?tab=redeem" data-testid="billing-redeem">
                    <span class="billing-option-icon bg-purple-50 text-purple-600 dark:bg-purple-900/20 dark:text-purple-400"><Icon name="gift" size="lg" /></span>
                    <span class="min-w-0 flex-1"><span class="billing-option-title">{{ t('billing.redeemAction') }}</span><span class="billing-option-description">{{ t('billing.redeemHint') }}</span></span>
                    <Icon name="arrowRight" size="md" class="shrink-0 text-gray-400" />
                  </RouterLink>
                </nav>
              </div>
              <div v-if="subscriptionsEnabled" class="mt-5 flex flex-wrap gap-x-5 gap-y-2 text-sm">
                <RouterLink class="text-gray-600 hover:text-primary-600 dark:text-dark-300" to="/subscriptions" data-testid="billing-subscriptions">{{ t('billing.subscriptions') }}</RouterLink>
                <RouterLink v-if="paymentEnabled" class="text-gray-600 hover:text-primary-600 dark:text-dark-300" to="/purchase?tab=subscription" data-testid="billing-buy-subscription">{{ t('billing.buySubscription') }}</RouterLink>
              </div>
              <div v-if="summaryError" role="alert" class="mt-4 flex items-center justify-between gap-3 text-sm text-red-600 dark:text-red-400">
                <span>{{ t(summaryError) }}</span>
                <button class="underline" :disabled="summaryLoading" @click="refreshSummary(true)">{{ t('common.tryAgain') }}</button>
              </div>
              <div v-if="balanceError" class="mt-4 flex items-center justify-between gap-3 text-sm text-red-600 dark:text-red-400">
                <p role="alert">{{ t('billing.balanceError') }}</p>
                <button class="underline" :disabled="refreshing" @click="refreshBalance(true)">{{ t('common.refresh') }}</button>
              </div>
            </div>
          </div>
        </section>
        <section class="min-w-0" :aria-label="t('billing.records')">
          <nav class="mb-5 flex flex-wrap gap-6 border-b border-gray-200 dark:border-dark-700" :aria-label="t('billing.records')">
            <RouterLink v-for="tab in tabs" :key="tab.key" class="border-b-2 pb-3 text-sm font-medium transition-colors" :class="activeTab === tab.key ? 'border-primary-600 text-gray-900 dark:border-primary-400 dark:text-white' : 'border-transparent text-gray-500 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'" :to="{ path: '/billing', query: { tab: tab.key } }" :aria-current="activeTab === tab.key ? 'page' : undefined" :data-testid="`billing-tab-${tab.key}`">{{ tab.label }}</RouterLink>
          </nav>
          <UserOrdersView v-if="activeTab === 'orders' && paymentEnabled" :key="`orders-${authStore.user?.id}`" embedded />
          <RedeemView v-else :key="`redeem-${authStore.user?.id}`" embedded />
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import NewFeatureBadge from '@/components/common/NewFeatureBadge.vue'
import { NEW_FEATURE_NOTICES } from '@/constants/newFeatureNotices'
import { useCustomerSummary } from '@/composables/useCustomerSummary'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { formatDateTime } from '@/utils/format'

const UserOrdersView = defineAsyncComponent(() => import('./UserOrdersView.vue'))
const RedeemView = defineAsyncComponent(() => import('./RedeemView.vue'))
const { t } = useI18n()
const route = useRoute()
const authStore = useAuthStore()
const appStore = useAppStore()
const { stats, loading: summaryLoading, error: summaryError, refresh: refreshSummary } = useCustomerSummary()
const paymentEnabled = computed(() => appStore.cachedPublicSettings?.payment_enabled === true)
const subscriptionsEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.subscription))
const canRecharge = computed(() => paymentEnabled.value && appStore.cachedPublicSettings?.payment_balance_disabled !== true)
const formatMoney = (value: number | undefined) => typeof value === 'number' && Number.isFinite(value) ? `$${value.toFixed(2)}` : '—'
const formatCost = (value: number | undefined) => typeof value === 'number' && Number.isFinite(value) ? `$${value.toFixed(4)}` : '—'
const balance = computed(() => formatMoney(authStore.user?.balance))
const frozenBalance = computed(() => formatMoney(authStore.user ? authStore.user.frozen_balance ?? 0 : undefined))
const totalBalance = computed(() => formatMoney(authStore.user ? authStore.user.balance + (authStore.user.frozen_balance ?? 0) : undefined))
const rebateBalance = computed(() => Number(authStore.user?.rebate_balance ?? 0))
const rebateNextExpireAmount = computed(() => Number(authStore.user?.rebate_next_expire_amount ?? 0))
const rebateNextExpireAt = computed(() => authStore.user?.rebate_next_expire_at ?? null)
const rebateBreakdown = computed(() => ({
  affiliate: Number(authStore.user?.rebate_balance_breakdown?.affiliate ?? 0),
  first_recharge: Number(authStore.user?.rebate_balance_breakdown?.first_recharge ?? 0),
}))
const showRebateBreakdown = computed(() => rebateBreakdown.value.first_recharge > 0)
const showRebateSection = computed(
  () => appStore.cachedPublicSettings?.affiliate_enabled === true || rebateBalance.value > 0 || Boolean(rebateNextExpireAt.value)
)
const tabs = computed(() => [
  ...(paymentEnabled.value ? [{ key: 'orders', label: t('billing.orders') }] : []),
  { key: 'redeem', label: t('billing.redeem') },
])
const activeTab = computed(() => route.query.tab === 'redeem' || !paymentEnabled.value ? 'redeem' : 'orders')
const refreshing = ref(false)
const balanceError = ref(false)
async function refreshBalance(force = false) {
  if (refreshing.value || !authStore.user || authStore.isSimpleMode) return
  refreshing.value = true
  balanceError.value = false
  try { await authStore.refreshUser() } catch { balanceError.value = true } finally {
    await refreshSummary(force)
    refreshing.value = false
  }
}
onMounted(() => refreshBalance())
</script>

<style scoped>
.billing-option {
  @apply flex min-w-0 items-center gap-3 rounded-xl border p-4 transition-all duration-200 hover:-translate-y-0.5 hover:border-primary-500/35;
  background-color: var(--glass-card-bg);
  border-color: var(--glass-hairline);
  box-shadow: var(--glass-highlight), 0 1px 2px rgb(15 23 42 / 0.04);
}
.billing-option-icon { @apply flex h-10 w-10 shrink-0 items-center justify-center rounded-lg; }
.billing-option-title { @apply block font-semibold text-gray-900 dark:text-white; }
.billing-option-description { @apply mt-1 block text-sm text-gray-500 dark:text-dark-300; }
</style>
