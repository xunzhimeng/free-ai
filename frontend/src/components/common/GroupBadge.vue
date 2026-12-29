<template>
  <span
    :class="[
      'inline-flex rounded-lg px-2 text-xs font-medium transition-colors',
      truncate
        ? 'items-center gap-1.5 py-0.5'
        : 'flex-wrap items-center gap-x-1.5 gap-y-1 py-1',
      badgeClass
    ]"
  >
    <span
      :class="truncate
        ? 'inline-flex min-w-0 items-center gap-1.5'
        : 'inline-flex min-w-0 max-w-full items-center gap-1.5'"
    >
      <!-- Platform logo -->
      <PlatformIcon v-if="platform" :platform="platform" size="sm" class="shrink-0" />
      <!-- Group name -->
      <span
        :class="truncate
          ? 'min-w-0 truncate'
          : 'min-w-0 whitespace-normal leading-snug [overflow-wrap:anywhere]'"
      >{{ name }}</span>
    </span>
    <!-- Right side meta tags (rate / timed discount / peak rate) -->
    <span
      v-if="hasMetaTags"
      :class="truncate
        ? 'inline-flex shrink-0 items-center gap-1'
        : 'inline-flex max-w-full shrink-0 flex-wrap items-center gap-1'"
      data-testid="group-badge-meta"
    >
      <span v-if="showLabel" :class="[labelClass, 'whitespace-nowrap']">
        <template v-if="hasTimedDiscount">
          <span class="line-through opacity-50 mr-0.5">{{ formatMultiplierValue(discountOriginalRate) }}x</span>
          <span class="font-bold">{{ formatMultiplierValue(discountEffectiveRate) }}x</span>
        </template>
        <template v-else-if="hasCustomRate">
          <!-- 原倍率删除线 + 专属倍率高亮 -->
          <span class="line-through opacity-50 mr-0.5">{{ rateMultiplier }}x</span>
          <span class="font-bold">{{ userRateMultiplier }}x</span>
        </template>
        <template v-else>
          {{ labelText }}
        </template>
      </span>
      <span
        v-if="hasTimedDiscount && discountFoldLabel"
        class="whitespace-nowrap px-1.5 py-0.5 rounded text-[10px] font-bold bg-orange-500 text-white dark:bg-orange-500/90 tabular-nums"
        :title="discountTooltip"
        data-testid="group-discount-badge"
      >
        {{ discountFoldLabel }}<span v-if="discountCountdownText" class="ml-1 font-medium opacity-95">{{ discountCountdownText }}</span>
      </span>
      <span
        v-else-if="isDiscountScheduled"
        class="whitespace-nowrap px-1.5 py-0.5 rounded text-[10px] font-semibold bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-200"
        :title="discountTooltip"
        data-testid="group-discount-scheduled"
      >
        {{ t('groupDiscount.scheduledBadge') }}
      </span>
      <span v-if="hasPeakRate" :class="[peakRateClass, 'whitespace-nowrap']" :title="peakRateTitle">
        {{ peakRateText }}
      </span>
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { SubscriptionType, GroupPlatform } from '@/types'
import { useAppStore } from '@/stores/app'
import { formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import {
  computeEffectiveMultiplier,
  formatDiscountCountdown,
  formatDiscountDateTime,
  formatDiscountFold,
  formatMultiplierValue,
  getDiscountOriginalMultiplier,
  isTimedDiscountAppliedForUser,
  isUserRateBetterOrEqualToDiscount,
  resolveGroupDiscountState,
} from '@/utils/group-discount'
import { getServerNowMs } from '@/utils/serverClock'
import PlatformIcon from './PlatformIcon.vue'

interface Props {
  name: string
  platform?: GroupPlatform
  subscriptionType?: SubscriptionType
  rateMultiplier?: number
  userRateMultiplier?: number | null // 用户专属倍率
  discountEnabled?: boolean
  discountRateMultiplier?: number | null
  discountStartsAt?: string | null
  discountExpiresAt?: string | null
  discountActive?: boolean
  serverTime?: string | null
  peakRateEnabled?: boolean
  peakStart?: string
  peakEnd?: string
  peakRateMultiplier?: number
  showRate?: boolean
  /** Allow full group names to wrap in layouts that have room for multiple lines. */
  truncate?: boolean
  daysRemaining?: number | null // 剩余天数（订阅类型时使用）
  /**
   * 订阅分组默认在右侧 label 展示"订阅"或剩余天数；
   * 开启后订阅分组也改为显示倍率（保留订阅主题色 label，配合可用渠道这类
   * 只关心费率、不关心有效期的场景）。
   */
  alwaysShowRate?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  subscriptionType: 'standard',
  showRate: true,
  truncate: true,
  daysRemaining: null,
  userRateMultiplier: null,
  discountEnabled: false,
  discountRateMultiplier: null,
  discountStartsAt: null,
  discountExpiresAt: null,
  discountActive: false,
  serverTime: null,
  peakRateEnabled: false,
  alwaysShowRate: false
})

