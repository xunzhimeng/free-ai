package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/coupon"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	SettingFirstRechargeEnabled           = "FIRST_RECHARGE_ENABLED"
	SettingFirstRechargeWindowHours       = "FIRST_RECHARGE_WINDOW_HOURS"
	SettingFirstRechargeBonusValidityDays = "FIRST_RECHARGE_BONUS_VALIDITY_DAYS"
	SettingFirstRechargeBonusTiers        = "FIRST_RECHARGE_BONUS_TIERS"
	SettingFirstRechargeStackMode         = "FIRST_RECHARGE_STACK_MODE"
	SettingFirstRechargeNotice            = "FIRST_RECHARGE_NOTICE"
)

const (
	FirstRechargeWindowHoursDefault       = 72
	FirstRechargeWindowHoursMin           = 0
	FirstRechargeWindowHoursMax           = 8760
	FirstRechargeBonusValidityDaysDefault = 30
	FirstRechargeBonusValidityDaysMin     = 1
	FirstRechargeBonusValidityDaysMax     = 3650

	FirstRechargeStackModeBestOf    = "best_of"
	FirstRechargeStackModeExclusive = "exclusive"

	PromoSourceFirstRecharge = "first_recharge"
	PromoSourceRegularBonus  = "regular_bonus"
	PromoSourceCoupon        = "coupon"
	PromoSourceNone          = "none"

	RebateGrantSourceFirstRechargeBonus = "first_recharge_bonus"

	minFirstRechargeBonusPercent = 0.01
	maxFirstRechargeBonusPercent = 100.0
)

var firstRechargeNowFunc = time.Now

// SetFirstRechargeNowFuncForTest overrides the clock used by first-recharge eligibility and countdowns in tests.
func SetFirstRechargeNowFuncForTest(fn func() time.Time) func() {
	prev := firstRechargeNowFunc
	if fn == nil {
		firstRechargeNowFunc = time.Now
	} else {
		firstRechargeNowFunc = fn
	}
	return func() {
		firstRechargeNowFunc = prev
	}
}

// FirstRechargeBonusTier 新人限时首充阶梯档位：支付金额 >= MinAmount 时额外赠送 BonusPercent% 独立有效期额度。
type FirstRechargeBonusTier struct {
	MinAmount      float64  `json:"min_amount"`
	BonusPercent   float64  `json:"bonus_percent"`
	MaxBonusAmount *float64 `json:"max_bonus_amount,omitempty"`
}

// FirstRechargeCheckoutInfo 充值收银台下发的新人限时首充活动状态与阶梯。
type FirstRechargeCheckoutInfo struct {
	Enabled      bool                     `json:"enabled"`
	Eligible     bool                     `json:"eligible"`
	ExpiresAt    *string                  `json:"expires_at"`
	ServerTime   string                   `json:"server_time"`
	WindowHours  int                      `json:"window_hours"`
	ValidityDays int                      `json:"validity_days"`
	StackMode    string                   `json:"stack_mode"`
	Notice       string                   `json:"notice,omitempty"`
	Tiers        []FirstRechargeBonusTier `json:"tiers"`
}

// FirstRechargePromoSummary /auth/me 与 /user/profile 下发的轻量新人首充摘要（仅启用且用户具备未过期资格时返回）。
type FirstRechargePromoSummary struct {
	Eligible     bool    `json:"eligible"`
	ExpiresAt    *string `json:"expires_at"`
	MaxPercent   float64 `json:"max_percent"`
	ValidityDays int     `json:"validity_days"`
	ServerTime   string  `json:"server_time"`
}

// RebateBalanceBreakdown 独立有效期钱包余额分项（邀请返现 vs 新人首充赠金）。
type RebateBalanceBreakdown struct {
	Affiliate     float64 `json:"affiliate"`
	FirstRecharge float64 `json:"first_recharge"`
}

// DefaultFirstRechargeBonusTiers 返回产品拍板的默认三档阶梯（满 $10→5%、满 $50→8%、满 $100→10%）。
func DefaultFirstRechargeBonusTiers() []FirstRechargeBonusTier {
	return []FirstRechargeBonusTier{
		{MinAmount: 10, BonusPercent: 5},
		{MinAmount: 50, BonusPercent: 8},
		{MinAmount: 100, BonusPercent: 10},
	}
}

// DefaultPaymentConfigFallback 返回未注入 PaymentConfigService 时的安全默认配置（保留首充默认窗口/有效期/三档阶梯）。
func DefaultPaymentConfigFallback() *PaymentConfig {
	return &PaymentConfig{
		RechargeBonusTiers:             []RechargeBonusTier{},
		RechargeBonusMode:              RechargeBonusModeBonus,
		FirstRechargeEnabled:           false,
		FirstRechargeWindowHours:       FirstRechargeWindowHoursDefault,
		FirstRechargeBonusValidityDays: FirstRechargeBonusValidityDaysDefault,
		FirstRechargeBonusTiers:        DefaultFirstRechargeBonusTiers(),
		FirstRechargeStackMode:         FirstRechargeStackModeBestOf,
	}
}

// NormalizeFirstRechargeStackMode 归一化新人首充叠加/取优策略；空值按 best_of。
func NormalizeFirstRechargeStackMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", FirstRechargeStackModeBestOf:
		return FirstRechargeStackModeBestOf, true
	case FirstRechargeStackModeExclusive:
		return FirstRechargeStackModeExclusive, true
	default:
		return FirstRechargeStackModeBestOf, false
	}
}

