import type { AffiliateRebateTier } from '@/types'

/**
 * Shared client-side validator mirroring backend ValidateAndNormalizeAffiliateRebateTiers
 * (`backend/internal/service/affiliate_tiers.go`).
 * Returns an i18n key under `admin.settings.features.affiliate.*`, or '' when valid.
 */
export function validateAffiliateRebateTiers(tiers: AffiliateRebateTier[] | null | undefined): string {
  if (!tiers || tiers.length === 0 || tiers.length > 20) {
    return 'admin.settings.features.affiliate.tierValidationCount'
  }
  let prevMax = 0
  for (let i = 0; i < tiers.length; i++) {
    const cur = tiers[i]
    if (!Number.isFinite(cur.rate_percent) || cur.rate_percent < 0 || cur.rate_percent > 100) {
      return 'admin.settings.features.affiliate.tierValidationRate'
    }
    if (i === 0) {
      if (!Number.isInteger(cur.min_invites) || (cur.min_invites !== 0 && cur.min_invites !== 1)) {
        return 'admin.settings.features.affiliate.tierValidationFirstMin'
      }
    } else if (!Number.isInteger(cur.min_invites) || cur.min_invites !== prevMax + 1) {
      return 'admin.settings.features.affiliate.tierValidationContiguous'
    }

    const effectiveMin = i === 0 && cur.min_invites === 0 ? 1 : cur.min_invites
    const isLast = i === tiers.length - 1
    if (isLast) {
      if (cur.max_invites !== null && cur.max_invites > 0) {
        return 'admin.settings.features.affiliate.tierValidationFinalUnlimited'
      }
      continue
    }

    if (cur.max_invites === null || !Number.isInteger(cur.max_invites) || cur.max_invites < effectiveMin) {
      return 'admin.settings.features.affiliate.tierValidationNonFinalMax'
    }
    prevMax = cur.max_invites
  }
  return ''
}