const { t, locale } = useI18n()

const nowMs = ref(Date.now())
let countdownTimer: ReturnType<typeof setInterval> | null = null

// Uses global server clock offset calibrated once at API arrival time.
const adjustedNowMs = computed(() => getServerNowMs(nowMs.value))

const discountInput = computed(() => ({
  rate_multiplier: props.rateMultiplier ?? 1,
  user_rate_multiplier: props.userRateMultiplier,
  discount_enabled: props.discountEnabled,
  discount_rate_multiplier: props.discountRateMultiplier,
  discount_starts_at: props.discountStartsAt,
  discount_expires_at: props.discountExpiresAt,
  discount_active: props.discountActive,
  server_time: props.serverTime,
}))

const discountState = computed(() => resolveGroupDiscountState(discountInput.value, adjustedNowMs.value))
const userRateSupersedesDiscount = computed(() => isUserRateBetterOrEqualToDiscount(discountInput.value))
const hasTimedDiscount = computed(() =>
  Boolean(
    props.showRate &&
    props.rateMultiplier !== undefined &&
    isTimedDiscountAppliedForUser(discountInput.value, adjustedNowMs.value)
  )
)
const isDiscountScheduled = computed(() =>
  Boolean(
    props.showRate &&
    props.rateMultiplier !== undefined &&
    !userRateSupersedesDiscount.value &&
    discountState.value === 'scheduled'
  )
)
const discountOriginalRate = computed(() => getDiscountOriginalMultiplier(discountInput.value, adjustedNowMs.value))
const discountEffectiveRate = computed(() => computeEffectiveMultiplier(discountInput.value, adjustedNowMs.value))
const discountFoldLabel = computed(() =>
  hasTimedDiscount.value ? formatDiscountFold(discountOriginalRate.value, discountEffectiveRate.value, locale.value) : ''
)
const discountCountdownText = computed(() =>
  hasTimedDiscount.value ? formatDiscountCountdown(props.discountExpiresAt, adjustedNowMs.value, locale.value) : ''
)
const discountTooltip = computed(() => {
  if (hasTimedDiscount.value && props.discountExpiresAt) {
    return t('groupDiscount.activeTooltip', {
      original: `${formatMultiplierValue(discountOriginalRate.value)}x`,
      target: `${formatMultiplierValue(discountEffectiveRate.value)}x`,
      expiresAt: formatDiscountDateTime(props.discountExpiresAt, locale.value),
    })
  }
  if (isDiscountScheduled.value && props.discountStartsAt && props.discountExpiresAt) {
    return t('groupDiscount.scheduledTooltip', {
      startsAt: formatDiscountDateTime(props.discountStartsAt, locale.value),
      expiresAt: formatDiscountDateTime(props.discountExpiresAt, locale.value),
    })
  }
  return ''
})

function syncTimer(): void {
  const needsTick =
    props.discountEnabled &&
    !userRateSupersedesDiscount.value &&
    (discountState.value === 'active' || discountState.value === 'scheduled')
  if (needsTick && !countdownTimer) {
    nowMs.value = Date.now()
    countdownTimer = setInterval(() => {
      nowMs.value = Date.now()
    }, 1000)
  } else if (!needsTick && countdownTimer) {
    clearInterval(countdownTimer)
    countdownTimer = null
  }
}

watch(() => [props.discountEnabled, props.discountExpiresAt, props.discountStartsAt, props.userRateMultiplier, props.discountRateMultiplier], () => {
  nowMs.value = Date.now()
  syncTimer()
})
watch(discountState, syncTimer)
onMounted(syncTimer)
onBeforeUnmount(() => {
  if (countdownTimer) {
    clearInterval(countdownTimer)
    countdownTimer = null
  }
})

