import { describe, expect, it } from 'vitest'
import {
  DEFAULT_AFFILIATE_VALIDITY_DAYS,
  DEFAULT_FIRST_RECHARGE_TIERS,
  DEFAULT_FIRST_RECHARGE_VALIDITY_DAYS,
  DEFAULT_FIRST_RECHARGE_WINDOW_HOURS,
  nextFirstRechargeTier,
  normalizeFirstRechargeTiers,
  parseFirstRechargeTiersForEditor,
  quoteFirstRechargeBonus,
  selectBestRechargePromo,
  validateFirstRechargeTiers,
} from '../firstRechargeBonus'
import { quoteRechargeBonus } from '../rechargeBonus'

describe('firstRechargeBonus helpers', () => {
  it('uses locked defaults (5/8/10%, 72h window, 30d bonus, 60d affiliate)', () => {
    expect(DEFAULT_FIRST_RECHARGE_TIERS).toEqual([
      { min_amount: 10, bonus_percent: 5 },
      { min_amount: 50, bonus_percent: 8 },
      { min_amount: 100, bonus_percent: 10 },
    ])
    expect(DEFAULT_FIRST_RECHARGE_WINDOW_HOURS).toBe(72)
    expect(DEFAULT_FIRST_RECHARGE_VALIDITY_DAYS).toBe(30)
    expect(DEFAULT_AFFILIATE_VALIDITY_DAYS).toBe(60)
  })

  it('quotes matching tier and applies optional max_bonus_amount cap', () => {
    expect(quoteFirstRechargeBonus(DEFAULT_FIRST_RECHARGE_TIERS, 9.99)).toEqual({
      percent: 0,
      bonus: 0,
      minAmount: 0,
      capped: false,
    })
    expect(quoteFirstRechargeBonus(DEFAULT_FIRST_RECHARGE_TIERS, 10).bonus).toBe(0.5)
    expect(quoteFirstRechargeBonus(DEFAULT_FIRST_RECHARGE_TIERS, 50).bonus).toBe(4)
    expect(quoteFirstRechargeBonus(DEFAULT_FIRST_RECHARGE_TIERS, 100).bonus).toBe(10)

    const capped = quoteFirstRechargeBonus(
      [{ min_amount: 100, bonus_percent: 10, max_bonus_amount: 15 }],
      500
    )
    expect(capped).toEqual({ percent: 10, bonus: 15, minAmount: 100, capped: true })
  })

  it('computes next tier hint accurately', () => {
    expect(nextFirstRechargeTier(DEFAULT_FIRST_RECHARGE_TIERS, 30)).toEqual({
      minAmount: 50,
      bonusPercent: 8,
      remainingAmount: 20,
    })
    expect(nextFirstRechargeTier(DEFAULT_FIRST_RECHARGE_TIERS, 100)).toBeNull()
  })

  it('picks best_of promo (ties favor regular permanent bonus), handles exclusive & coupon', () => {
    const first = quoteFirstRechargeBonus(DEFAULT_FIRST_RECHARGE_TIERS, 100) // $10
    const lowerRegular = quoteRechargeBonus([{ min_amount: 100, bonus_percent: 5 }], 100) // $5
    expect(
      selectBestRechargePromo({
        regularQuote: lowerRegular,
        firstRechargeQuote: first,
        eligibleFirstRecharge: true,
        stackMode: 'best_of',
        couponSelected: false,
      })
    ).toEqual({ source: 'first_recharge', firstRechargeBonusAmount: 10, useRegularBonus: false })

    const equalRegular = quoteRechargeBonus([{ min_amount: 100, bonus_percent: 10 }], 100) // $10
    expect(
      selectBestRechargePromo({
        regularQuote: equalRegular,
        firstRechargeQuote: first,
        eligibleFirstRecharge: true,
        stackMode: 'best_of',
        couponSelected: false,
      })
    ).toEqual({ source: 'regular_bonus', firstRechargeBonusAmount: 0, useRegularBonus: true })

    expect(
      selectBestRechargePromo({
        regularQuote: equalRegular,
        firstRechargeQuote: first,
        eligibleFirstRecharge: true,
        stackMode: 'exclusive',
        couponSelected: false,
      })
    ).toEqual({ source: 'first_recharge', firstRechargeBonusAmount: 10, useRegularBonus: false })

    expect(
      selectBestRechargePromo({
        regularQuote: equalRegular,
        firstRechargeQuote: first,
        eligibleFirstRecharge: true,
        stackMode: 'best_of',
        couponSelected: true,
      })
    ).toEqual({ source: 'coupon', firstRechargeBonusAmount: 0, useRegularBonus: false })

    // Stackable coupon with server-quoted first-recharge bonus preserves coexistence
    expect(
      selectBestRechargePromo({
        regularQuote: lowerRegular,
        firstRechargeQuote: first,
        eligibleFirstRecharge: true,
        stackMode: 'best_of',
        couponSelected: true,
        couponFirstRechargeBonusAmount: 8.5,
        couponAppliedPromoSource: 'first_recharge',
      })
    ).toEqual({ source: 'first_recharge', firstRechargeBonusAmount: 8.5, useRegularBonus: false })
  })

  it('validates tiers strictly', () => {
    expect(validateFirstRechargeTiers(DEFAULT_FIRST_RECHARGE_TIERS)).toBe('')
    expect(validateFirstRechargeTiers([])).toBe('')
    expect(validateFirstRechargeTiers([], { requireAtLeastOne: true })).toContain('validationMinTiers')
    expect(validateFirstRechargeTiers([{ min_amount: 0, bonus_percent: 5 }])).toContain('validationMinAmount')
    expect(validateFirstRechargeTiers([{ min_amount: 10, bonus_percent: 0.005 }])).toContain('validationPercent')
    expect(validateFirstRechargeTiers([{ min_amount: 10.123, bonus_percent: 5 }])).toContain('validationDecimals')
    expect(validateFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5.555 }])).toContain('validationDecimals')
    expect(validateFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 1.234 }])).toContain('validationDecimals')
    expect(validateFirstRechargeTiers([
      { min_amount: 50, bonus_percent: 5 },
      { min_amount: 50, bonus_percent: 8 },
    ])).toContain('validationOrder')
    expect(validateFirstRechargeTiers([{ min_amount: 10, bonus_percent: 0 }])).toContain('validationPercent')
    expect(validateFirstRechargeTiers([{ min_amount: 10, bonus_percent: 100.004 }])).toContain('validationPercent')
    expect(validateFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: -1 }])).toContain('validationCap')
    expect(validateFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 0 }])).toContain('validationCap')
    expect(validateFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 0.004 }])).toContain('validationCap')
  })

  it('rejects tiny/malformed caps and >2-decimal values in normalizeFirstRechargeTiers instead of coercing cap to unlimited', () => {
    // 0 < max_bonus_amount < 0.01 must NEVER be silently turned into null (unlimited)
    expect(
      normalizeFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 0.004 }])
    ).toEqual([])
    expect(
      normalizeFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 0.005 }])
    ).toEqual([])
    expect(
      normalizeFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 0 }])
    ).toEqual([])
    expect(
      normalizeFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: -5 }])
    ).toEqual([])
    expect(
      normalizeFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 1.234 }])
    ).toEqual([])
    expect(
      normalizeFirstRechargeTiers([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 'invalid' as any }])
    ).toEqual([])

    // Out-of-range / >2 decimal percent or min_amount must not be rounded into validity
    expect(normalizeFirstRechargeTiers([{ min_amount: 10, bonus_percent: 100.004 }])).toEqual([])
    expect(normalizeFirstRechargeTiers([{ min_amount: 10.004, bonus_percent: 5 }])).toEqual([])

    // Fail-closed quoting: tiny cap tier grants 0 bonus rather than unlimited bonus
    expect(
      quoteFirstRechargeBonus(
        [{ min_amount: 10, bonus_percent: 50, max_bonus_amount: 0.004 }],
        1000
      )
    ).toEqual({ percent: 0, bonus: 0, minAmount: 0, capped: false })

    // Duplicate min_amount keeps first occurrence (matching backend parseFirstRechargeBonusTiers)
    expect(
      normalizeFirstRechargeTiers([
        { min_amount: 50, bonus_percent: 5, max_bonus_amount: 10 },
        { min_amount: 50, bonus_percent: 20, max_bonus_amount: null },
      ])
    ).toEqual([{ min_amount: 50, bonus_percent: 5, max_bonus_amount: 10 }])

    // Explicit blank/null cap remains uncapped
    expect(
      normalizeFirstRechargeTiers([
        { min_amount: 10, bonus_percent: 5, max_bonus_amount: null },
        { min_amount: 50, bonus_percent: 8, max_bonus_amount: '' as any },
      ])
    ).toEqual([
      { min_amount: 10, bonus_percent: 5, max_bonus_amount: null },
      { min_amount: 50, bonus_percent: 8, max_bonus_amount: null },
    ])
  })

  it('preserves dirty caps, percents, and duplicate min_amount in parseFirstRechargeTiersForEditor for validation', () => {
    const tinyCapTiers = parseFirstRechargeTiersForEditor([
      { min_amount: 10, bonus_percent: 5, max_bonus_amount: 0.004 },
    ])
    expect(tinyCapTiers).toEqual([{ min_amount: 10, bonus_percent: 5, max_bonus_amount: 0.004 }])
    expect(validateFirstRechargeTiers(tinyCapTiers)).toContain('validationCap')

    const duplicateTiers = parseFirstRechargeTiersForEditor([
      { min_amount: 50, bonus_percent: 5 },
      { min_amount: 50, bonus_percent: 8 },
    ])
    expect(duplicateTiers).toHaveLength(2)
    expect(validateFirstRechargeTiers(duplicateTiers)).toContain('validationOrder')

    const overPercentTiers = parseFirstRechargeTiersForEditor([
      { min_amount: 10, bonus_percent: 100.004 },
    ])
    expect(validateFirstRechargeTiers(overPercentTiers)).toContain('validationPercent')
  })

  it('rounds baseCredited first and applies epsilon half-up tolerance aligned with backend decimal', () => {
    expect(quoteFirstRechargeBonus([{ min_amount: 10, bonus_percent: 10 }], 10, 0.1005).bonus).toBe(0.1)
    expect(quoteFirstRechargeBonus([{ min_amount: 10, bonus_percent: 5 }], 10 - 5e-10).percent).toBe(5)
    expect(quoteFirstRechargeBonus([{ min_amount: 10, bonus_percent: 5 }], 1.005).bonus).toBe(0)
    expect(quoteFirstRechargeBonus([{ min_amount: 10, bonus_percent: 10 }], 10.05).bonus).toBe(1.01)
    // 38.5 * 3 / 100 = 1.155 -> half-up to 1.16 matching backend decimal.Round(2)
    expect(quoteFirstRechargeBonus([{ min_amount: 10, bonus_percent: 3 }], 38.5).bonus).toBe(1.16)
  })
})