// NormalizeFirstRechargeBonusTiers 严格校验并按 MinAmount 升序归一化新人首充阶梯。
func NormalizeFirstRechargeBonusTiers(raw []FirstRechargeBonusTier) ([]FirstRechargeBonusTier, error) {
	if len(raw) == 0 {
		return []FirstRechargeBonusTier{}, nil
	}
	if len(raw) > maxRechargeBonusTiers {
		return nil, fmt.Errorf("first recharge bonus tiers exceed limit of %d", maxRechargeBonusTiers)
	}
	out := make([]FirstRechargeBonusTier, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, tier := range raw {
		if !rechargeBonusValueValid(tier.MinAmount, math.MaxFloat64) || tier.MinAmount <= 0 {
			return nil, fmt.Errorf("first recharge bonus tier min amount must be a positive number with at most 2 decimals")
		}
		if !rechargeBonusValueValid(tier.BonusPercent, maxFirstRechargeBonusPercent) || tier.BonusPercent < minFirstRechargeBonusPercent {
			return nil, fmt.Errorf("first recharge bonus tier percent must be between 0.01 and 100 with at most 2 decimals")
		}
		var maxCap *float64
		if tier.MaxBonusAmount != nil {
			v := *tier.MaxBonusAmount
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return nil, fmt.Errorf("first recharge bonus tier max bonus amount must be positive with at most 2 decimals")
			}
			if v > 0 {
				if !rechargeBonusValueValid(v, math.MaxFloat64) || v < 0.01 {
					return nil, fmt.Errorf("first recharge bonus tier max bonus amount must be at least 0.01 with at most 2 decimals")
				}
				copied := v
				maxCap = &copied
			}
		}
		key := decimal.NewFromFloat(tier.MinAmount).Round(2).String()
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("duplicate first recharge bonus tier min amount: %s", key)
		}
		seen[key] = struct{}{}
		out = append(out, FirstRechargeBonusTier{
			MinAmount:      tier.MinAmount,
			BonusPercent:   tier.BonusPercent,
			MaxBonusAmount: maxCap,
		})
	}
	sortFirstRechargeBonusTiers(out)
	return out, nil
}

func sortFirstRechargeBonusTiers(tiers []FirstRechargeBonusTier) {
	sort.SliceStable(tiers, func(i, j int) bool {
		return tiers[i].MinAmount < tiers[j].MinAmount
	})
}

func encodeFirstRechargeBonusTiers(tiers []FirstRechargeBonusTier) (string, error) {
	if tiers == nil {
		tiers = []FirstRechargeBonusTier{}
	}
	raw, err := json.Marshal(tiers)
	if err != nil {
		return "", fmt.Errorf("marshal first recharge bonus tiers: %w", err)
	}
	return string(raw), nil
}

func parseFirstRechargeBonusTiers(raw string, hasKey bool) []FirstRechargeBonusTier {
	trimmed := strings.TrimSpace(raw)
	if !hasKey || trimmed == "" {
		return DefaultFirstRechargeBonusTiers()
	}
	var items []FirstRechargeBonusTier
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		slog.Warn("[Payment] parseFirstRechargeBonusTiers: unmarshal failed", "error", err)
		return DefaultFirstRechargeBonusTiers()
	}
	out := make([]FirstRechargeBonusTier, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, tier := range items {
		if !rechargeBonusValueValid(tier.MinAmount, math.MaxFloat64) || tier.MinAmount <= 0 {
			continue
		}
		if !rechargeBonusValueValid(tier.BonusPercent, maxFirstRechargeBonusPercent) || tier.BonusPercent < minFirstRechargeBonusPercent {
			continue
		}
		var maxCap *float64
		if tier.MaxBonusAmount != nil && *tier.MaxBonusAmount >= 0.01 && rechargeBonusValueValid(*tier.MaxBonusAmount, math.MaxFloat64) {
			v := *tier.MaxBonusAmount
			maxCap = &v
		}
		key := decimal.NewFromFloat(tier.MinAmount).Round(2).String()
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, FirstRechargeBonusTier{
			MinAmount:      tier.MinAmount,
			BonusPercent:   tier.BonusPercent,
			MaxBonusAmount: maxCap,
		})
	}
	sortFirstRechargeBonusTiers(out)
	return out
}

func parseFirstRechargeWindowHours(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return FirstRechargeWindowHoursDefault
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil || v < FirstRechargeWindowHoursMin || v > FirstRechargeWindowHoursMax {
		return FirstRechargeWindowHoursDefault
	}
	return v
}

func parseFirstRechargeBonusValidityDays(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return FirstRechargeBonusValidityDaysDefault
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil || v < FirstRechargeBonusValidityDaysMin || v > FirstRechargeBonusValidityDaysMax {
		return FirstRechargeBonusValidityDaysDefault
	}
	return v
}

func matchFirstRechargeBonusTier(tiers []FirstRechargeBonusTier, paymentAmount float64) (FirstRechargeBonusTier, bool) {
	if math.IsNaN(paymentAmount) || math.IsInf(paymentAmount, 0) || paymentAmount <= 0 {
		return FirstRechargeBonusTier{}, false
	}
	var matched FirstRechargeBonusTier
	found := false
	for _, tier := range tiers {
		if paymentAmount+rechargeBonusAmountEpsilon < tier.MinAmount {
			break
		}
		matched = tier
		found = true
	}
	return matched, found
}

func maxFirstRechargeBonusPercentFromTiers(tiers []FirstRechargeBonusTier) float64 {
	maxPct := 0.0
	for _, t := range tiers {
		if t.BonusPercent > maxPct {
			maxPct = t.BonusPercent
		}
	}
	return maxPct
}

// quoteFirstRechargeBonus 计算新人首充在指定支付金额下可获得的独立有效期赠金（USD）。
func quoteFirstRechargeBonus(cfg *PaymentConfig, paymentAmount float64) (bonusUSD float64, percent float64) {
	if cfg == nil || !cfg.FirstRechargeEnabled || len(cfg.FirstRechargeBonusTiers) == 0 {
		return 0, 0
	}
	tier, ok := matchFirstRechargeBonusTier(cfg.FirstRechargeBonusTiers, paymentAmount)
	if !ok || tier.BonusPercent <= 0 {
		return 0, 0
	}
	base := calculateCreditedBalance(paymentAmount, cfg.BalanceRechargeMultiplier)
	bonus := calculateRechargeBonus(base, tier.BonusPercent)
	if bonus <= 0 {
		return 0, 0
	}
	if tier.MaxBonusAmount != nil && *tier.MaxBonusAmount > 0 && bonus > *tier.MaxBonusAmount {
		bonus = decimal.NewFromFloat(*tier.MaxBonusAmount).Round(2).InexactFloat64()
	}
	if bonus <= 0 {
		return 0, 0
	}
	return bonus, tier.BonusPercent
}

type balancePromoQuote struct {
	PayBase                   float64
	CreditedCash              float64
	CashBonus                 float64
	FirstRechargeBonus        float64
	FirstRechargeValidityDays int
	AppliedPromoSource        string
}

