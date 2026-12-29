<template>
  <section class="card p-6" data-testid="affiliate-batch-table">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h3 class="text-base font-semibold text-gray-900 dark:text-white">
          {{ t('affiliate.batches.title') }}
        </h3>
        <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
          {{ t('affiliate.batches.description', { days: validityDays }) }}
        </p>
      </div>
      <span class="rounded-full bg-amber-100 px-2.5 py-1 text-xs font-medium text-amber-800 dark:bg-amber-900/30 dark:text-amber-200">
        {{ t('affiliate.rebateWallet.nonWithdrawableBadge') }}
      </span>
    </div>

    <div v-if="batches.length === 0" class="mt-4 rounded-xl border border-dashed border-gray-300 p-6 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-dark-400">
      {{ t('affiliate.batches.empty') }}
    </div>

    <div v-else class="mt-4 overflow-x-auto">
      <table class="w-full min-w-[780px] text-left text-sm">
        <thead>
          <tr class="border-b border-gray-200 text-xs font-medium text-gray-500 dark:border-dark-700 dark:text-dark-400">
            <th class="px-3 py-2.5">{{ t('affiliate.batches.columns.createdAt') }}</th>
            <th class="px-3 py-2.5">{{ t('affiliate.batches.columns.source') }}</th>
            <th class="px-3 py-2.5 text-right">{{ t('affiliate.batches.columns.rate') }}</th>
            <th class="px-3 py-2.5 text-right">{{ t('affiliate.batches.columns.initial') }}</th>
            <th class="px-3 py-2.5 text-right">{{ t('affiliate.batches.columns.remaining') }}</th>
            <th class="px-3 py-2.5">{{ t('affiliate.batches.columns.expiresAt') }}</th>
            <th class="px-3 py-2.5">{{ t('affiliate.batches.columns.status') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
          <tr v-for="batch in batches" :key="batch.id">
            <td class="whitespace-nowrap px-3 py-3 text-gray-700 dark:text-gray-300">
              {{ formatDateTime(batch.created_at) || '-' }}
            </td>
            <td class="px-3 py-3 text-gray-800 dark:text-gray-200">
              <span
                v-if="batch.source_type === 'first_recharge_bonus'"
                class="inline-flex rounded-full bg-orange-100 px-2 py-0.5 text-xs font-medium text-orange-800 dark:bg-orange-900/40 dark:text-orange-200"
              >
                {{ sourceLabel(batch.source_type) }}
              </span>
              <span v-else>{{ sourceLabel(batch.source_type) }}</span>
              <span v-if="batch.invitee_label" class="ml-1.5 text-xs text-gray-500 dark:text-dark-400">
                ({{ batch.invitee_label }})
              </span>
            </td>
            <td class="px-3 py-3 text-right tabular-nums text-gray-700 dark:text-gray-300">
              {{ formatRate(batch.rate_percent) }}%
            </td>
            <td class="px-3 py-3 text-right font-mono tabular-nums text-gray-700 dark:text-gray-300">
              {{ formatMoney(batch.initial_amount) }}
            </td>
            <td class="px-3 py-3 text-right font-mono font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
              {{ formatMoney(batch.remaining_amount) }}
            </td>
            <td class="whitespace-nowrap px-3 py-3">
              <div class="flex flex-col">
                <span class="text-xs font-medium" :class="expiryTextClass(batch)">
                  {{ formatDateTime(batch.expires_at) || '-' }}
                </span>
                <span v-if="batch.status === 'active' && expiryCountdownText(batch)" class="text-[11px]" :class="expiryTextClass(batch)">
                  {{ expiryCountdownText(batch) }}
                </span>
                <span v-if="isFrozen(batch)" class="text-[11px] text-amber-600 dark:text-amber-400">
                  {{ t('affiliate.batches.frozenUntil', { time: formatDateTime(batch.frozen_until!) }) }}
                </span>
              </div>
            </td>
            <td class="px-3 py-3">
              <span class="inline-flex rounded-full px-2 py-0.5 text-xs font-medium" :class="statusClass(batch.status)">
                {{ statusLabel(batch.status) }}
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AffiliateRebateBatch, AffiliateRebateBatchStatus } from '@/types'
import { formatDateTime } from '@/utils/format'
import { computeRebateHoursRemaining, rebateExpirySeverity } from '@/utils/group-discount'
import { getServerNowMs } from '@/utils/serverClock'

const props = defineProps<{
  batches: AffiliateRebateBatch[]
  validityDays: number
}>()

const { t } = useI18n()

const nowMs = ref(Date.now())
let clockTimer: ReturnType<typeof setInterval> | null = null

const adjustedNowMs = computed(() => getServerNowMs(nowMs.value))

const hasActiveTimedBatches = computed(() =>
  props.batches.some((batch) => batch.status === 'active' && Boolean(batch.expires_at || batch.frozen_until))
)

function syncClockTimer(): void {
  if (hasActiveTimedBatches.value && !clockTimer) {
    nowMs.value = Date.now()
    clockTimer = setInterval(() => {
      nowMs.value = Date.now()
    }, 30_000)
  } else if (!hasActiveTimedBatches.value && clockTimer) {
    clearInterval(clockTimer)
    clockTimer = null
  }
}

watch(hasActiveTimedBatches, syncClockTimer)
onMounted(syncClockTimer)
onUnmounted(() => {
  if (clockTimer) {
    clearInterval(clockTimer)
    clockTimer = null
  }
})

function formatMoney(value: number): string {
  return `$${Number(value ?? 0).toFixed(4)}`
}

function formatRate(value: number): string {
  const rounded = Math.round(Number(value ?? 0) * 100) / 100
  return Number.isInteger(rounded) ? String(rounded) : String(rounded)
}

function sourceLabel(sourceType: string): string {
  switch (sourceType) {
    case 'recharge': return t('affiliate.batches.sources.recharge')
    case 'redeem': return t('affiliate.batches.sources.redeem')
    case 'admin': return t('affiliate.batches.sources.admin')
    case 'legacy_migration': return t('affiliate.batches.sources.legacyMigration')
    case 'first_recharge_bonus': return t('affiliate.batches.sources.firstRechargeBonus')
    default: return sourceType || '-'
  }
}

function statusLabel(status: AffiliateRebateBatchStatus): string {
  switch (status) {
    case 'active': return t('affiliate.batches.statuses.active')
    case 'exhausted': return t('affiliate.batches.statuses.exhausted')
    case 'expired': return t('affiliate.batches.statuses.expired')
    case 'reversed': return t('affiliate.batches.statuses.reversed')
    default: return status
  }
}

function statusClass(status: AffiliateRebateBatchStatus): string {
  switch (status) {
    case 'active':
      return 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-200'
    case 'exhausted':
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
    case 'expired':
      return 'bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-200'
    case 'reversed':
      return 'bg-rose-100 text-rose-800 dark:bg-rose-900/40 dark:text-rose-200'
    default:
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  }
}

function isFrozen(batch: AffiliateRebateBatch): boolean {
  if (!batch.frozen_until || batch.status !== 'active') return false
  const ms = Date.parse(batch.frozen_until)
  return Number.isFinite(ms) && ms > adjustedNowMs.value
}

function expiryTextClass(batch: AffiliateRebateBatch): string {
  if (batch.status !== 'active') return 'text-gray-500 dark:text-dark-400'
  const severity = rebateExpirySeverity(batch.expires_at, adjustedNowMs.value)
  if (severity === 'critical' || severity === 'expired') return 'text-rose-600 dark:text-rose-400'
  if (severity === 'warning') return 'text-amber-600 dark:text-amber-400'
  return 'text-gray-700 dark:text-gray-300'
}

function expiryCountdownText(batch: AffiliateRebateBatch): string {
  const hours = computeRebateHoursRemaining(batch.expires_at, adjustedNowMs.value)
  if (hours === null || hours <= 0) return ''
  if (hours < 24) {
    return t('affiliate.batches.expiresInHours', { hours: Math.max(1, Math.ceil(hours)) })
  }
  return t('affiliate.batches.expiresInDays', { days: Math.ceil(hours / 24) })
}
</script>
