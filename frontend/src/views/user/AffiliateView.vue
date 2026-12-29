<template>
  <AppLayout>
    <div class="space-y-6" data-testid="affiliate-page">
      <div v-if="loading" class="flex justify-center py-12">
        <div
          class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
        ></div>
      </div>

      <template v-else-if="detail">
        <!-- Key Stats: Strictly Separating Cash Balance vs Rebate Balance & Expiry -->
        <div v-if="showRebateWallet" :class="['grid gap-4 sm:grid-cols-2', showRechargeRebate ? 'lg:grid-cols-5' : 'lg:grid-cols-2']">
          <div class="card p-5" data-testid="affiliate-cash-balance-card">
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.rebateWallet.cashBalance') }}</p>
            <p class="mt-2 font-mono text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">
              {{ formatCurrency(cashBalance) }}
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
              {{ t('affiliate.rebateWallet.cashBalanceHint') }}
            </p>
          </div>

          <div class="card border border-emerald-200/80 p-5 dark:border-emerald-800/50" data-testid="affiliate-rebate-balance-card">
            <p class="flex items-center gap-1.5 text-sm font-medium text-emerald-700 dark:text-emerald-300">
              <Icon name="gift" size="sm" />
              <span>{{ t('affiliate.rebateWallet.rebateBalance') }}</span>
            </p>
            <p class="mt-2 font-mono text-2xl font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
              {{ formatCurrency(rebateBalance) }}
            </p>
            <p v-if="showRebateBreakdown" class="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[11px] text-emerald-700/85 dark:text-emerald-200/85" data-testid="affiliate-rebate-breakdown">
              <span>{{ t('common.rebateBreakdownAffiliate') }}: {{ formatCurrency(rebateBreakdown.affiliate) }}</span>
              <span>{{ t('common.rebateBreakdownFirstRecharge') }}: {{ formatCurrency(rebateBreakdown.first_recharge) }}</span>
            </p>
            <p v-if="nextExpireAt" class="mt-1 text-xs font-medium text-amber-600 dark:text-amber-400" data-testid="affiliate-next-expire">
              {{ t('affiliate.rebateWallet.nextExpire', { amount: formatCurrency(nextExpireAmount), time: formatDateTime(nextExpireAt) }) }}
            </p>
            <p v-else class="mt-1 text-xs text-gray-400 dark:text-dark-500">
              {{ t('affiliate.rebateWallet.nonWithdrawableHint') }}
            </p>
            <p v-if="rebateFrozenBalance > 0" class="mt-1 text-xs text-amber-600 dark:text-amber-400">
              {{ t('affiliate.stats.frozenQuota') }}: {{ formatCurrency(rebateFrozenBalance) }}
            </p>
          </div>

          <div v-if="showRechargeRebate" class="card p-5">
            <p class="flex items-center gap-1.5 text-sm text-gray-500 dark:text-dark-400">
              <Icon name="dollar" size="sm" class="text-primary-500" />
              {{ t('affiliate.stats.rebateRate') }}
            </p>
            <p class="mt-2 text-2xl font-semibold tabular-nums text-primary-600 dark:text-primary-400">
              {{ formattedRebateRate }}<span class="ml-0.5 text-base font-medium">%</span>
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
              {{ detail.rebate_unlimited !== false ? t('affiliate.tiers.unlimitedBadge') : t('affiliate.stats.rebateRateHint') }}
            </p>
          </div>

          <div v-if="showRechargeRebate" class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.stats.invitedUsers') }}</p>
            <p class="mt-2 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white" data-testid="affiliate-invited-count">
              {{ formatCount(detail.aff_count) }}
            </p>
            <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
              {{ t('affiliate.stats.qualifiedUsers', { count: formatCount(qualifiedInviteCount) }) }}
            </p>
          </div>

          <div v-if="showRechargeRebate" class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.stats.totalQuota') }}</p>
            <p class="mt-2 font-mono text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">
              {{ formatCurrency(rebateHistoryTotal) }}
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
              {{ t('affiliate.stats.usedAndExpired', { used: formatCurrency(rebateUsedTotal), expired: formatCurrency(rebateExpiredTotal) }) }}
            </p>
          </div>
        </div>

        <!-- Refund clawback offset warning if any -->
        <div
          v-if="showRebateWallet && rebateDebtAmount > 0"
          role="status"
          class="rounded-xl border border-amber-300/80 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-700/60 dark:bg-amber-900/25 dark:text-amber-200"
          data-testid="affiliate-debt-banner"
        >
          {{ t('affiliate.transfer.debt', { amount: formatCurrency(rebateDebtAmount) }) }}
        </div>

        <!-- Tier Progress Card -->
        <AffiliateTierProgress
          v-if="showRechargeRebate"
          :tiers="effectiveTiers"
          :next-tier="detail.next_tier ?? null"
          :qualified-count="qualifiedInviteCount"
          :effective-rate="detail.effective_rebate_rate_percent"
          :tier-qualification="tierQualification"
          :rebate-rate-custom="detail.rebate_rate_custom"
          :unlimited="detail.rebate_unlimited !== false"
        />

        <!-- Invite Code & Link Card -->
        <div v-if="showRechargeRebate || showAgentPanel" class="card p-6">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div>
              <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t(showAgentPanel ? 'agentReseller.title' : 'affiliate.title') }}</h3>
              <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t(showAgentPanel ? 'agentReseller.description' : 'affiliate.description') }}</p>
            </div>
            <span
              v-if="showRechargeRebate"
              class="rounded-full bg-amber-100 px-2.5 py-1 text-xs font-medium text-amber-800 dark:bg-amber-900/30 dark:text-amber-200"
            >
              {{ t('affiliate.rebateWallet.nonWithdrawableBadge') }}
            </span>
          </div>

          <div class="mt-5 grid gap-4 md:grid-cols-2">
            <div class="space-y-2">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('affiliate.yourCode') }}</p>
              <div class="flex flex-col items-stretch gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900 sm:flex-row sm:items-center">
                <code class="min-w-0 break-all text-sm font-semibold text-gray-900 dark:text-white sm:flex-1 sm:truncate">{{ detail.aff_code }}</code>
                <button class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0" @click="copyCode">
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyCode') }}</span>
                </button>
              </div>
            </div>

            <div class="space-y-2">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('affiliate.inviteLink') }}</p>
              <div class="flex flex-col items-stretch gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900 sm:flex-row sm:items-center">
                <code class="min-w-0 break-all text-sm text-gray-700 dark:text-gray-300 sm:flex-1 sm:truncate">{{ inviteLink }}</code>
                <button class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0" @click="copyInviteLink">
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyLink') }}</span>
                </button>
              </div>
            </div>
          </div>

          <div v-if="showRechargeRebate" class="mt-5 rounded-xl border border-primary-200 bg-primary-50 p-4 dark:border-primary-900/40 dark:bg-primary-900/20">
            <p class="text-sm font-medium text-primary-800 dark:text-primary-200">{{ t('affiliate.tips.title') }}</p>
            <ul class="mt-2 space-y-1 text-sm text-primary-700 dark:text-primary-300">
              <li>1. {{ t('affiliate.tips.line1') }}</li>
              <li>2. {{ t('affiliate.tips.line2', { rate: `${formattedRebateRate}%` }) }}</li>
              <li>3. {{ t('affiliate.tips.line3', { days: validityDays }) }}</li>
              <li>4. {{ t('affiliate.tips.line4') }}</li>
            </ul>
          </div>
        </div>

        <!-- Per-batch Expiration Table -->
        <AffiliateBatchTable
          v-if="showRebateWallet"
          :batches="detail.batches ?? []"
          :validity-days="validityDays"
        />

        <!-- Invited Friends List -->
        <div class="card p-6">
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('affiliate.invitees.title') }}</h3>
          <div v-if="detail.invitees.length === 0" class="mt-4 rounded-xl border border-dashed border-gray-300 p-6 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-dark-400">
            {{ t('affiliate.invitees.empty') }}
          </div>
          <div v-else class="mt-4 overflow-x-auto">
            <table class="w-full min-w-[640px] text-left text-sm">
              <thead>
                <tr class="border-b border-gray-200 text-gray-500 dark:border-dark-700 dark:text-dark-400">
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.email') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.username') }}</th>
                  <th v-if="showRechargeRebate" class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.status') }}</th>
                  <th v-if="showRechargeRebate" class="px-3 py-2 text-right font-medium">{{ t('affiliate.invitees.columns.rebate') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.joinedAt') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in detail.invitees"
                  :key="item.user_id"
                  class="border-b border-gray-100 last:border-b-0 dark:border-dark-800"
                >
                  <td class="px-3 py-3 text-gray-900 dark:text-white">{{ item.email || '-' }}</td>
                  <td class="px-3 py-3 text-gray-700 dark:text-gray-300">{{ item.username || '-' }}</td>
                  <td v-if="showRechargeRebate" class="px-3 py-3">
                    <span
                      v-if="item.qualified === true || tierQualification === 'registered'"
                      class="inline-flex rounded-full bg-emerald-100 px-2 py-0.5 text-xs font-medium text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-200"
                    >
                      {{ t('affiliate.invitees.qualified') }}
                    </span>
                    <span
                      v-else
                      class="inline-flex rounded-full bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300"
                    >
                      {{ t('affiliate.invitees.pendingFirstRecharge') }}
                    </span>
                  </td>
                  <td v-if="showRechargeRebate" class="px-3 py-3 text-right font-mono font-medium text-emerald-600 dark:text-emerald-400">
                    {{ formatCurrency(item.total_rebate) }}
                  </td>
                  <td class="px-3 py-3 text-gray-700 dark:text-gray-300">{{ formatDateTime(item.created_at) || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <!-- Independent Agent Reseller Panel (preserved untouched) -->
        <section v-if="showAgentPanel" class="card space-y-5 p-6">
          <div class="flex flex-wrap items-end justify-between gap-3">
            <div><h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('agentReseller.title') }}</h3><p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('agentReseller.description') }}</p></div>
            <div class="flex flex-wrap gap-4 text-sm"><span>{{ t('agentReseller.total') }} <b>{{ formatCurrency(agentTotals.commission) }}</b></span><span>{{ t('agentReseller.pending') }} <b>{{ formatCurrency(agentTotals.pending) }}</b></span><span>{{ t('agentReseller.settled') }} <b>{{ formatCurrency(agentTotals.settled) }}</b></span></div>
          </div>
          <div class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-700">
            <table class="min-w-[690px] w-full text-sm"><thead><tr class="bg-gray-50 text-left text-xs text-gray-500 dark:bg-dark-800"><th class="p-3">{{ t('agentReseller.group') }}</th><th class="p-3">{{ t('agentReseller.purchase') }}</th><th class="p-3">{{ t('agentReseller.sell') }}</th><th class="p-3">{{ t('agentReseller.customerCharge') }}</th><th class="p-3">{{ t('agentReseller.profit') }}</th><th class="p-3"></th></tr></thead><tbody><tr v-for="rate in agentRates" :key="rate.group_id" class="border-t border-gray-100 dark:border-dark-700"><td class="p-3">{{ rate.group_name }}</td><td class="p-3">{{ rate.purchase_multiplier }}</td><td class="p-3"><input v-model.number="sellDrafts[rate.group_id]" class="input w-32" type="number" min="0" max="100" step="0.000001" /></td><td class="p-3">{{ Number(sellDrafts[rate.group_id] ?? rate.sell_multiplier) }} × B</td><td class="p-3 text-emerald-600">{{ Number((Number(sellDrafts[rate.group_id] ?? rate.sell_multiplier)-rate.purchase_multiplier).toFixed(6)) }} × B</td><td class="p-3"><button class="btn btn-secondary btn-sm" :disabled="savingAgent || !rate.enabled || !agentEditingEnabled" @click="saveAgentRate(rate.group_id)">{{ savingAgent ? t('common.saving') : t('common.save') }}</button></td></tr><tr v-if="agentRates.length===0"><td colspan="6" class="p-6 text-center text-gray-400">{{ t('agentReseller.noGroups') }}</td></tr></tbody></table>
          </div>
          <p class="text-xs text-gray-500">{{ t('agentReseller.formula') }}</p>
          <div class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-700"><table class="min-w-[720px] w-full text-sm"><thead><tr class="bg-gray-50 text-left text-xs text-gray-500 dark:bg-dark-800"><th class="p-3">{{ t('agentReseller.time') }}</th><th class="p-3">{{ t('agentReseller.customer') }}</th><th class="p-3">{{ t('agentReseller.group') }}</th><th class="p-3">{{ t('agentReseller.customerCharge') }}</th><th class="p-3">{{ t('agentReseller.profit') }}</th><th class="p-3">{{ t('agentReseller.status') }}</th></tr></thead><tbody><tr v-for="entry in agentLedger" :key="entry.id" class="border-t border-gray-100 dark:border-dark-700"><td class="p-3 whitespace-nowrap">{{ formatDateTime(entry.created_at) }}</td><td class="p-3">{{ entry.user_email || `#${entry.user_id}` }}</td><td class="p-3">{{ entry.group_name }}</td><td class="p-3">{{ formatCurrency(entry.actual_cost) }}</td><td class="p-3" :class="entry.commission_amount<0?'text-red-600':'text-emerald-600'">{{ formatCurrency(entry.commission_amount) }}</td><td class="p-3">{{ entry.kind==='refund'?t('agentReseller.reversal'):entry.settlement_status==='settled'?t('agentReseller.settled'):t('agentReseller.pending') }}</td></tr><tr v-if="agentLedger.length===0"><td colspan="6" class="p-6 text-center text-gray-400">{{ t('agentReseller.noLedger') }}</td></tr></tbody></table></div>
          <button class="btn btn-secondary" :disabled="savingAgent || !agentLedger.length" @click="loadMoreLedger">{{ t('agentReseller.loadMore') }}</button>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import AffiliateTierProgress from '@/components/affiliate/AffiliateTierProgress.vue'
