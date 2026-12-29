/**
 * Timed group discount helpers & rebate expiry formatting.
 * Time comparisons use calibrated server timestamps from `@/utils/serverClock`
 * (recorded once at API arrival time) so client clock drift never shows an
 * expired promotion as active or rewinds countdowns on cached snapshots.
 */

import { getServerNowMs } from './serverClock'

export interface GroupDiscountLike {
  rate_multiplier: number
  user_rate_multiplier?: number | null
  effective_rate_multiplier?: number | null
  discount_enabled?: boolean
  discount_rate_multiplier?: number | null
  discount_starts_at?: string | null
  discount_expires_at?: string | null
  discount_active?: boolean
  server_time?: string | null
}

export type GroupDiscountState = 'active' | 'scheduled' | 'expired' | 'inactive'

/**
 * Pure offset calculator (`serverMs - localNowMs`).
 * IMPORTANT: `localNowMs` MUST be the API response arrival timestamp, never
 * render/remount `Date.now()` against a cached `server_time`. For UI components,
 * read `getServerNowMs()` from `@/utils/serverClock` instead.
 */
export function parseServerOffsetMs(serverTime?: string | null, localNowMs = Date.now()): number {
  if (!serverTime) return 0
  const parsed = Date.parse(serverTime)
  if (!Number.isFinite(parsed)) return 0
  return parsed - localNowMs
}

/**
 * Returns true when the user already has a permanent custom rate that is at least
 * as favorable as (<=) the group's timed discount rate. In this case the timed
 * discount does not lower the user's price and must not be rendered as an
 * expiring promotion.
 */
export function isUserRateBetterOrEqualToDiscount(
  group: GroupDiscountLike | null | undefined
): boolean {
  if (!group) return false
  const userRate = group.user_rate_multiplier
  const discountRate = group.discount_rate_multiplier
  return (
    userRate !== null &&
    userRate !== undefined &&
    Number.isFinite(userRate) &&
    discountRate !== null &&
    discountRate !== undefined &&
    Number.isFinite(discountRate) &&
    userRate <= discountRate
  )
}

/**
 * Returns true when a timed discount is active AND actually improves the user's
 * effective rate (i.e. not superseded by a permanent custom rate <= discount).
 */
export function isTimedDiscountAppliedForUser(
  group: GroupDiscountLike | null | undefined,
  nowMs = getServerNowMs()
): boolean {
  if (!group) return false
  if (resolveGroupDiscountState(group, nowMs) !== 'active') return false
  return !isUserRateBetterOrEqualToDiscount(group)
}

export interface GroupDiscountFormValidationInput {
  enabled: boolean
  baseRateMultiplier: number
  rateMultiplier: number | null
  startsAt?: string | null
  expiresAt?: string | null
  nowMs?: number
}

/**
 * Validates admin group timed-discount form inputs and returns an i18n key
 * (`''` when valid). Shared by `<GroupDiscountFields>` and `GroupsView.vue`.
 */
export function validateGroupDiscountInput(input: GroupDiscountFormValidationInput): string {
  if (!input.enabled) return ''
  if (
    input.rateMultiplier === null ||
    input.rateMultiplier === undefined ||
    !Number.isFinite(input.rateMultiplier) ||
    input.rateMultiplier < 0
  ) {
    return 'groupDiscount.admin.rateInvalid'
  }
  if (!Number.isFinite(input.baseRateMultiplier) || input.rateMultiplier >= input.baseRateMultiplier) {
    return 'groupDiscount.admin.rateMustBeLower'
  }
  if (!input.expiresAt) {
    return 'groupDiscount.admin.expiresRequired'
  }
  const expMs = Date.parse(input.expiresAt)
  const nowMs = input.nowMs ?? getServerNowMs()
  if (!Number.isFinite(expMs) || expMs <= nowMs) {
    return 'groupDiscount.admin.expiresMustBeFuture'
  }
  if (input.startsAt) {
    const startMs = Date.parse(input.startsAt)
    if (!Number.isFinite(startMs) || startMs >= expMs) {
      return 'groupDiscount.admin.startBeforeEnd'
    }
  }
  return ''
}

export function resolveGroupDiscountState(
  group: GroupDiscountLike | null | undefined,
  nowMs = Date.now()
): GroupDiscountState {
  if (!group || !group.discount_enabled) return 'inactive'
  const expiresMs = group.discount_expires_at ? Date.parse(group.discount_expires_at) : NaN
  if (!Number.isFinite(expiresMs)) return 'inactive'
  if (expiresMs <= nowMs) return 'expired'

  const startsMs = group.discount_starts_at ? Date.parse(group.discount_starts_at) : NaN
  if (Number.isFinite(startsMs) && startsMs > nowMs) return 'scheduled'

  const discountRate = group.discount_rate_multiplier
  if (discountRate === null || discountRate === undefined || !Number.isFinite(discountRate)) {
    return 'inactive'
  }
  if (discountRate >= group.rate_multiplier) {
    return 'inactive'
  }
  return 'active'
}

/**
 * Computes the effective base/user multiplier at `nowMs`.
 * When a timed discount is active and the user has a custom rate, returns
 * min(user_rate, discount_rate) so users always get the better price.
 */
