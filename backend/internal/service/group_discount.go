package service

import (
	"errors"
	"math"
	"time"
)

// IsDiscountActiveAt 判断指定时刻 now 分组限时打折是否正在生效。
//   - 未开启 / 未配置折扣倍率或到期时间 / 倍率非法 → false
//   - 配置了开始时间且 now < DiscountStartsAt → false（未开始，scheduled 态）
//   - now >= DiscountExpiresAt → false（已到期，零延迟自动回切原倍率）
func (g *Group) IsDiscountActiveAt(now time.Time) bool {
	if g == nil || !g.DiscountEnabled || g.DiscountRateMultiplier == nil || g.DiscountExpiresAt == nil {
		return false
	}
	rate := *g.DiscountRateMultiplier
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
		return false
	}
	if g.DiscountStartsAt != nil && now.Before(*g.DiscountStartsAt) {
		return false
	}
	return now.Before(*g.DiscountExpiresAt)
}

// EffectiveRateMultiplierAt 返回指定时刻 now 的分组基础生效倍率（未叠加用户专属倍率与高峰因子）。
// 限时打折生效时返回 DiscountRateMultiplier，否则返回原 RateMultiplier。
func (g *Group) EffectiveRateMultiplierAt(now time.Time) float64 {
	if g == nil {
		return 1.0
	}
	if g.IsDiscountActiveAt(now) {
		return *g.DiscountRateMultiplier
	}
	return g.RateMultiplier
}

// ResolveCustomerRateMultiplier 结合用户专属分组倍率（userOverride）与分组限时打折计算生效倍率：
//   - 无用户专属倍率时返回 EffectiveRateMultiplierAt(now)；
//   - 有用户专属倍率且限时打折正在生效时取 min(*userOverride, discountRate)（折上取优，避免 VIP 价格高于活动价）；
//   - 有用户专属倍率且限时打折未生效时返回 *userOverride。
func (g *Group) ResolveCustomerRateMultiplier(userOverride *float64, now time.Time) float64 {
	if g == nil {
		if userOverride != nil {
			return *userOverride
		}
		return 1.0
	}
	effectiveGroup := g.EffectiveRateMultiplierAt(now)
	if userOverride == nil {
		return effectiveGroup
	}
	if g.IsDiscountActiveAt(now) && effectiveGroup < *userOverride {
		return effectiveGroup
	}
	return *userOverride
}

// WithoutTimedDiscount 返回清除限时打折字段后的浅拷贝。
// 子站目录与代理计费分组须统一屏蔽主站限时打折，确保展示、选组与实际计费口径完全一致。
func (g Group) WithoutTimedDiscount() Group {
	g.DiscountEnabled = false
	g.DiscountRateMultiplier = nil
	g.DiscountStartsAt = nil
	g.DiscountExpiresAt = nil
	return g
}

// NormalizeGroupDiscountConfig 归一化分组限时打折字段：
//   - 当未显式修改折扣配置且已开启的折扣在当前时刻已过期时，自动归一化为 discount_enabled=false（避免阻塞分组其他字段编辑）。
func NormalizeGroupDiscountConfig(
	enabled bool,
	discountRate *float64,
	startsAt, expiresAt *time.Time,
	now time.Time,
	discountTouched bool,
) (bool, *float64, *time.Time, *time.Time) {
	if discountRate != nil {
		v := *discountRate
		discountRate = &v
	}
	if startsAt != nil {
		t := startsAt.UTC()
		startsAt = &t
	}
	if expiresAt != nil {
		t := expiresAt.UTC()
		expiresAt = &t
	}
	if enabled && !discountTouched && expiresAt != nil && !expiresAt.After(now) {
		enabled = false
	}
	return enabled, discountRate, startsAt, expiresAt
}

// ValidateGroupDiscountConfig 校验分组限时打折配置：
//   - enabled=true 时：discount_rate_multiplier 必填且满足 0 <= discount_rate_multiplier < baseRate；
//     discount_expires_at 必填（requireFutureExpiry=true 时须严格在 now 之后）；
//     若配置了 discount_starts_at，须满足 discount_starts_at < discount_expires_at。
func ValidateGroupDiscountConfig(
	baseRate float64,
	enabled bool,
	discountRate *float64,
	startsAt, expiresAt *time.Time,
	now time.Time,
	requireFutureExpiry bool,
) error {
	if discountRate != nil {
		v := *discountRate
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return errors.New("discount_rate_multiplier must be >= 0")
		}
	}
	if !enabled {
		return nil
	}
	if math.IsNaN(baseRate) || math.IsInf(baseRate, 0) || baseRate <= 0 {
		return errors.New("rate_multiplier must be > 0")
	}
	if startsAt != nil && expiresAt != nil && !startsAt.Before(*expiresAt) {
		return errors.New("discount_expires_at must be after discount_starts_at")
	}
	if discountRate == nil {
		return errors.New("discount_rate_multiplier is required when discount_enabled is true")
	}
	if *discountRate >= baseRate {
		return errors.New("discount_rate_multiplier must be less than rate_multiplier")
	}
	if expiresAt == nil {
		return errors.New("discount_expires_at is required when discount_enabled is true")
	}
	if requireFutureExpiry && !expiresAt.After(now) {
		return errors.New("discount_expires_at must be in the future")
	}
	return nil
}
