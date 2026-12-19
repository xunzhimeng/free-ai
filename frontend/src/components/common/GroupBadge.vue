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
    // Standard: subtle background (不再为专属倍率使用不同的背景色)
    return `${base} bg-black/10 dark:bg-white/10`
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

// Badge color: clean frosted pearl neutral chip when wrapping/uncluttered, subtle semantic tints for urgent subscriptions
const badgeClass = computed(() => {
  if (!props.truncate) {
    if (isSubscription.value && props.daysRemaining !== null && props.daysRemaining !== undefined) {
      if (props.daysRemaining <= 3) {
        return 'border border-rose-200/80 bg-rose-50/80 text-[#BE123C] dark:border-rose-400/25 dark:bg-rose-500/15 dark:text-[#FDA4AF]'
      }
      if (props.daysRemaining <= 7) {
        return 'border border-amber-200/80 bg-amber-50/80 text-[#B45309] dark:border-amber-400/25 dark:bg-amber-500/15 dark:text-[#FCD34D]'
      }
    }
    return 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'mistral') {
    return isSubscription.value
      ? 'border border-orange-200/70 bg-orange-50/90 text-orange-800 dark:border-orange-400/25 dark:bg-orange-900/25 dark:text-orange-300'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'anthropic') {
    return isSubscription.value
      ? 'border border-amber-200/70 bg-amber-50/90 text-amber-800 dark:border-amber-400/25 dark:bg-amber-900/25 dark:text-amber-300'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  } else if (props.platform === 'openai') {
    return isSubscription.value
      ? 'border border-emerald-200/70 bg-emerald-50/90 text-[#047857] dark:border-emerald-400/25 dark:bg-emerald-900/25 dark:text-[#4ADE80]'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'gemini') {
    return isSubscription.value
      ? 'border border-sky-200/70 bg-sky-50/90 text-[#0369A1] dark:border-sky-400/25 dark:bg-sky-900/25 dark:text-[#7DD3FC]'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'antigravity') {
    return isSubscription.value
      ? 'border border-violet-200/70 bg-violet-50/90 text-violet-800 dark:border-violet-400/25 dark:bg-violet-900/25 dark:text-violet-300'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'grok') {
    return 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'kimi') {
    return isSubscription.value
      ? 'border border-pink-200/70 bg-pink-50/90 text-pink-800 dark:border-pink-400/25 dark:bg-pink-900/25 dark:text-pink-300'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'zhipu') {
    return isSubscription.value
      ? 'border border-indigo-200/70 bg-indigo-50/90 text-indigo-800 dark:border-indigo-400/25 dark:bg-indigo-900/25 dark:text-indigo-300'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'deepseek') {
    return isSubscription.value
      ? 'border border-teal-200/70 bg-teal-50/90 text-teal-800 dark:border-teal-400/25 dark:bg-teal-900/25 dark:text-teal-300'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'minimax') {
    return isSubscription.value
      ? 'border border-rose-200/70 bg-rose-50/90 text-rose-800 dark:border-rose-400/25 dark:bg-rose-900/25 dark:text-rose-300'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  if (props.platform === 'composite') {
    return isSubscription.value
      ? 'border border-cyan-200/70 bg-cyan-50/90 text-cyan-800 dark:border-cyan-400/25 dark:bg-cyan-900/25 dark:text-cyan-300'
      : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
  }
  return isSubscription.value
    ? 'border border-violet-200/70 bg-violet-50/90 text-violet-800 dark:border-violet-400/25 dark:bg-violet-900/25 dark:text-violet-300'
    : 'border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] text-[color:var(--v6-ink-2)]'
})
</script>
