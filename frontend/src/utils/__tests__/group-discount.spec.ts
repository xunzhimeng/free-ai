import { describe, expect, it } from 'vitest'
import {
  computeEffectiveMultiplier,
  formatDiscountCountdown,
  formatDiscountFold,
  getDiscountOriginalMultiplier,
  isTimedDiscountAppliedForUser,
  isUserRateBetterOrEqualToDiscount,
  parseServerOffsetMs,
  rebateExpirySeverity,
  resolveGroupDiscountState,
  validateGroupDiscountInput,
} from '../group-discount'

describe('group-discount helpers', () => {
  const now = Date.parse('2026-12-29T10:00:00.000Z')

  it('computes server clock offset safely', () => {
    expect(parseServerOffsetMs('2026-12-29T10:00:05.000Z', now)).toBe(5000)
    expect(parseServerOffsetMs(null, now)).toBe(0)
    expect(parseServerOffsetMs('not-a-date', now)).toBe(0)
  })

  it('resolves active, scheduled, expired, and inactive states', () => {
    expect(
      resolveGroupDiscountState(
        {
          rate_multiplier: 1,
          discount_enabled: true,
          discount_rate_multiplier: 0.6,
          discount_starts_at: '2026-12-29T09:00:00.000Z',
          discount_expires_at: '2026-12-29T12:00:00.000Z',
        },
        now
      )
    ).toBe('active')

    expect(
      resolveGroupDiscountState(
        {
          rate_multiplier: 1,
          discount_enabled: true,
          discount_rate_multiplier: 0.6,
          discount_starts_at: '2026-12-29T11:00:00.000Z',
          discount_expires_at: '2026-12-29T12:00:00.000Z',
        },
        now
      )
    ).toBe('scheduled')

    expect(
      resolveGroupDiscountState(
        {
          rate_multiplier: 1,
          discount_enabled: true,
          discount_rate_multiplier: 0.6,
          discount_expires_at: '2026-12-29T09:59:59.000Z',
        },
        now
      )
    ).toBe('expired')

    expect(
      resolveGroupDiscountState(
        {
          rate_multiplier: 1,
          discount_enabled: true,
          discount_rate_multiplier: 1.2,
          discount_expires_at: '2026-12-29T12:00:00.000Z',
        },
        now
      )
    ).toBe('inactive')
  })

  it('takes min(user_rate, discount_rate) when discount is active', () => {
    const baseGroup = {
      rate_multiplier: 1,
      discount_enabled: true,
      discount_rate_multiplier: 0.6,
      discount_expires_at: '2026-12-29T12:00:00.000Z',
    }
    expect(computeEffectiveMultiplier({ ...baseGroup, user_rate_multiplier: 0.8 }, now)).toBe(0.6)
    expect(getDiscountOriginalMultiplier({ ...baseGroup, user_rate_multiplier: 0.8 }, now)).toBe(0.8)

    expect(computeEffectiveMultiplier({ ...baseGroup, user_rate_multiplier: 0.4 }, now)).toBe(0.4)
    expect(computeEffectiveMultiplier({ ...baseGroup, user_rate_multiplier: null }, now)).toBe(0.6)

    // VIP permanent custom rate <= discount_rate_multiplier takes precedence (not treated as timed discount)
    expect(isUserRateBetterOrEqualToDiscount({ ...baseGroup, user_rate_multiplier: 0.4 })).toBe(true)
    expect(isUserRateBetterOrEqualToDiscount({ ...baseGroup, user_rate_multiplier: 0.6 })).toBe(true)
    expect(isUserRateBetterOrEqualToDiscount({ ...baseGroup, user_rate_multiplier: 0.8 })).toBe(false)
    expect(isUserRateBetterOrEqualToDiscount({ ...baseGroup, user_rate_multiplier: null })).toBe(false)

    expect(isTimedDiscountAppliedForUser({ ...baseGroup, user_rate_multiplier: 0.4 }, now)).toBe(false)
    expect(isTimedDiscountAppliedForUser({ ...baseGroup, user_rate_multiplier: 0.6 }, now)).toBe(false)
    expect(isTimedDiscountAppliedForUser({ ...baseGroup, user_rate_multiplier: 0.8 }, now)).toBe(true)
    expect(isTimedDiscountAppliedForUser({ ...baseGroup, user_rate_multiplier: null }, now)).toBe(true)
  })

  it('validates group discount form inputs cleanly', () => {
    expect(
      validateGroupDiscountInput({
        enabled: false,
        baseRateMultiplier: 1,
        rateMultiplier: null,
        expiresAt: '',
        nowMs: now,
      })
    ).toBe('')
    expect(
      validateGroupDiscountInput({
        enabled: true,
        baseRateMultiplier: 1,
        rateMultiplier: null,
        expiresAt: '2026-12-29T12:00:00.000Z',
        nowMs: now,
      })
    ).toBe('groupDiscount.admin.rateInvalid')
    expect(
      validateGroupDiscountInput({
        enabled: true,
        baseRateMultiplier: 1,
        rateMultiplier: 1,
        expiresAt: '2026-12-29T12:00:00.000Z',
        nowMs: now,
      })
    ).toBe('groupDiscount.admin.rateMustBeLower')
    expect(
      validateGroupDiscountInput({
        enabled: true,
        baseRateMultiplier: 1,
        rateMultiplier: 0.7,
        expiresAt: '',
        nowMs: now,
      })
    ).toBe('groupDiscount.admin.expiresRequired')
    expect(
      validateGroupDiscountInput({
        enabled: true,
        baseRateMultiplier: 1,
        rateMultiplier: 0.7,
        expiresAt: '2026-12-29T09:00:00.000Z',
        nowMs: now,
      })
    ).toBe('groupDiscount.admin.expiresMustBeFuture')
    expect(
      validateGroupDiscountInput({
        enabled: true,
        baseRateMultiplier: 1,
        rateMultiplier: 0.7,
        startsAt: '2026-12-29T13:00:00.000Z',
        expiresAt: '2026-12-29T12:00:00.000Z',
        nowMs: now,
      })
    ).toBe('groupDiscount.admin.startBeforeEnd')
    expect(
      validateGroupDiscountInput({
        enabled: true,
        baseRateMultiplier: 1,
        rateMultiplier: 0.7,
        startsAt: '2026-12-29T11:00:00.000Z',
        expiresAt: '2026-12-29T12:00:00.000Z',
        nowMs: now,
      })
    ).toBe('')
  })

  it('formats fold labels in Chinese and English', () => {
    expect(formatDiscountFold(1, 0.6, 'zh')).toBe('6折')
    expect(formatDiscountFold(1, 0.75, 'zh')).toBe('7.5折')
    expect(formatDiscountFold(1, 0, 'zh')).toBe('限时免费')
    expect(formatDiscountFold(1, 0.6, 'en')).toBe('40% off')
    expect(formatDiscountFold(1, 0, 'en')).toBe('Free')
    expect(formatDiscountFold(1, 1, 'zh')).toBe('')
  })

  it('formats countdowns and rebate expiry severity', () => {
    expect(formatDiscountCountdown('2026-12-29T12:30:05.000Z', now, 'zh')).toBe('02:30:05')
    expect(formatDiscountCountdown('2026-12-31T11:00:00.000Z', now, 'zh')).toBe('2天 01:00:00')
    expect(formatDiscountCountdown('2026-12-29T09:00:00.000Z', now, 'en')).toBe('')

    expect(rebateExpirySeverity('2026-12-29T09:00:00.000Z', now)).toBe('expired')
    expect(rebateExpirySeverity('2026-12-30T05:00:00.000Z', now)).toBe('critical')
    expect(rebateExpirySeverity('2026-12-31T10:00:00.000Z', now)).toBe('warning')
    expect(rebateExpirySeverity('2027-01-20T10:00:00.000Z', now)).toBe('normal')
  })
})
