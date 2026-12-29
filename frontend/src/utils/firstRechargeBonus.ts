import type {
  AppliedPromoSource,
  FirstRechargeBonusTier,
  FirstRechargeStackMode,
} from '@/types/payment'
import { calculateRechargeBonus, roundRechargeAmount, type RechargeBonusQuote } from './rechargeBonus'

export const DEFAULT_FIRST_RECHARGE_WINDOW_HOURS = 72
export const DEFAULT_FIRST_RECHARGE_VALIDITY_DAYS = 30
export const DEFAULT_AFFILIATE_VALIDITY_DAYS = 60

const AMOUNT_EPSILON = 1e-9

export const DEFAULT_FIRST_RECHARGE_TIERS: FirstRechargeBonusTier[] = [
  { min_amount: 10, bonus_percent: 5 },
  { min_amount: 50, bonus_percent: 8 },
  { min_amount: 100, bonus_percent: 10 },
]

export interface FirstRechargeBonusQuote {
  percent: number
  bonus: number
  minAmount: number
  capped: boolean
}

export interface NextFirstRechargeTierHint {
  minAmount: number
  bonusPercent: number
  remainingAmount: number
}

function hasAtMostTwoDecimals(value: number): boolean {
  if (!Number.isFinite(value)) return false
  return Math.abs(value * 100 - Math.round(value * 100)) < 1e-6
}

export function normalizeFirstRechargeTiers(
  raw: unknown
): FirstRechargeBonusTier[] {
  if (!Array.isArray(raw)) return []
  const byMin = new Map<number, FirstRechargeBonusTier>()
  for (const entry of raw) {
    if (!entry || typeof entry !== 'object') continue
    const obj = entry as Record<string, unknown>
    const min = roundRechargeAmount(Number(obj.min_amount))
    const pct = roundRechargeAmount(Number(obj.bonus_percent))
    if (!Number.isFinite(min) || min < 0.01 || !Number.isFinite(pct) || pct < 0.01 || pct > 100) {
      continue
    }
    const rawCap = obj.max_bonus_amount
    const cap =
      rawCap === null || rawCap === undefined || rawCap === ''
        ? null
        : roundRechargeAmount(Number(rawCap))
    byMin.set(min, {
      min_amount: min,
      bonus_percent: pct,
      ...(cap !== null && Number.isFinite(cap) && cap >= 0.01
        ? { max_bonus_amount: cap }
        : { max_bonus_amount: null }),
    })
  }
  return [...byMin.values()].sort((a, b) => a.min_amount - b.min_amount)
}

export function quoteFirstRechargeBonus(
  tiers: FirstRechargeBonusTier[],
  inputAmount: number,
  multiplier = 1
): FirstRechargeBonusQuote {
  if (!Number.isFinite(inputAmount) || inputAmount <= 0 || tiers.length === 0) {
    return { percent: 0, bonus: 0, minAmount: 0, capped: false }
  }
  const safeMult = Number.isFinite(multiplier) && multiplier > 0 ? multiplier : 1
  const normalized = normalizeFirstRechargeTiers(tiers)
  let matched: FirstRechargeBonusTier | null = null
  for (const tier of normalized) {
    if (inputAmount + AMOUNT_EPSILON >= tier.min_amount) matched = tier
    else break
  }
  if (!matched) return { percent: 0, bonus: 0, minAmount: 0, capped: false }

  const baseCredited = roundRechargeAmount(inputAmount * safeMult)
  let bonus = calculateRechargeBonus(baseCredited, matched.bonus_percent)
  let capped = false
  if (matched.max_bonus_amount != null && matched.max_bonus_amount > 0 && bonus > matched.max_bonus_amount) {
    bonus = roundRechargeAmount(matched.max_bonus_amount)
    capped = true
  }
  return {
    percent: matched.bonus_percent,
    bonus,
    minAmount: matched.min_amount,
    capped,
  }
}

export function nextFirstRechargeTier(
  tiers: FirstRechargeBonusTier[],
  inputAmount: number
): NextFirstRechargeTierHint | null {
  const normalized = normalizeFirstRechargeTiers(tiers)
  const amount = Number.isFinite(inputAmount) && inputAmount > 0 ? inputAmount : 0
  for (const tier of normalized) {
    if (amount + AMOUNT_EPSILON < tier.min_amount) {
      return {
        minAmount: tier.min_amount,
        bonusPercent: tier.bonus_percent,
        remainingAmount: roundRechargeAmount(tier.min_amount - amount),
      }
    }
  }
  return null
}

