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
  return Math.abs(roundRechargeAmount(value) - value) < AMOUNT_EPSILON
}

function parseRawNumber(raw: unknown): number {
  if (raw === null || raw === undefined) return NaN
  if (typeof raw === 'string' && raw.trim() === '') return NaN
  return Number(raw)
}

function isBlankCap(raw: unknown): boolean {
  return raw === null || raw === undefined || (typeof raw === 'string' && raw.trim() === '')
}

/**
 * Preserves raw tier rows (including tiny/invalid caps, out-of-range percents,
 * >2 decimal values, and duplicate min_amount rows) when hydrating the admin
 * editor from server settings so `validateFirstRechargeTiers` surfaces dirty
 * data instead of silently dropping or coercing it.
 */
export function parseFirstRechargeTiersForEditor(raw: unknown): FirstRechargeBonusTier[] {
  if (!Array.isArray(raw)) return []
  const out: FirstRechargeBonusTier[] = []
  for (const entry of raw) {
    if (!entry || typeof entry !== 'object') continue
    const obj = entry as Record<string, unknown>
    out.push({
      min_amount: parseRawNumber(obj.min_amount),
      bonus_percent: parseRawNumber(obj.bonus_percent),
      max_bonus_amount: isBlankCap(obj.max_bonus_amount) ? null : parseRawNumber(obj.max_bonus_amount),
    })
  }
  return out
}

export function normalizeFirstRechargeTiers(
  raw: unknown
): FirstRechargeBonusTier[] {
  if (!Array.isArray(raw)) return []
  const seen = new Set<string>()
  const out: FirstRechargeBonusTier[] = []
  for (const entry of raw) {
    if (!entry || typeof entry !== 'object') continue
    const obj = entry as Record<string, unknown>
    const rawMin = parseRawNumber(obj.min_amount)
    const rawPct = parseRawNumber(obj.bonus_percent)
    if (
      !Number.isFinite(rawMin) ||
      rawMin < 0.01 ||
      !hasAtMostTwoDecimals(rawMin) ||
      !Number.isFinite(rawPct) ||
      rawPct < 0.01 ||
      rawPct > 100 ||
      !hasAtMostTwoDecimals(rawPct)
    ) {
      continue
    }
    const rawCap = obj.max_bonus_amount
    let cap: number | null = null
    if (!isBlankCap(rawCap)) {
      const rawCapNum = parseRawNumber(rawCap)
      // Fail closed: never coerce tiny positive caps (0 < cap < 0.01) or invalid
      // caps into `null` (unlimited bonus); reject the malformed tier instead.
      if (!Number.isFinite(rawCapNum) || rawCapNum < 0.01 || !hasAtMostTwoDecimals(rawCapNum)) {
        continue
      }
      cap = roundRechargeAmount(rawCapNum)
    }
    const min = roundRechargeAmount(rawMin)
    const key = min.toFixed(2)
    if (seen.has(key)) continue
    seen.add(key)
    out.push({
      min_amount: min,
      bonus_percent: roundRechargeAmount(rawPct),
      max_bonus_amount: cap,
    })
  }
  return out.sort((a, b) => a.min_amount - b.min_amount)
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