const isSubscription = computed(() => props.subscriptionType === 'subscription')

// 是否有专属倍率（且与默认倍率不同）
const hasCustomRate = computed(() => {
  return (
    props.userRateMultiplier !== null &&
    props.userRateMultiplier !== undefined &&
    props.rateMultiplier !== undefined &&
    props.userRateMultiplier !== props.rateMultiplier
  )
})

const appStore = useAppStore()

const hasPeakRate = computed(() => {
  return Boolean(props.showRate && props.peakRateEnabled && props.peakStart && props.peakEnd)
})

const peakRateText = computed(() => {
  return formatPeakRateWindow(
    {
      peak_rate_enabled: props.peakRateEnabled,
      peak_start: props.peakStart,
      peak_end: props.peakEnd,
      peak_rate_multiplier: props.peakRateMultiplier
    },
    serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset)
  )
})

const peakRateTitle = computed(() => {
  return t('common.peakRateTooltip', { window: peakRateText.value })
})

// 是否显示右侧标签
const showLabel = computed(() => {
  if (!props.showRate) return false
  // 订阅类型：显示天数或"订阅"
  if (isSubscription.value) return true
  // 标准类型：显示倍率（包括专属倍率）
  return props.rateMultiplier !== undefined || hasCustomRate.value
})

const hasMetaTags = computed(() =>
  Boolean(
    showLabel.value ||
    (hasTimedDiscount.value && discountFoldLabel.value) ||
    isDiscountScheduled.value ||
    hasPeakRate.value
  )
)

// Label text
const labelText = computed(() => {
  const rateLabel = props.rateMultiplier !== undefined ? `${props.rateMultiplier}x` : ''
  if (isSubscription.value && !props.alwaysShowRate) {
    // 如果有剩余天数，显示天数
    if (props.daysRemaining !== null && props.daysRemaining !== undefined) {
      if (props.daysRemaining <= 0) {
        return t('admin.users.expired')
      }
      return t('admin.users.daysRemaining', { days: props.daysRemaining })
    }
    // 否则显示"订阅"
    return t('groups.subscription')
  }
  return rateLabel
})