import AffiliateBatchTable from '@/components/affiliate/AffiliateBatchTable.vue'
import userAPI from '@/api/user'
import type { AffiliateRebateTier, AffiliateTierQualification, UserAffiliateDetail } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { formatDateTime } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { AgentGroupRate, AgentUsageSettlement } from '@/api/user'

const DEFAULT_FALLBACK_TIERS: AffiliateRebateTier[] = [
  { min_invites: 1, max_invites: 5, rate_percent: 3 },
  { min_invites: 6, max_invites: 20, rate_percent: 5 },
  { min_invites: 21, max_invites: null, rate_percent: 7 },
]

const formatCurrency = (value: number) => `$${Number(value ?? 0).toFixed(4)}`

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()

const loading = ref(true)
const detail = ref<UserAffiliateDetail | null>(null)
const showRechargeRebate = computed(() => appStore.cachedPublicSettings?.affiliate_enabled !== false)
const showAgentPanel = computed(() => detail.value?.is_agent === true)
const agentEditingEnabled = computed(() => appStore.cachedPublicSettings?.agent_reseller_enabled === true)
const agentRates = ref<AgentGroupRate[]>([])
const agentLedger = ref<AgentUsageSettlement[]>([])
const agentTotals = ref({ commission: 0, pending: 0, settled: 0 })
const sellDrafts = reactive<Record<number, number>>({})
const savingAgent = ref(false)