export function computeEffectiveMultiplier(
  group: GroupDiscountLike,
  nowMs = Date.now()
): number {
  const base = group.rate_multiplier
  const userRate =
    group.user_rate_multiplier !== null &&
    group.user_rate_multiplier !== undefined &&
    Number.isFinite(group.user_rate_multiplier)
      ? group.user_rate_multiplier
      : null

  const state = resolveGroupDiscountState(group, nowMs)
  if (state === 'active' && group.discount_rate_multiplier != null && Number.isFinite(group.discount_rate_multiplier)) {
    const candidate = userRate !== null ? Math.min(userRate, group.discount_rate_multiplier) : group.discount_rate_multiplier
    return candidate < base || userRate !== null ? candidate : base
  }
  if (userRate !== null) return userRate
  return base
}

/**
 * Returns the multiplier shown with strikethrough when a timed discount is active.
 * If the user had a custom rate that is still higher than the discount, strike through
 * the user's rate so the before -> after delta is truthful.
 */
export function getDiscountOriginalMultiplier(
  group: GroupDiscountLike,
  nowMs = Date.now()
): number {
  if (
    group.user_rate_multiplier !== null &&
    group.user_rate_multiplier !== undefined &&
    Number.isFinite(group.user_rate_multiplier) &&
    group.discount_rate_multiplier != null &&
    resolveGroupDiscountState(group, nowMs) === 'active' &&
    group.user_rate_multiplier > group.discount_rate_multiplier
  ) {
    return group.user_rate_multiplier
  }
  return group.rate_multiplier
}

export function formatMultiplierValue(value: number): string {
  if (!Number.isFinite(value)) return '0'
  const rounded = Math.round(value * 10000) / 10000
  return Number.isInteger(rounded) ? String(rounded) : String(rounded)
}

/**
 * Returns a localized discount fold label (e.g. "6折" / "40% off").
 */
export function formatDiscountFold(
  originalRate: number,
  effectiveRate: number,
  locale = 'zh'
): string {
  if (!Number.isFinite(originalRate) || originalRate <= 0 || !Number.isFinite(effectiveRate) || effectiveRate >= originalRate) {
    return ''
  }
  const ratio = Math.max(0, effectiveRate / originalRate)
  if (locale.startsWith('zh')) {
    if (ratio === 0) return '限时免费'
    const fold = Math.round(ratio * 100) / 10
    const text = Number.isInteger(fold) ? String(fold) : fold.toFixed(1)
    return `${text}折`
  }
  if (ratio === 0) return 'Free'
  const percentOff = Math.round((1 - ratio) * 100)
  return `${percentOff}% off`
}

/**
 * Formats a countdown string until targetIso. Returns empty string once elapsed.
 */
export function formatDiscountCountdown(
  targetIso: string | null | undefined,
  nowMs = Date.now(),
  locale = 'zh'
): string {
  if (!targetIso) return ''
  const targetMs = Date.parse(targetIso)
  if (!Number.isFinite(targetMs)) return ''
  const diffSec = Math.max(0, Math.floor((targetMs - nowMs) / 1000))
  if (diffSec <= 0) return ''

  const days = Math.floor(diffSec / 86400)
  const hours = Math.floor((diffSec % 86400) / 3600)
  const minutes = Math.floor((diffSec % 3600) / 60)
  const seconds = diffSec % 60
  const pad = (n: number) => String(n).padStart(2, '0')
  const clock = `${pad(hours)}:${pad(minutes)}:${pad(seconds)}`
  if (days > 0) {
    return locale.startsWith('zh') ? `${days}天 ${clock}` : `${days}d ${clock}`
  }
  return clock
}

/**
 * Formats an ISO timestamp for tooltips without importing the i18n singleton,
 * keeping shared badge components safe in isolated unit tests.
 */
export function formatDiscountDateTime(iso?: string | null, locale = 'zh'): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(locale.startsWith('zh') ? 'zh-CN' : 'en-US', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

/**
 * Converts an ISO timestamp to an `<input type="datetime-local">` value in local time.
 */
export function toDatetimeLocalValue(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/**
 * Converts a local `<input type="datetime-local">` value to an ISO UTC string.
 */
export function fromDatetimeLocalValue(value?: string | null): string | null {
  const trimmed = value?.trim()
  if (!trimmed) return null
  const d = new Date(trimmed)
  if (Number.isNaN(d.getTime())) return null
  return d.toISOString()
}

export type RebateExpirySeverity = 'expired' | 'critical' | 'warning' | 'normal' | 'none'

export function computeRebateHoursRemaining(
  expiresAt?: string | null,
  nowMs = Date.now()
): number | null {
  if (!expiresAt) return null
  const targetMs = Date.parse(expiresAt)
  if (!Number.isFinite(targetMs)) return null
  return (targetMs - nowMs) / 3_600_000
}

export function rebateExpirySeverity(
  expiresAt?: string | null,
  nowMs = Date.now()
): RebateExpirySeverity {
  const hours = computeRebateHoursRemaining(expiresAt, nowMs)
  if (hours === null) return 'none'
  if (hours <= 0) return 'expired'
  if (hours <= 24) return 'critical'
  if (hours <= 72) return 'warning'
  return 'normal'
}
