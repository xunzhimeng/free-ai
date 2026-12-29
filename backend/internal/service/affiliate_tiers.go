package service

import (
	"encoding/json"
	"math"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	AffiliateTierQualificationPaid       = "paid"
	AffiliateTierQualificationRegistered = "registered"
	AffiliateTierQualificationDefault    = AffiliateTierQualificationPaid

	AffiliateRebateValidityDaysDefault = 60
	AffiliateRebateValidityDaysMin     = 1
	AffiliateRebateValidityDaysMax     = 3650

	RankingsEnabledDefault    = true
	RankingsShowAmountDefault = true

	defaultAffiliateRebateTiersJSON = `[{"min_invites":1,"max_invites":5,"rate_percent":3},{"min_invites":6,"max_invites":20,"rate_percent":5},{"min_invites":21,"max_invites":null,"rate_percent":7}]`
)

// AffiliateRebateTier 定义一档邀请返现阶梯规则。
// MaxInvites 为 nil 表示无上限（封顶档）。
type AffiliateRebateTier struct {
	MinInvites  int     `json:"min_invites"`
	MaxInvites  *int    `json:"max_invites"`
	RatePercent float64 `json:"rate_percent"`
}

// AffiliateNextTier 表示距离下一档还差多少人。已是最高档时为 nil。
type AffiliateNextTier struct {
	MinInvites       int     `json:"min_invites"`
	RatePercent      float64 `json:"rate_percent"`
	RemainingInvites int     `json:"remaining_invites"`
}

// DefaultAffiliateRebateTiers 返回默认阶梯：<=5人 3%，6-20人 5%，>20人 7% 封顶。
func DefaultAffiliateRebateTiers() []AffiliateRebateTier {
	return []AffiliateRebateTier{
		{MinInvites: 1, MaxInvites: intPtr(5), RatePercent: 3},
		{MinInvites: 6, MaxInvites: intPtr(20), RatePercent: 5},
		{MinInvites: 21, MaxInvites: nil, RatePercent: 7},
	}
}

func NormalizeAffiliateTierQualification(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case AffiliateTierQualificationRegistered:
		return AffiliateTierQualificationRegistered
	case AffiliateTierQualificationPaid:
		return AffiliateTierQualificationPaid
	default:
		return AffiliateTierQualificationDefault
	}
}

func ClampAffiliateRebateValidityDays(days int) int {
	if days <= 0 {
		return AffiliateRebateValidityDaysDefault
	}
	if days < AffiliateRebateValidityDaysMin {
		return AffiliateRebateValidityDaysMin
	}
	if days > AffiliateRebateValidityDaysMax {
		return AffiliateRebateValidityDaysMax
	}
	return days
}

// ValidateAndNormalizeAffiliateRebateTiers 校验并归一化阶梯规则：
//   - 1..20 档；
//   - 每档 rate_percent 在 [0, 100] 且有限；
//   - 前 N-1 档必须有正整数 max_invites 且严格递增，下一档 min_invites 自动承接上一档 max_invites + 1（首档归一化为 1）；
//   - 最后一档 max_invites 归一化为 nil（无上限封顶档）。
func ValidateAndNormalizeAffiliateRebateTiers(tiers []AffiliateRebateTier) ([]AffiliateRebateTier, error) {
	if len(tiers) == 0 || len(tiers) > 20 {
		return nil, infraerrors.BadRequest("INVALID_AFFILIATE_TIERS", "affiliate_rebate_tiers must contain between 1 and 20 tiers")
	}

	out := make([]AffiliateRebateTier, len(tiers))
	prevMax := 0
	for i, t := range tiers {
		if math.IsNaN(t.RatePercent) || math.IsInf(t.RatePercent, 0) || t.RatePercent < AffiliateRebateRateMin || t.RatePercent > AffiliateRebateRateMax {
			return nil, infraerrors.BadRequest("INVALID_AFFILIATE_TIERS", "tier rate_percent must be between 0 and 100")
		}
		minInv := prevMax + 1
		if i == 0 && t.MinInvites == 0 {
			minInv = 1
		} else if t.MinInvites > 0 && t.MinInvites != minInv {
			return nil, infraerrors.BadRequest("INVALID_AFFILIATE_TIERS", "tier min_invites must be contiguous starting at 1")
		}

		isLast := i == len(tiers)-1
		if isLast {
			if t.MaxInvites != nil && *t.MaxInvites > 0 {
				return nil, infraerrors.BadRequest("INVALID_AFFILIATE_TIERS", "the final tier must have max_invites = null (unlimited cap tier)")
			}
			out[i] = AffiliateRebateTier{
				MinInvites:  minInv,
				MaxInvites:  nil,
				RatePercent: roundTo(t.RatePercent, 2),
			}
			continue
		}

		if t.MaxInvites == nil || *t.MaxInvites < minInv {
			return nil, infraerrors.BadRequest("INVALID_AFFILIATE_TIERS", "non-final tier max_invites must be >= min_invites")
		}
		maxVal := *t.MaxInvites
		out[i] = AffiliateRebateTier{
			MinInvites:  minInv,
			MaxInvites:  intPtr(maxVal),
			RatePercent: roundTo(t.RatePercent, 2),
		}
		prevMax = maxVal
	}
	return out, nil
}

func ParseAffiliateRebateTiersOrDefault(raw string) []AffiliateRebateTier {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultAffiliateRebateTiers()
	}
	var parsed []AffiliateRebateTier
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return DefaultAffiliateRebateTiers()
	}
	normalized, err := ValidateAndNormalizeAffiliateRebateTiers(parsed)
	if err != nil {
		return DefaultAffiliateRebateTiers()
	}
	return normalized
}

func EqualAffiliateRebateTiers(a, b []AffiliateRebateTier) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].MinInvites != b[i].MinInvites || a[i].RatePercent != b[i].RatePercent {
			return false
		}
		if (a[i].MaxInvites == nil) != (b[i].MaxInvites == nil) {
			return false
		}
		if a[i].MaxInvites != nil && *a[i].MaxInvites != *b[i].MaxInvites {
			return false
		}
	}
	return true
}

// EvaluateAffiliateRebateTier 根据有效邀请人数（0 人同样命中第一档起始档）计算当前生效返现百分比与下一档进度。
func EvaluateAffiliateRebateTier(tiers []AffiliateRebateTier, inviteCount int) (float64, *AffiliateNextTier) {
	if len(tiers) == 0 {
		tiers = DefaultAffiliateRebateTiers()
	}
	if inviteCount < 0 {
		inviteCount = 0
	}
	for i, tier := range tiers {
		if tier.MaxInvites == nil || inviteCount <= *tier.MaxInvites {
			var next *AffiliateNextTier
			if i+1 < len(tiers) {
				nextMin := tiers[i+1].MinInvites
				rem := nextMin - inviteCount
				if rem < 0 {
					rem = 0
				}
				next = &AffiliateNextTier{
					MinInvites:       nextMin,
					RatePercent:      tiers[i+1].RatePercent,
					RemainingInvites: rem,
				}
			}
			return clampAffiliateRebateRate(tier.RatePercent), next
		}
	}
	last := tiers[len(tiers)-1]
	return clampAffiliateRebateRate(last.RatePercent), nil
}