const cashBalance = computed(() => Number(detail.value?.balance ?? authStore.user?.balance ?? 0))
const rebateBalance = computed(() => Number(detail.value?.rebate_balance ?? detail.value?.aff_quota ?? 0))
const rebateFrozenBalance = computed(() => Number(detail.value?.rebate_frozen_balance ?? detail.value?.aff_frozen_quota ?? 0))
const rebateBreakdown = computed(() => ({
  affiliate: Number(detail.value?.rebate_balance_breakdown?.affiliate ?? authStore.user?.rebate_balance_breakdown?.affiliate ?? 0),
  first_recharge: Number(detail.value?.rebate_balance_breakdown?.first_recharge ?? authStore.user?.rebate_balance_breakdown?.first_recharge ?? 0),
}))
const showRebateBreakdown = computed(() => rebateBreakdown.value.first_recharge > 0)
const rebateDebtAmount = computed(() => Number(detail.value?.rebate_debt_amount ?? 0))
const showRebateWallet = computed(() =>
  showRechargeRebate.value ||
  rebateBalance.value > 0 ||
  rebateFrozenBalance.value > 0 ||
  rebateDebtAmount.value > 0 ||
  (detail.value?.batches?.length ?? 0) > 0
)
const rebateHistoryTotal = computed(() => Number(detail.value?.rebate_history_total ?? detail.value?.aff_history_quota ?? 0))
const rebateUsedTotal = computed(() => Number(detail.value?.rebate_used_total ?? 0))
const rebateExpiredTotal = computed(() => Number(detail.value?.rebate_expired_total ?? 0))
const nextExpireAmount = computed(() => Number(detail.value?.rebate_next_expire_amount ?? 0))
const nextExpireAt = computed(() => detail.value?.rebate_next_expire_at ?? null)
const validityDays = computed(() =>
  detail.value?.rebate_validity_days ??
  appStore.cachedPublicSettings?.affiliate_rebate_validity_days ??
  appStore.cachedPublicSettings?.affiliate_validity_days ??
  60
)
const tierQualification = computed<AffiliateTierQualification>(() =>
  detail.value?.tier_qualification ??
  appStore.cachedPublicSettings?.affiliate_tier_qualification ??
  'paid'
)
const qualifiedInviteCount = computed(() =>
  detail.value?.qualified_invite_count ?? detail.value?.aff_count ?? 0
)
const effectiveTiers = computed<AffiliateRebateTier[]>(() => {
  if (detail.value?.tiers && detail.value.tiers.length > 0) return detail.value.tiers
  const pub = appStore.cachedPublicSettings?.affiliate_rebate_tiers ?? appStore.cachedPublicSettings?.affiliate_tiers
  if (pub && pub.length > 0) return pub
  return DEFAULT_FALLBACK_TIERS
})