// resolveBalancePromoWithoutCoupon 在无优惠券时按 stack_mode（默认 best_of 自动取优，相等时优先常规永久现金）决策生效优惠。
func resolveBalancePromoWithoutCoupon(cfg *PaymentConfig, paymentAmount float64, currency string, firstRechargeEligible bool) balancePromoQuote {
	multiplier := defaultBalanceRechargeMultiplier
	stackMode := FirstRechargeStackModeBestOf
	validityDays := FirstRechargeBonusValidityDaysDefault
	firstEnabled := false
	if cfg != nil {
		multiplier = cfg.BalanceRechargeMultiplier
		stackMode, _ = NormalizeFirstRechargeStackMode(cfg.FirstRechargeStackMode)
		if cfg.FirstRechargeBonusValidityDays > 0 {
			validityDays = cfg.FirstRechargeBonusValidityDays
		}
		firstEnabled = cfg.FirstRechargeEnabled
	}
	baseCredited := calculateCreditedBalance(paymentAmount, multiplier)
	regQuote := quoteRechargeBonus(cfg, paymentAmount, currency)

	if !firstRechargeEligible || !firstEnabled {
		src := PromoSourceNone
		if regQuote.Bonus > 0 {
			src = PromoSourceRegularBonus
		}
		return balancePromoQuote{
			PayBase:            regQuote.PayBase,
			CreditedCash:       regQuote.Credited,
			CashBonus:          regQuote.Bonus,
			AppliedPromoSource: src,
		}
	}

	firstBonus, _ := quoteFirstRechargeBonus(cfg, paymentAmount)
	if stackMode == FirstRechargeStackModeExclusive {
		if firstBonus > 0 {
			return balancePromoQuote{
				PayBase:                   paymentAmount,
				CreditedCash:              baseCredited,
				CashBonus:                 0,
				FirstRechargeBonus:        firstBonus,
				FirstRechargeValidityDays: validityDays,
				AppliedPromoSource:        PromoSourceFirstRecharge,
			}
		}
		return balancePromoQuote{
			PayBase:            paymentAmount,
			CreditedCash:       baseCredited,
			CashBonus:          0,
			AppliedPromoSource: PromoSourceNone,
		}
	}

	// best_of：同金额对比新人首充赠金额与常规满赠/折扣优惠额，严格更高时选新人首充，相等或更低时选常规（永久现金更优）。
	if firstBonus > regQuote.Bonus+rechargeBonusAmountEpsilon {
		return balancePromoQuote{
			PayBase:                   paymentAmount,
			CreditedCash:              baseCredited,
			CashBonus:                 0,
			FirstRechargeBonus:        firstBonus,
			FirstRechargeValidityDays: validityDays,
			AppliedPromoSource:        PromoSourceFirstRecharge,
		}
	}
	if regQuote.Bonus > 0 {
		return balancePromoQuote{
			PayBase:            regQuote.PayBase,
			CreditedCash:       regQuote.Credited,
			CashBonus:          regQuote.Bonus,
			AppliedPromoSource: PromoSourceRegularBonus,
		}
	}
	return balancePromoQuote{
		PayBase:            paymentAmount,
		CreditedCash:       baseCredited,
		CashBonus:          0,
		AppliedPromoSource: PromoSourceNone,
	}
}

func couponRechargeQuoteWithFirstRecharge(c coupon.Item, cfg *PaymentConfig, amount float64, currency string, firstRechargeEligible bool) (*CouponQuote, error) {
	if c.Status != "available" || !c.ExpiresAt.After(firstRechargeNowFunc()) {
		return nil, coupon.ErrUnavailable
	}
	configCopy := *cfg
	firstBonus := 0.0
	firstValidityDays := 0
	appliedSource := PromoSourceCoupon
	digits := int32(payment.CurrencyMaxFractionDigits(currency))

	if !c.Snapshot.Stackable {
		// 不可叠加券替代阶梯优惠（常规阶梯与新人首充阶梯均不叠加）
		configCopy.RechargeBonusTiers = nil
	} else {
		stackMode := FirstRechargeStackModeBestOf
		validityDays := FirstRechargeBonusValidityDaysDefault
		if cfg != nil {
			stackMode, _ = NormalizeFirstRechargeStackMode(cfg.FirstRechargeStackMode)
			if cfg.FirstRechargeBonusValidityDays > 0 {
				validityDays = cfg.FirstRechargeBonusValidityDays
			}
		}
		if firstRechargeEligible && cfg != nil && cfg.FirstRechargeEnabled {
			// 可叠加折扣券（fixed/percent）降低了用户实付基数 payBase，新人首充赠金须基于折后实付 payBase 计算，而非折前原额。
			noTierCfg := *cfg
			noTierCfg.RechargeBonusTiers = nil
			noTierBase := quoteRechargeBonus(&noTierCfg, amount, currency)
			noTierDiscount, _, calcErr := coupon.Calculate(c.Snapshot, amount, noTierBase.PayBase, noTierBase.Credited, currency, digits)
			if calcErr != nil {
				return nil, calcErr
			}
			firstRechargePayBase := decimal.NewFromFloat(noTierBase.PayBase).Sub(decimal.NewFromFloat(noTierDiscount)).InexactFloat64()
			firstCandidate, _ := quoteFirstRechargeBonus(cfg, firstRechargePayBase)

			if stackMode == FirstRechargeStackModeExclusive {
				// exclusive 模式下具备首充资格时绝不叠加常规满赠阶梯（即使本次金额未达到首充最低档）
				configCopy.RechargeBonusTiers = nil
				if firstCandidate > 0 {
					firstBonus = firstCandidate
					firstValidityDays = validityDays
					appliedSource = PromoSourceFirstRecharge
				}
			} else {
				regQuote := quoteRechargeBonus(cfg, amount, currency)
				if firstCandidate > regQuote.Bonus+rechargeBonusAmountEpsilon {
					// 新人首充阶梯胜出并与可叠加券共存：现金侧不叠加常规阶梯，独立赠金侧保留新人首充赠金
					configCopy.RechargeBonusTiers = nil
					firstBonus = firstCandidate
					firstValidityDays = validityDays
					appliedSource = PromoSourceFirstRecharge
				}
			}
		}
	}

	base := quoteRechargeBonus(&configCopy, amount, currency)
	discount, bonus, err := coupon.Calculate(c.Snapshot, amount, base.PayBase, base.Credited, currency, digits)
	if err != nil {
		return nil, err
	}
	payBase := decimal.NewFromFloat(base.PayBase).Sub(decimal.NewFromFloat(discount)).InexactFloat64()
	credited := decimal.NewFromFloat(base.Credited).Add(decimal.NewFromFloat(bonus)).Round(2).InexactFloat64()
	// All free cash credit is excluded from affiliate and recharge reward principal.
	free := decimal.NewFromFloat(credited).Sub(decimal.NewFromFloat(calculateCreditedBalance(payBase, cfg.BalanceRechargeMultiplier))).Round(2).InexactFloat64()
	_, pay, err := calculateCreateOrderPayAmountForOrderType(payBase, cfg.RechargeFeeRate, currency, payment.OrderTypeBalance, cfg.SubscriptionUSDToCNYRate)
	if err != nil {
		return nil, err
	}
	return &CouponQuote{
		CouponID:                       c.ID,
		Name:                           c.Snapshot.Name,
		Currency:                       currency,
		OriginalAmount:                 amount,
		PayBase:                        payBase,
		PayAmount:                      pay,
		Credited:                       credited,
		BonusAmount:                    free,
		DiscountAmount:                 discount,
		CouponBonus:                    bonus,
		FeeRate:                        cfg.RechargeFeeRate,
		FirstRechargeBonusAmount:       firstBonus,
		FirstRechargeBonusValidityDays: firstValidityDays,
		AppliedPromoSource:             appliedSource,
	}, nil
}

