<template>
  <span
    :class="[
      'inline-flex items-center gap-1.5 rounded-lg px-2 py-0.5 text-xs font-medium transition-colors',
      badgeClass
    ]"
  >
    <!-- Platform logo -->
    <PlatformIcon v-if="platform" :platform="platform" size="sm" />
    <!-- Group name -->
    <span :class="truncate ? 'truncate' : 'min-w-0 whitespace-normal [overflow-wrap:anywhere]'">{{ name }}</span>
    <!-- Right side label -->
    <span v-if="showLabel" :class="labelClass">
      <template v-if="hasCustomRate">
        <!-- 原倍率删除线 + 专属倍率高亮 -->
        <span class="line-through opacity-50 mr-0.5">{{ rateMultiplier }}x</span>
        <span class="font-bold">{{ userRateMultiplier }}x</span>
      </template>
      <template v-else>
        {{ labelText }}
      </template>
    </span>
    <span v-if="hasPeakRate" :class="peakRateClass" :title="peakRateTitle">
      {{ peakRateText }}
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { SubscriptionType, GroupPlatform } from '@/types'
import { useAppStore } from '@/stores/app'
import { formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import PlatformIcon from './PlatformIcon.vue'

interface Props {
  name: string
  platform?: GroupPlatform
  subscriptionType?: SubscriptionType
  rateMultiplier?: number
  userRateMultiplier?: number | null // 用户专属倍率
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
  peakRateEnabled: false,
  alwaysShowRate: false
})

const { t } = useI18n()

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
    // Standard: crisp cool primary-blue rate sub-pill
    return `${base} border border-primary-500/20 bg-primary-500/[0.10] text-primary-700 tabular-nums dark:border-primary-400/25 dark:bg-primary-400/15 dark:text-primary-200`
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

// Badge color: high-contrast frosted pearl chips in light, subtle semantic platform tints + crisp #F8FAFC ink in dark
const standardPlatformTint = computed(() => {
  switch (props.platform) {
    case 'openai':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-emerald-400/30 dark:bg-emerald-500/15 dark:text-[#F8FAFC]'
    case 'anthropic':
    case 'mistral':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-amber-400/30 dark:bg-amber-500/15 dark:text-[#F8FAFC]'
    case 'gemini':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-sky-400/30 dark:bg-sky-500/15 dark:text-[#F8FAFC]'
    case 'antigravity':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-violet-400/30 dark:bg-violet-500/15 dark:text-[#F8FAFC]'
    case 'kimi':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-pink-400/30 dark:bg-pink-500/15 dark:text-[#F8FAFC]'
    case 'zhipu':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-indigo-400/30 dark:bg-indigo-500/15 dark:text-[#F8FAFC]'
    case 'deepseek':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-teal-400/30 dark:bg-teal-500/15 dark:text-[#F8FAFC]'
    case 'minimax':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-rose-400/30 dark:bg-rose-500/15 dark:text-[#F8FAFC]'
    case 'composite':
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-cyan-400/30 dark:bg-cyan-500/15 dark:text-[#F8FAFC]'
    default:
      return 'border border-slate-900/[0.15] bg-white/[0.88] text-slate-800 shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:border-white/[0.16] dark:bg-white/[0.08] dark:text-[#F8FAFC]'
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