/**
 * Selects the winning recharge promo mirroring backend `best_of` / `exclusive` semantics.
 * On equal benefit in `best_of`, regular permanent bonus wins over expiring first-recharge bonus.
 */
export function selectBestRechargePromo(params: {
  regularQuote: RechargeBonusQuote
  firstRechargeQuote: FirstRechargeBonusQuote
  eligibleFirstRecharge: boolean
  stackMode: FirstRechargeStackMode
  couponSelected: boolean
  couponFirstRechargeBonusAmount?: number
  couponAppliedPromoSource?: AppliedPromoSource
  multiplier?: number
}): {
  source: AppliedPromoSource
  firstRechargeBonusAmount: number
  useRegularBonus: boolean
} {
  if (params.couponSelected) {
    const quotedBonus =
      params.eligibleFirstRecharge &&
      typeof params.couponFirstRechargeBonusAmount === 'number' &&
      Number.isFinite(params.couponFirstRechargeBonusAmount) &&
      params.couponFirstRechargeBonusAmount > 0
        ? roundRechargeAmount(params.couponFirstRechargeBonusAmount)
        : 0
    if (quotedBonus > 0) {
      return {
        source: params.couponAppliedPromoSource || 'first_recharge',
        firstRechargeBonusAmount: quotedBonus,
        useRegularBonus: false,
      }
    }
    return {
      source: params.couponAppliedPromoSource || 'coupon',
      firstRechargeBonusAmount: 0,
      useRegularBonus: false,
    }
  }

  // quoteRechargeBonus already normalizes both bonus and discount benefits into USD `bonus`.
  const regularBenefitUsd = params.regularQuote.bonus
  const firstBonusUsd = params.eligibleFirstRecharge ? params.firstRechargeQuote.bonus : 0

  if (params.eligibleFirstRecharge && params.stackMode === 'exclusive') {
    if (firstBonusUsd > 0) {
      return { source: 'first_recharge', firstRechargeBonusAmount: firstBonusUsd, useRegularBonus: false }
    }
    return { source: 'none', firstRechargeBonusAmount: 0, useRegularBonus: false }
  }

  if (firstBonusUsd > 0 && firstBonusUsd > regularBenefitUsd) {
    return { source: 'first_recharge', firstRechargeBonusAmount: firstBonusUsd, useRegularBonus: false }
  }
  if (params.regularQuote.percent > 0 || regularBenefitUsd > 0) {
    return { source: 'regular_bonus', firstRechargeBonusAmount: 0, useRegularBonus: true }
  }
  return { source: 'none', firstRechargeBonusAmount: 0, useRegularBonus: false }
}

export function validateFirstRechargeTiers(
  tiers: FirstRechargeBonusTier[],
  options?: { requireAtLeastOne?: boolean }
): string {
  if (options?.requireAtLeastOne && tiers.length === 0) {
    return 'admin.settings.payment.firstRecharge.validationMinTiers'
  }
  if (tiers.length > 20) return 'admin.settings.payment.firstRecharge.validationMaxTiers'
  let prevMin = -1
  for (const tier of tiers) {
    if (!Number.isFinite(tier.min_amount) || tier.min_amount < 0.01) {
      return 'admin.settings.payment.firstRecharge.validationMinAmount'
    }
    if (!hasAtMostTwoDecimals(tier.min_amount)) {
      return 'admin.settings.payment.firstRecharge.validationDecimals'
    }
    if (tier.min_amount <= prevMin + AMOUNT_EPSILON) {
      return 'admin.settings.payment.firstRecharge.validationOrder'
    }
    if (!Number.isFinite(tier.bonus_percent) || tier.bonus_percent < 0.01 || tier.bonus_percent > 100) {
      return 'admin.settings.payment.firstRecharge.validationPercent'
    }
    if (!hasAtMostTwoDecimals(tier.bonus_percent)) {
      return 'admin.settings.payment.firstRecharge.validationDecimals'
    }
    if (tier.max_bonus_amount !== null && tier.max_bonus_amount !== undefined) {
      if (!Number.isFinite(tier.max_bonus_amount) || tier.max_bonus_amount < 0.01) {
        return 'admin.settings.payment.firstRecharge.validationCap'
      }
      if (!hasAtMostTwoDecimals(tier.max_bonus_amount)) {
        return 'admin.settings.payment.firstRecharge.validationDecimals'
      }
    }
    prevMin = tier.min_amount
  }
  return ''
}
