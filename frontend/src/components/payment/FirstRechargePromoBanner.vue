<template>
  <section
    v-if="visible"
    :class="[
      'rounded-2xl border border-orange-300/80 bg-gradient-to-r from-orange-50 via-amber-50 to-rose-50/70 dark:border-orange-500/40 dark:from-orange-950/40 dark:via-amber-950/30 dark:to-rose-950/30',
      compact ? 'px-4 py-3' : 'p-5',
    ]"
    data-testid="first-recharge-promo-banner"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0 space-y-1">
        <div class="flex flex-wrap items-center gap-2">
          <span class="inline-flex items-center gap-1 rounded-full bg-orange-500 px-2.5 py-0.5 text-[11px] font-bold text-white shadow-sm">
            <Icon name="sparkles" size="xs" />
            <span>{{ t('payment.firstRecharge.badge') }}</span>
          </span>
          <span v-if="maxPercent > 0" class="text-sm font-semibold text-orange-900 dark:text-orange-100">
            {{ t('payment.firstRecharge.headline', { percent: formatPercent(maxPercent) }) }}
          </span>
        </div>

        <p class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-orange-800/90 dark:text-orange-200/90">
          <span v-if="countdownText" class="inline-flex items-center gap-1 font-semibold tabular-nums" data-testid="first-recharge-countdown">
            <Icon name="clock" size="xs" />
            <span>{{ t('payment.firstRecharge.countdownLabel', { time: countdownText }) }}</span>
          </span>
          <span v-else-if="!expiresAt" class="inline-flex items-center gap-1 font-medium">
            <Icon name="clock" size="xs" />
            <span>{{ t('payment.firstRecharge.firstOrderOnly') }}</span>
          </span>
          <span>{{ t('payment.firstRecharge.validityNote', { days: validityDays }) }}</span>
          <span v-if="stackMode === 'best_of'" class="opacity-85">
            {{ t('payment.firstRecharge.bestOfHint') }}
          </span>
        </p>

        <p v-if="!compact && notice" class="text-xs leading-relaxed text-orange-800/85 dark:text-orange-200/85">
          {{ notice }}
        </p>
      </div>

      <router-link
        v-if="compact"
        to="/purchase?tab=recharge"
        class="btn btn-sm shrink-0 bg-orange-500 text-white hover:bg-orange-600 focus-visible:ring-orange-500"
        data-testid="first-recharge-cta"
      >
        {{ t('payment.firstRecharge.cta') }}
      </router-link>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { formatDiscountCountdown } from '@/utils/group-discount'
import { getServerNowMs } from '@/utils/serverClock'
import type { FirstRechargeStackMode } from '@/types/payment'

const props = withDefaults(
  defineProps<{
    eligible: boolean
    expiresAt?: string | null
    serverTime?: string | null
    maxPercent?: number
    validityDays: number
    stackMode?: FirstRechargeStackMode
    notice?: string
    compact?: boolean
  }>(),
  {
    expiresAt: null,
    serverTime: null,
    maxPercent: 0,
    stackMode: 'best_of',
    notice: '',
    compact: false,
  }
)

const { t, locale } = useI18n()

const nowMs = ref(Date.now())
let timer: ReturnType<typeof setInterval> | null = null

// Uses global server clock offset calibrated at API arrival time (never subtracting
// render-time Date.now() from a potentially stale cached props.serverTime).
const adjustedNowMs = computed(() => getServerNowMs(nowMs.value))

const isExpired = computed(() => {
  if (!props.expiresAt) return false
  const ms = Date.parse(props.expiresAt)
  return Number.isFinite(ms) && ms <= adjustedNowMs.value
})

const visible = computed(() => props.eligible && !isExpired.value)

const countdownText = computed(() => {
  if (!props.expiresAt || isExpired.value) return ''
  return formatDiscountCountdown(props.expiresAt, adjustedNowMs.value, locale.value)
})

function formatPercent(value: number): string {
  const rounded = Math.round(Number(value || 0) * 100) / 100
  return Number.isInteger(rounded) ? String(rounded) : String(rounded)
}

function syncTimer(): void {
  const shouldTick = props.eligible && Boolean(props.expiresAt) && !isExpired.value
  if (shouldTick && !timer) {
    nowMs.value = Date.now()
    timer = setInterval(() => {
      nowMs.value = Date.now()
    }, 1000)
  } else if (!shouldTick && timer) {
    clearInterval(timer)
    timer = null
  }
}

watch(() => [props.eligible, props.expiresAt], () => {
  nowMs.value = Date.now()
  syncTimer()
})
watch(isExpired, syncTimer)
onMounted(syncTimer)
onBeforeUnmount(() => {
  if (timer) {
    clearInterval(timer)
    timer = null
  }
})
</script>