func computeFirstRechargeWindowExpiry(cfg *PaymentConfig, user *User) *time.Time {
	if cfg == nil || user == nil || cfg.FirstRechargeWindowHours <= 0 || user.CreatedAt.IsZero() {
		return nil
	}
	exp := user.CreatedAt.UTC().Add(time.Duration(cfg.FirstRechargeWindowHours) * time.Hour)
	return &exp
}

func hasUserPriorBalanceRecharge(ctx context.Context, client *dbent.Client, userID int64) (bool, error) {
	if client == nil || userID <= 0 {
		return false, nil
	}
	rows, err := client.QueryContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_first_recharge_claims WHERE user_id = $1
		) OR EXISTS (
			SELECT 1
			FROM payment_orders
			WHERE user_id = $1
			  AND order_type = 'balance'
			  AND status IN (
			      'PAID',
			      'RECHARGING',
			      'COMPLETED',
			      'REFUND_REQUESTED',
			      'REFUNDING',
			      'REFUND_PENDING',
			      'PARTIALLY_REFUNDED',
			      'REFUNDED',
			      'REFUND_FAILED'
			  )
		)
	`, userID)
	if err != nil {
		return false, fmt.Errorf("query first recharge history: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return false, rows.Err()
	}
	var hasPrior bool
	if err := rows.Scan(&hasPrior); err != nil {
		return false, err
	}
	return hasPrior, rows.Err()
}

// EvaluateFirstRechargeEligibility 判断用户在 now 时刻是否具备新人限时首充资格。
func EvaluateFirstRechargeEligibility(ctx context.Context, client *dbent.Client, cfg *PaymentConfig, user *User, now time.Time) (bool, *time.Time, error) {
	expiresAt := computeFirstRechargeWindowExpiry(cfg, user)
	if cfg == nil || !cfg.Enabled || cfg.BalanceDisabled || !cfg.FirstRechargeEnabled || len(cfg.FirstRechargeBonusTiers) == 0 || user == nil || user.ID <= 0 {
		return false, expiresAt, nil
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return false, expiresAt, nil
	}
	if client == nil {
		return false, expiresAt, nil
	}
	hasPrior, err := hasUserPriorBalanceRecharge(ctx, client, user.ID)
	if err != nil {
		return false, expiresAt, err
	}
	return !hasPrior, expiresAt, nil
}

// GetUserFirstRechargePromoSummary 实现 UserFirstRechargePromoHydrator，仅当在线余额充值与活动均开启且用户具备未过期资格时返回对象（子站继承主站在线充值开关）。
func (s *PaymentConfigService) GetUserFirstRechargePromoSummary(ctx context.Context, user *User) (*FirstRechargePromoSummary, error) {
	if s == nil || user == nil || user.ID <= 0 {
		return nil, nil
	}
	cfg, err := s.GetPaymentConfig(ctx)
	if err != nil || cfg == nil || !cfg.Enabled || cfg.BalanceDisabled || !cfg.FirstRechargeEnabled || len(cfg.FirstRechargeBonusTiers) == 0 {
		return nil, err
	}
	now := firstRechargeNowFunc().UTC()
	eligible, expiresAt, err := EvaluateFirstRechargeEligibility(ctx, s.entClient, cfg, user, now)
	if err != nil || !eligible {
		return nil, err
	}
	var expStr *string
	if expiresAt != nil {
		formatted := expiresAt.UTC().Format(time.RFC3339)
		expStr = &formatted
	}
	maxPct := maxFirstRechargeBonusPercentFromTiers(cfg.FirstRechargeBonusTiers)
	if maxPct <= 0 {
		return nil, nil
	}
	validityDays := cfg.FirstRechargeBonusValidityDays
	if validityDays <= 0 {
		validityDays = FirstRechargeBonusValidityDaysDefault
	}
	return &FirstRechargePromoSummary{
		Eligible:     true,
		ExpiresAt:    expStr,
		MaxPercent:   maxPct,
		ValidityDays: validityDays,
		ServerTime:   now.Format(time.RFC3339),
	}, nil
}

// BuildFirstRechargeCheckoutInfo 构建 GET /api/v1/payment/checkout-info 中的新人限时首充块。
func (s *PaymentService) BuildFirstRechargeCheckoutInfo(ctx context.Context, userID int64, cfg *PaymentConfig) *FirstRechargeCheckoutInfo {
	now := firstRechargeNowFunc().UTC()
	if cfg == nil {
		return &FirstRechargeCheckoutInfo{
			Enabled:      false,
			Eligible:     false,
			ServerTime:   now.Format(time.RFC3339),
			WindowHours:  FirstRechargeWindowHoursDefault,
			ValidityDays: FirstRechargeBonusValidityDaysDefault,
			StackMode:    FirstRechargeStackModeBestOf,
			Tiers:        DefaultFirstRechargeBonusTiers(),
		}
	}
	tiers := cfg.FirstRechargeBonusTiers
	if tiers == nil {
		tiers = []FirstRechargeBonusTier{}
	}
	stackMode, _ := NormalizeFirstRechargeStackMode(cfg.FirstRechargeStackMode)
	validityDays := cfg.FirstRechargeBonusValidityDays
	if validityDays <= 0 {
		validityDays = FirstRechargeBonusValidityDaysDefault
	}
	out := &FirstRechargeCheckoutInfo{
		Enabled:      cfg.FirstRechargeEnabled,
		Eligible:     false,
		ServerTime:   now.Format(time.RFC3339),
		WindowHours:  cfg.FirstRechargeWindowHours,
		ValidityDays: validityDays,
		StackMode:    stackMode,
		Notice:       cfg.FirstRechargeNotice,
		Tiers:        tiers,
	}
	if s == nil || s.userRepo == nil || userID <= 0 {
		return out
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil || user == nil {
		return out
	}
	eligible, expiresAt, evalErr := EvaluateFirstRechargeEligibility(ctx, s.entClient, cfg, user, now)
	if expiresAt != nil {
		formatted := expiresAt.UTC().Format(time.RFC3339)
		out.ExpiresAt = &formatted
	}
	if evalErr == nil {
		out.Eligible = eligible
	}
	return out
}

func (s *PaymentService) isUserEligibleForFirstRecharge(ctx context.Context, user *User, cfg *PaymentConfig) bool {
	if s == nil || user == nil || cfg == nil {
		return false
	}
	eligible, _, err := EvaluateFirstRechargeEligibility(ctx, s.entClient, cfg, user, firstRechargeNowFunc().UTC())
	if err != nil {
		slog.Warn("[Payment] EvaluateFirstRechargeEligibility failed, falling back to non-eligible", "user_id", user.ID, "error", err)
		return false
	}
	return eligible
}

func (s *PaymentService) invalidateUserFirstRechargeGrantCache(ctx context.Context, userID int64) {
	if s == nil || userID <= 0 {
		return
	}
	if s.affiliateService != nil {
		s.affiliateService.invalidateAffiliateCaches(ctx, userID)
	}
	s.invalidateRefundBalanceCache(ctx, userID)
}

func deriveFirstRechargeGrantRatePercent(bonusAmount, baseAmount float64) decimal.Decimal {
	if bonusAmount <= 0 || baseAmount <= 0 {
		return decimal.Zero
	}
	r := decimal.NewFromFloat(bonusAmount).Div(decimal.NewFromFloat(baseAmount)).Mul(decimal.NewFromInt(100)).Round(2)
	if r.IsNegative() {
		return decimal.Zero
	}
	if r.GreaterThan(decimal.NewFromInt(100)) {
		return decimal.NewFromInt(100)
	}
	return r
}

// applyFirstRechargeBonusForOrder 在余额充值订单履约时通过 user_first_recharge_claims 唯一主键原子抢占首充资格，
// 并将首充赠金写入 user_affiliate_rebate_grants 独立有效期钱包（绝不混入现金余额）。
// 同单重试幂等恢复；并发双付的第二单因主键冲突自动跳过首充赠金并记录审计日志。
func (s *PaymentService) applyFirstRechargeBonusForOrder(ctx context.Context, o *dbent.PaymentOrder) error {
	if s == nil || s.entClient == nil || o == nil || o.OrderType != payment.OrderTypeBalance {
		return nil
	}
	bonusDec := decimal.NewFromFloat(o.FirstRechargeBonusAmount).Round(UsageBillingMonetaryScale)
	if !bonusDec.IsPositive() {
		return nil
	}
	validityDays := o.FirstRechargeBonusValidityDays
	if validityDays < FirstRechargeBonusValidityDaysMin || validityDays > FirstRechargeBonusValidityDaysMax {
		validityDays = FirstRechargeBonusValidityDaysDefault
	}
	baseAmount := paymentOrderAmountWithoutBonus(o)
	baseDec := decimal.Zero
	if baseAmount > 0 {
		baseDec = decimal.NewFromFloat(baseAmount).Round(UsageBillingMonetaryScale)
	}
	rateDec := deriveFirstRechargeGrantRatePercent(o.FirstRechargeBonusAmount, baseAmount)

	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return fmt.Errorf("begin first recharge fulfillment tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	txCtx := dbent.NewTxContext(ctx, tx)
	txClient := tx.Client()

	claimRows, err := txClient.QueryContext(txCtx, `
		INSERT INTO user_first_recharge_claims (
			user_id, order_id, bonus_amount, validity_days, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, NOW(), NOW()
		)
		ON CONFLICT (user_id) DO NOTHING
		RETURNING order_id
	`, o.UserID, o.ID, bonusDec, validityDays)
	if err != nil {
		return fmt.Errorf("insert first recharge claim: %w", err)
	}
	wonInsert := claimRows.Next()
	if rErr := claimRows.Err(); rErr != nil {
		_ = claimRows.Close()
		return fmt.Errorf("scan first recharge claim insert: %w", rErr)
	}
	_ = claimRows.Close()

	if !wonInsert {
		// 已被占用：锁行确认是同单重试还是另一笔并发已付订单抢先认领
		existingRows, qErr := txClient.QueryContext(txCtx, `
			SELECT order_id, grant_id
			FROM user_first_recharge_claims
			WHERE user_id = $1
			FOR UPDATE
		`, o.UserID)
		if qErr != nil {
			return fmt.Errorf("query existing first recharge claim: %w", qErr)
		}
		if !existingRows.Next() {
			rErr := existingRows.Err()
			_ = existingRows.Close()
			if rErr != nil {
				return rErr
			}
			return fmt.Errorf("first recharge claim disappeared for user %d", o.UserID)
		}
		var claimedOrderID int64
		var existingGrantID sql.NullInt64
		if scanErr := existingRows.Scan(&claimedOrderID, &existingGrantID); scanErr != nil {
			_ = existingRows.Close()
			return scanErr
		}
		_ = existingRows.Close()

		if claimedOrderID != o.ID {
			// 极端并发下用户另一笔订单已先行完成首充认领：先提交只读校验事务释放行锁，
			// 再在事务外幂等记录审计日志（避免重试时 payment_audit_logs 唯一冲突导致 PG 事务进入 aborted 状态），
			// 并兜底评估补发常规满赠（若满足门槛），避免用户因并发双单同时命中首充而既拿不到首充赠金又损失常规满赠。
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("commit skipped first recharge claim: %w", err)
			}
			committed = true
			if !s.hasAuditLog(ctx, o.ID, "FIRST_RECHARGE_BONUS_SKIPPED_CONCURRENT") {
				s.writeAuditLog(ctx, o.ID, "FIRST_RECHARGE_BONUS_SKIPPED_CONCURRENT", "system", map[string]any{
					"claimedByOrderID":   claimedOrderID,
					"skippedBonusAmount": o.FirstRechargeBonusAmount,
				})
			}
			return s.applyConcurrentFirstRechargeRegularBonusFallback(ctx, o, claimedOrderID)
		}
		if existingGrantID.Valid && existingGrantID.Int64 > 0 {
			// 同单已成功发放过独立赠金批次，幂等返回
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("commit idempotent first recharge claim: %w", err)
			}
			committed = true
			return nil
		}
	}

	grantRows, err := txClient.QueryContext(txCtx, `
		INSERT INTO user_affiliate_rebate_grants (
			user_id,
			ledger_id,
			source_user_id,
			source_order_id,
			source_type,
			rate_percent,
			base_amount,
			initial_amount,
			remaining_amount,
			expires_at,
			status,
			created_at,
			updated_at
		) VALUES (
			$1, NULL, NULL, $2, $3,
			$4, $5, $6, $6,
			NOW() + make_interval(days => $7),
			'active',
			NOW(),
			NOW()
		)
		ON CONFLICT (source_order_id, source_type)
		WHERE source_order_id IS NOT NULL AND source_type = 'first_recharge_bonus'
		DO UPDATE SET updated_at = user_affiliate_rebate_grants.updated_at
		RETURNING id
	`, o.UserID, o.ID, RebateGrantSourceFirstRechargeBonus, rateDec, baseDec, bonusDec, validityDays)
	if err != nil {
		return fmt.Errorf("insert first recharge bonus grant: %w", err)
	}
	if !grantRows.Next() {
		rErr := grantRows.Err()
		_ = grantRows.Close()
		if rErr != nil {
			return rErr
		}
		return fmt.Errorf("insert first recharge bonus grant returned no id")
	}
	var grantID int64
	if err := grantRows.Scan(&grantID); err != nil {
		_ = grantRows.Close()
		return err
	}
	_ = grantRows.Close()

	if _, err := txClient.ExecContext(txCtx, `
		UPDATE user_first_recharge_claims
		SET grant_id = $1,
		    updated_at = NOW()
		WHERE user_id = $2 AND order_id = $3
	`, grantID, o.UserID, o.ID); err != nil {
		return fmt.Errorf("link first recharge grant id: %w", err)
	}

	if err := createPaymentAuditLogTx(txCtx, txClient, o.ID, "FIRST_RECHARGE_BONUS_GRANTED", map[string]any{
		"grantID":      grantID,
		"bonusAmount":  o.FirstRechargeBonusAmount,
		"validityDays": validityDays,
	}); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit first recharge bonus grant: %w", err)
	}
	committed = true

	s.invalidateUserFirstRechargeGrantCache(ctx, o.UserID)
	return nil
}

func firstRechargeFallbackCode(orderID int64) string {
	return fmt.Sprintf("FRFB_%d", orderID)
}

func extractOrderRechargeAmountAndCurrency(o *dbent.PaymentOrder, cfg *PaymentConfig) (float64, string) {
	currency := PaymentOrderCurrency(o)
	if o != nil && o.ProviderSnapshot != nil {
		if rawCur, ok := o.ProviderSnapshot["recharge_currency"].(string); ok && strings.TrimSpace(rawCur) != "" {
			currency = strings.TrimSpace(rawCur)
		}
		if rawAmt, ok := o.ProviderSnapshot["recharge_original_amount"]; ok {
			switch v := rawAmt.(type) {
			case float64:
				if v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
					return v, currency
				}
			case string:
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && parsed > 0 && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
					return parsed, currency
				}
			}
		}
	}
	baseUSD := paymentOrderAmountWithoutBonus(o)
	if baseUSD <= 0 {
		return 0, currency
	}
	mult := defaultBalanceRechargeMultiplier
	if cfg != nil && cfg.BalanceRechargeMultiplier > 0 {
		mult = cfg.BalanceRechargeMultiplier
	}
	return decimal.NewFromFloat(baseUSD).Div(decimal.NewFromFloat(mult)).Round(2).InexactFloat64(), currency
}

// applyConcurrentFirstRechargeRegularBonusFallback 在并发第二单因主键冲突跳过首充赠金时，
// 按常规充值阶梯补发应得现金赠金（使用确定性兑换码 FRFB_<orderID> 保证重试幂等，且跳过返利/抽奖重复记账）。
func (s *PaymentService) applyConcurrentFirstRechargeRegularBonusFallback(ctx context.Context, o *dbent.PaymentOrder, claimedOrderID int64) error {
	if s == nil || o == nil || s.configService == nil || s.redeemService == nil {
		return nil
	}
	cfg, err := s.configService.GetPaymentConfig(ctx)
	if err != nil {
		return fmt.Errorf("load payment config for first-recharge fallback: %w", err)
	}
	if cfg == nil || len(cfg.RechargeBonusTiers) == 0 {
		return nil
	}
	paymentAmount, currency := extractOrderRechargeAmountAndCurrency(o, cfg)
	if paymentAmount <= 0 {
		return nil
	}
	regQuote := quoteRechargeBonus(cfg, paymentAmount, currency)
	if regQuote.Bonus <= 0 {
		return nil
	}

	fallbackCode := firstRechargeFallbackCode(o.ID)
	existing, lookupErr := s.redeemService.GetByCode(ctx, fallbackCode)
	action, err := resolveRedeemAction(existing, lookupErr)
	if err != nil {
		return fmt.Errorf("resolve first-recharge fallback redeem action: %w", err)
	}
	fallbackBonus := regQuote.Bonus
	if existing != nil && existing.Value > 0 {
		fallbackBonus = existing.Value
	}
	switch action {
	case redeemActionSkipCompleted:
		// 即使兑换码已在前一次中断尝试中核销，仍须幂等对齐 payment_orders.amount/bonus_amount，
		// 防止在“核销成功 -> 更新订单金额”之间崩溃导致退款漏扣补发的现金赠金。
	case redeemActionCreate:
		rc := &RedeemCode{
			Code:   fallbackCode,
			Type:   RedeemTypeBalance,
			Value:  fallbackBonus,
			Status: StatusUnused,
			Notes:  fmt.Sprintf("Regular recharge bonus fallback for concurrent first-recharge order #%d", o.ID),
		}
		if err := s.redeemService.CreateCode(ctx, rc); err != nil {
			return fmt.Errorf("create first-recharge fallback redeem code: %w", err)
		}
	case redeemActionRedeem:
		// Code exists unused from a previous interrupted attempt; proceed to redeem.
	}

	if action != redeemActionSkipCompleted {
		if _, err := s.redeemService.redeemForPaymentFulfillment(contextSkipLotteryRecharge(ctx), o.UserID, fallbackCode); err != nil {
			return fmt.Errorf("redeem first-recharge fallback bonus: %w", err)
		}
	}

	skippedBonusAmount := o.FirstRechargeBonusAmount
	if err := s.syncConcurrentFirstRechargeFallbackOrderAmount(ctx, o, fallbackBonus); err != nil {
		return err
	}
	if !s.hasAuditLog(ctx, o.ID, "FIRST_RECHARGE_BONUS_FALLBACK_REGULAR") {
		s.writeAuditLog(ctx, o.ID, "FIRST_RECHARGE_BONUS_FALLBACK_REGULAR", "system", map[string]any{
			"claimedByOrderID":     claimedOrderID,
			"skippedBonusAmount":   skippedBonusAmount,
			"fallbackRegularBonus": fallbackBonus,
			"fallbackRedeemCode":   fallbackCode,
		})
	}
	return nil
}

// syncConcurrentFirstRechargeFallbackOrderAmount 在并发次单补发常规现金满赠 FRFB_<orderID> 后，
// 原子且幂等地将补发金额回写到 payment_orders.amount 与 bonus_amount，确保后续全额/部分退款按实际到账现金总额扣回。
// 注意：刻意不更新 updated_at，以保持 doBalance 持有并由 markCompleted 校验的 lease.version 乐观锁有效。
func (s *PaymentService) syncConcurrentFirstRechargeFallbackOrderAmount(ctx context.Context, o *dbent.PaymentOrder, bonus float64) error {
	if s == nil || s.entClient == nil || o == nil || bonus <= 0 {
		return nil
	}
	bonusDec := decimal.NewFromFloat(bonus).Round(2)
	if !bonusDec.IsPositive() {
		return nil
	}
	res, err := s.entClient.ExecContext(ctx, `
		UPDATE payment_orders
		SET amount = ROUND((amount + $1)::numeric, 2),
		    bonus_amount = ROUND((bonus_amount + $1)::numeric, 2),
		    applied_promo_source = $2,
		    first_recharge_bonus_amount = 0,
		    first_recharge_bonus_validity_days = 0
		WHERE id = $3
		  AND first_recharge_bonus_amount > 0
	`, bonusDec, PromoSourceRegularBonus, o.ID)
	if err != nil {
		return fmt.Errorf("sync first-recharge fallback order amount: %w", err)
	}
	if rowsAffected, raErr := res.RowsAffected(); raErr == nil && rowsAffected > 0 {
		o.Amount = decimal.NewFromFloat(o.Amount).Add(bonusDec).Round(2).InexactFloat64()
		o.BonusAmount = decimal.NewFromFloat(o.BonusAmount).Add(bonusDec).Round(2).InexactFloat64()
		o.AppliedPromoSource = PromoSourceRegularBonus
		o.FirstRechargeBonusAmount = 0
		o.FirstRechargeBonusValidityDays = 0
	}
	return nil
}

// getProportionalConsumedFirstRechargeBonus 计算该充值订单在按 refundAmount 退款时，
// 优先扣回未消费首充赠金批次后，仍需从现金余额补扣的已消费首充赠金差额（绝不双重扣回，且自然过期不惩罚用户）。
func (s *PaymentService) getProportionalConsumedFirstRechargeBonus(ctx context.Context, o *dbent.PaymentOrder, refundAmount float64) (float64, error) {
	if s == nil || s.entClient == nil || o == nil || o.OrderType != payment.OrderTypeBalance || o.Amount <= 0 || refundAmount <= 0 {
		return 0, nil
	}
	if o.FirstRechargeBonusAmount <= 0 {
		return 0, nil
	}
	rows, err := s.entClient.QueryContext(ctx, `
		SELECT COALESCE(used_amount, 0),
		       CASE WHEN status = 'active' AND expires_at > NOW() THEN COALESCE(remaining_amount, 0) ELSE 0 END,
		       COALESCE(reversed_amount, 0)
		FROM user_affiliate_rebate_grants
		WHERE source_order_id = $1
		  AND source_type = $2
		LIMIT 1
	`, o.ID, RebateGrantSourceFirstRechargeBonus)
	if err != nil {
		return 0, fmt.Errorf("query first recharge grant usage: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return 0, rows.Err()
	}
	var usedDec, liveRemainingDec, reversedDec decimal.Decimal
	if err := rows.Scan(&usedDec, &liveRemainingDec, &reversedDec); err != nil {
		return 0, err
	}
	if !usedDec.IsPositive() {
		return 0, nil
	}
	ratio := decimal.NewFromFloat(refundAmount).Div(decimal.NewFromFloat(o.Amount))
	if ratio.GreaterThan(decimal.NewFromInt(1)) {
		ratio = decimal.NewFromInt(1)
	}
	if !ratio.IsPositive() {
		return 0, nil
	}
	// 非过期赠金总额 = 已消费 + 当前有效未消费 + 已作废；按退款比例计算本次应回收总额，
	// 优先由剩余有效批次扣回，仅当剩余批次不足以覆盖应回收额时才从现金补扣差额。
	nonExpiredTotal := usedDec.Add(liveRemainingDec).Add(reversedDec)
	targetClawback := nonExpiredTotal.Mul(ratio)
	needed := targetClawback.Sub(reversedDec)
	if !needed.IsPositive() {
		return 0, nil
	}
	cashShortfall := needed.Sub(liveRemainingDec)
	if !cashShortfall.IsPositive() {
		return 0, nil
	}
	if cashShortfall.GreaterThan(usedDec) {
		cashShortfall = usedDec
	}
	return cashShortfall.Round(2).InexactFloat64(), nil
}

// reverseFirstRechargeBonusForRefund 在网关退款成功后将订单关联的 first_recharge_bonus 批次未用 remaining_amount 划入 reversed_amount 作废。
func (s *PaymentService) reverseFirstRechargeBonusForRefund(ctx context.Context, p *RefundPlan) {
	if s == nil || s.entClient == nil || p == nil || p.Order == nil || p.RefundAmount <= 0 || p.Order.Amount <= 0 {
		return
	}
	if p.Order.FirstRechargeBonusAmount <= 0 {
		return
	}
	rCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	reversed, err := s.reverseFirstRechargeBonusForRefundTx(rCtx, p)
	if err != nil {
		slog.Error("first recharge bonus reversal failed after refund", "orderID", p.OrderID, "error", err)
		s.writeAuditLog(rCtx, p.OrderID, "FIRST_RECHARGE_BONUS_REVERSE_FAILED", "system", map[string]any{
			"refundAmount": p.RefundAmount,
			"error":        psErrMsg(err),
		})
		return
	}
	if reversed > 0 {
		s.invalidateUserFirstRechargeGrantCache(rCtx, p.Order.UserID)
	}
}

func (s *PaymentService) reverseFirstRechargeBonusForRefundTx(ctx context.Context, p *RefundPlan) (float64, error) {
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin first recharge bonus reversal: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	txCtx := dbent.NewTxContext(ctx, tx)
	txClient := tx.Client()

	rows, err := txClient.QueryContext(txCtx, `
		SELECT id, initial_amount, used_amount, remaining_amount, reversed_amount
		FROM user_affiliate_rebate_grants
		WHERE source_order_id = $1
		  AND source_type = $2
		  AND status = 'active'
		  AND expires_at > NOW()
		FOR UPDATE
	`, p.OrderID, RebateGrantSourceFirstRechargeBonus)
	if err != nil {
		return 0, fmt.Errorf("lock first recharge grant for refund: %w", err)
	}
	if !rows.Next() {
		rErr := rows.Err()
		_ = rows.Close()
		return 0, rErr
	}
	var grantID int64
	var initialDec, usedDec, remainingDec, reversedDec decimal.Decimal
	if err := rows.Scan(&grantID, &initialDec, &usedDec, &remainingDec, &reversedDec); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()

	if !remainingDec.IsPositive() {
		return 0, nil
	}

	var toReverse decimal.Decimal
	if p.RefundAmount >= p.Order.Amount-1e-6 {
		toReverse = remainingDec
	} else {
		ratio := decimal.NewFromFloat(p.RefundAmount).Div(decimal.NewFromFloat(p.Order.Amount))
		nonExpiredTotal := usedDec.Add(remainingDec).Add(reversedDec)
		targetTotalReversed := nonExpiredTotal.Mul(ratio).Round(UsageBillingMonetaryScale)
		needed := targetTotalReversed.Sub(reversedDec)
		if !needed.IsPositive() {
			return 0, nil
		}
		if needed.GreaterThan(remainingDec) {
			toReverse = remainingDec
		} else {
			toReverse = needed
		}
	}
	if !toReverse.IsPositive() {
		return 0, nil
	}

	newRemaining := remainingDec.Sub(toReverse)
	if _, err := txClient.ExecContext(txCtx, `
		UPDATE user_affiliate_rebate_grants
		SET remaining_amount = remaining_amount - $1,
		    reversed_amount  = reversed_amount + $1,
		    status           = CASE
		                         WHEN remaining_amount - $1 > 0 THEN status
		                         WHEN used_amount > 0 OR expired_amount > 0 THEN 'exhausted'
		                         ELSE 'reversed'
		                       END,
		    updated_at       = NOW()
		WHERE id = $2
	`, toReverse, grantID); err != nil {
		return 0, fmt.Errorf("update reversed first recharge grant: %w", err)
	}

	reversedFloat, _ := toReverse.Float64()
	if err := createPaymentAuditLogTx(txCtx, txClient, p.OrderID, "FIRST_RECHARGE_BONUS_REVERSED", map[string]any{
		"grantID":        grantID,
		"refundAmount":   p.RefundAmount,
		"reversedBonus":  reversedFloat,
		"remainingAfter": newRemaining.InexactFloat64(),
	}); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit first recharge bonus reversal: %w", err)
	}
	committed = true
	return reversedFloat, nil
}

// resolveFirstRechargeConfigUpdate 校验并序列化新人限时首充设置更新。
func (s *PaymentConfigService) resolveFirstRechargeConfigUpdate(req UpdatePaymentConfigRequest) (tiersVal string, stackModeVal string, err error) {
	if req.FirstRechargeWindowHours != nil {
		v := *req.FirstRechargeWindowHours
		if v < FirstRechargeWindowHoursMin || v > FirstRechargeWindowHoursMax {
			return "", "", infraerrors.BadRequest("INVALID_FIRST_RECHARGE_WINDOW_HOURS", "first recharge window hours must be between 0 and 8760")
		}
	}
	if req.FirstRechargeBonusValidityDays != nil {
		v := *req.FirstRechargeBonusValidityDays
		if v < FirstRechargeBonusValidityDaysMin || v > FirstRechargeBonusValidityDaysMax {
			return "", "", infraerrors.BadRequest("INVALID_FIRST_RECHARGE_VALIDITY_DAYS", "first recharge bonus validity days must be between 1 and 3650")
		}
	}
	if req.FirstRechargeNotice != nil {
		if err := validateRechargeBonusNotice(*req.FirstRechargeNotice); err != nil {
			return "", "", infraerrors.BadRequest("INVALID_FIRST_RECHARGE_NOTICE", err.Error())
		}
	}
	if req.FirstRechargeStackMode != nil {
		normalized, ok := NormalizeFirstRechargeStackMode(*req.FirstRechargeStackMode)
		if !ok {
			return "", "", infraerrors.BadRequest("INVALID_FIRST_RECHARGE_STACK_MODE", "first recharge stack mode must be best_of or exclusive")
		}
		stackModeVal = normalized
	}
	if req.FirstRechargeBonusTiers != nil {
		normalizedTiers, normErr := NormalizeFirstRechargeBonusTiers(*req.FirstRechargeBonusTiers)
		if normErr != nil {
			return "", "", infraerrors.BadRequest("INVALID_FIRST_RECHARGE_BONUS_TIERS", normErr.Error())
		}
		tiersVal, err = encodeFirstRechargeBonusTiers(normalizedTiers)
		if err != nil {
			return "", "", err
		}
	}
	return tiersVal, stackModeVal, nil
}