// Label style based on type and days remaining
const labelClass = computed(() => {
  const base = 'px-1.5 py-0.5 rounded text-[10px] font-semibold'

  if (!isSubscription.value) {
    // Standard: match each platform's vibrant semantic palette
    switch (props.platform) {
      case 'openai':
        return `${base} bg-emerald-500/[0.16] text-emerald-800 tabular-nums dark:bg-emerald-400/20 dark:text-emerald-200`
      case 'anthropic':
      case 'mistral':
        return `${base} bg-amber-500/[0.16] text-amber-800 tabular-nums dark:bg-amber-400/20 dark:text-amber-200`
      case 'gemini':
        return `${base} bg-blue-500/[0.16] text-blue-800 tabular-nums dark:bg-sky-400/20 dark:text-sky-200`
      case 'antigravity':
        return `${base} bg-violet-500/[0.16] text-violet-800 tabular-nums dark:bg-violet-400/20 dark:text-violet-200`
      case 'deepseek':
        return `${base} bg-teal-500/[0.16] text-teal-800 tabular-nums dark:bg-teal-400/20 dark:text-teal-200`
      case 'zhipu':
        return `${base} bg-indigo-500/[0.16] text-indigo-800 tabular-nums dark:bg-indigo-400/20 dark:text-indigo-200`
      case 'kimi':
        return `${base} bg-pink-500/[0.16] text-pink-800 tabular-nums dark:bg-pink-400/20 dark:text-pink-200`
      case 'minimax':
        return `${base} bg-rose-500/[0.16] text-rose-800 tabular-nums dark:bg-rose-400/20 dark:text-rose-200`
      case 'composite':
        return `${base} bg-cyan-500/[0.16] text-cyan-800 tabular-nums dark:bg-cyan-400/20 dark:text-cyan-200`
      default:
        return `${base} bg-indigo-500/[0.16] text-indigo-800 tabular-nums dark:bg-indigo-400/20 dark:text-indigo-200`
    }
  }

  // 订阅类型：根据剩余天数显示不同颜色
  if (props.daysRemaining !== null && props.daysRemaining !== undefined) {
    if (props.daysRemaining <= 0 || props.daysRemaining <= 3) {
      // 已过期或紧急（<=3天）：红色
      return `${base} bg-red-200/80 text-red-800 dark:bg-red-800/50 dark:text-red-300`
    }
    if (props.daysRemaining <= 7) {
      // 警告（<=7天）：橙色
      return `${base} bg-amber-200/80 text-amber-800 dark:bg-amber-800/50 dark:text-amber-300`
    }
  }

  // 正常状态或无天数：根据平台显示主题色
  if (props.platform === 'anthropic' || props.platform === 'mistral') {
    return `${base} bg-orange-200/60 text-orange-800 dark:bg-orange-800/40 dark:text-orange-300`
  }
  if (props.platform === 'openai') {
    return `${base} bg-emerald-200/60 text-emerald-800 dark:bg-emerald-800/40 dark:text-emerald-300`
  }
  if (props.platform === 'gemini') {
    return `${base} bg-blue-200/60 text-blue-800 dark:bg-blue-800/40 dark:text-blue-300`
  }
  if (props.platform === 'antigravity') {
    return `${base} bg-purple-200/60 text-purple-800 dark:bg-purple-800/40 dark:text-purple-300`
  }
  if (props.platform === 'grok') {
    return `${base} bg-zinc-300/70 text-zinc-800 dark:bg-zinc-700/60 dark:text-zinc-200`
  }
  if (props.platform === 'kimi') {
    return `${base} bg-pink-200/60 text-pink-800 dark:bg-pink-800/40 dark:text-pink-300`
  }
  if (props.platform === 'zhipu') {
    return `${base} bg-indigo-200/60 text-indigo-800 dark:bg-indigo-800/40 dark:text-indigo-300`
  }
  if (props.platform === 'deepseek') {
    return `${base} bg-teal-200/60 text-teal-800 dark:bg-teal-800/40 dark:text-teal-300`
  }
  if (props.platform === 'minimax') {
    return `${base} bg-rose-200/60 text-rose-800 dark:bg-rose-800/40 dark:text-rose-300`
  }
  if (props.platform === 'composite') {
    return `${base} bg-cyan-200/70 text-cyan-900 dark:bg-cyan-900/50 dark:text-cyan-300`
  }
  return `${base} bg-violet-200/60 text-violet-800 dark:bg-violet-800/40 dark:text-violet-300`
})

const peakRateClass = computed(() => {
  return 'px-1.5 py-0.5 rounded text-[10px] font-semibold bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
})

// Badge color: vibrant semantic platform tints + colored text in both Light & Dark modes
const standardPlatformTint = computed(() => {
  switch (props.platform) {
    case 'openai':
      return 'border border-emerald-600/25 bg-emerald-500/[0.10] text-emerald-700 dark:border-emerald-400/30 dark:bg-emerald-500/15 dark:text-emerald-300'
    case 'anthropic':
    case 'mistral':
      return 'border border-amber-600/25 bg-amber-500/[0.11] text-amber-800 dark:border-amber-400/30 dark:bg-amber-500/15 dark:text-amber-300'
    case 'gemini':
      return 'border border-blue-600/25 bg-blue-500/[0.10] text-blue-700 dark:border-sky-400/30 dark:bg-sky-500/15 dark:text-sky-300'
    case 'antigravity':
      return 'border border-violet-600/25 bg-violet-500/[0.10] text-violet-700 dark:border-violet-400/30 dark:bg-violet-500/15 dark:text-violet-300'
    case 'kimi':
      return 'border border-pink-600/25 bg-pink-500/[0.10] text-pink-700 dark:border-pink-400/30 dark:bg-pink-500/15 dark:text-pink-300'
    case 'zhipu':
      return 'border border-indigo-600/25 bg-indigo-500/[0.10] text-indigo-700 dark:border-indigo-400/30 dark:bg-indigo-500/15 dark:text-indigo-300'
    case 'deepseek':
      return 'border border-teal-600/25 bg-teal-500/[0.10] text-teal-700 dark:border-teal-400/30 dark:bg-teal-500/15 dark:text-teal-300'
    case 'minimax':
      return 'border border-rose-600/25 bg-rose-500/[0.10] text-rose-700 dark:border-rose-400/30 dark:bg-rose-500/15 dark:text-rose-300'
    case 'composite':
      return 'border border-cyan-600/25 bg-cyan-500/[0.10] text-cyan-700 dark:border-cyan-400/30 dark:bg-cyan-500/15 dark:text-cyan-300'
    default:
      return 'border border-indigo-600/20 bg-indigo-500/[0.08] text-indigo-700 dark:border-indigo-400/30 dark:bg-indigo-500/15 dark:text-indigo-300'
  }
})