const inviteLink = computed(() => {
  if (!detail.value) return ''
  if (typeof window === 'undefined') return `/register?aff=${encodeURIComponent(detail.value.aff_code)}`
  return `${window.location.origin}/register?aff=${encodeURIComponent(detail.value.aff_code)}`
})

const formattedRebateRate = computed(() => {
  const v = detail.value?.effective_rebate_rate_percent ?? 0
  const rounded = Math.round(v * 100) / 100
  return Number.isInteger(rounded) ? String(rounded) : rounded.toString()
})

function formatCount(value: number): string {
  return value.toLocaleString()
}

async function loadAffiliateDetail(silent = false): Promise<void> {
  if (!silent) {
    loading.value = true
  }
  try {
    detail.value = await userAPI.getAffiliateDetail()
    if (detail.value.is_agent) await loadAgentData()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.loadFailed')))
  } finally {
    if (!silent) {
      loading.value = false
    }
  }
}

async function loadAgentData(): Promise<void> {
  try {
    const [rates, ledger, totals] = await Promise.all([
      userAPI.getMyAgentGroupRates(),
      userAPI.getMyAgentSettlements(),
      userAPI.getMyAgentTotals(),
    ])
    agentRates.value = rates
    agentLedger.value = ledger
    agentTotals.value = totals
    for (const rate of rates) sellDrafts[rate.group_id] = rate.sell_multiplier
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('agentReseller.loadFailed')))
  }
}

async function loadMoreLedger(): Promise<void> {
  const last = agentLedger.value.at(-1)
  if (!last || savingAgent.value) return
  savingAgent.value = true
  try {
    agentLedger.value.push(...await userAPI.getMyAgentSettlements(100, last.id))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('agentReseller.loadFailed')))
  } finally {
    savingAgent.value = false
  }
}

async function saveAgentRate(groupId: number): Promise<void> {
  if (savingAgent.value) return
  savingAgent.value = true
  try {
    await userAPI.updateMyAgentSellMultiplier(groupId, Number(sellDrafts[groupId]))
    appStore.showSuccess(t('agentReseller.saved'))
    await loadAgentData()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('agentReseller.saveFailed')))
  } finally {
    savingAgent.value = false
  }
}

async function copyCode(): Promise<void> {
  if (!detail.value?.aff_code) return
  await copyToClipboard(detail.value.aff_code, t('affiliate.codeCopied'))
}

async function copyInviteLink(): Promise<void> {
  if (!inviteLink.value) return
  await copyToClipboard(inviteLink.value, t('affiliate.linkCopied'))
}

onMounted(() => {
  void loadAffiliateDetail()
})
</script>