const badgeClass = computed(() => {
  if (!props.truncate) {
    if (isSubscription.value && props.daysRemaining !== null && props.daysRemaining !== undefined) {
      if (props.daysRemaining <= 3) {
        return 'border border-rose-300/90 bg-rose-50 text-[#BE123C] dark:border-rose-400/35 dark:bg-rose-500/20 dark:text-[#FECDD3]'
      }
      if (props.daysRemaining <= 7) {
        return 'border border-amber-300/90 bg-amber-50 text-[#B45309] dark:border-amber-400/35 dark:bg-amber-500/20 dark:text-[#FDE68A]'
      }
    }
    return standardPlatformTint.value
  }
  if (props.platform === 'mistral') {
    return isSubscription.value
      ? 'border border-orange-300/80 bg-orange-50 text-orange-900 dark:border-orange-400/35 dark:bg-orange-500/20 dark:text-[#FFEDD5]'
      : standardPlatformTint.value
  }
  if (props.platform === 'anthropic') {
    return isSubscription.value
      ? 'border border-amber-300/80 bg-amber-50 text-amber-900 dark:border-amber-400/35 dark:bg-amber-500/20 dark:text-[#FEF3C7]'
      : standardPlatformTint.value
  } else if (props.platform === 'openai') {
    return isSubscription.value
      ? 'border border-emerald-300/80 bg-emerald-50 text-[#065F46] dark:border-emerald-400/35 dark:bg-emerald-500/20 dark:text-[#BBF7D0]'
      : standardPlatformTint.value
  }
  if (props.platform === 'gemini') {
    return isSubscription.value
      ? 'border border-sky-300/80 bg-sky-50 text-[#075985] dark:border-sky-400/35 dark:bg-sky-500/20 dark:text-[#BAE6FD]'
      : standardPlatformTint.value
  }
  if (props.platform === 'antigravity') {
    return isSubscription.value
      ? 'border border-violet-300/80 bg-violet-50 text-violet-900 dark:border-violet-400/35 dark:bg-violet-500/20 dark:text-[#EDE9FE]'
      : standardPlatformTint.value
  }
  if (props.platform === 'grok') {
    return standardPlatformTint.value
  }
  if (props.platform === 'kimi') {
    return isSubscription.value
      ? 'border border-pink-300/80 bg-pink-50 text-pink-900 dark:border-pink-400/35 dark:bg-pink-500/20 dark:text-[#FCE7F3]'
      : standardPlatformTint.value
  }
  if (props.platform === 'zhipu') {
    return isSubscription.value
      ? 'border border-indigo-300/80 bg-indigo-50 text-indigo-900 dark:border-indigo-400/35 dark:bg-indigo-500/20 dark:text-[#E0E7FF]'
      : standardPlatformTint.value
  }
  if (props.platform === 'deepseek') {
    return isSubscription.value
      ? 'border border-teal-300/80 bg-teal-50 text-teal-900 dark:border-teal-400/35 dark:bg-teal-500/20 dark:text-[#CCFBF1]'
      : standardPlatformTint.value
  }
  if (props.platform === 'minimax') {
    return isSubscription.value
      ? 'border border-rose-300/80 bg-rose-50 text-rose-900 dark:border-rose-400/35 dark:bg-rose-500/20 dark:text-[#FFE4E6]'
      : standardPlatformTint.value
  }
  if (props.platform === 'composite') {
    return isSubscription.value
      ? 'border border-cyan-300/80 bg-cyan-50 text-cyan-900 dark:border-cyan-400/35 dark:bg-cyan-500/20 dark:text-[#CFFAFE]'
      : standardPlatformTint.value
  }
  return isSubscription.value
    ? 'border border-violet-300/80 bg-violet-50 text-violet-900 dark:border-violet-400/35 dark:bg-violet-500/20 dark:text-[#EDE9FE]'
    : standardPlatformTint.value
})
</script>
