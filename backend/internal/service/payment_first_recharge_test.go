//go:build unit

package service

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/coupon"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func newMockEntClient(t *testing.T) (*dbent.Client, sqlmock.Sqlmock, *sql.DB) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	drv := entsql.OpenDB(dialect.Postgres, db)
	return dbent.NewClient(dbent.Driver(drv)), mock, db
}

type memPaymentSettingRepo struct {
	vals map[string]string
}

func (m *memPaymentSettingRepo) Get(ctx context.Context, key string) (*Setting, error) {
	return &Setting{Key: key, Value: m.vals[key]}, nil
}
func (m *memPaymentSettingRepo) GetValue(ctx context.Context, key string) (string, error) {
	return m.vals[key], nil
}
func (m *memPaymentSettingRepo) Set(ctx context.Context, key, value string) error {
	if m.vals == nil {
		m.vals = map[string]string{}
	}
	m.vals[key] = value
	return nil
}
func (m *memPaymentSettingRepo) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := m.vals[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}
func (m *memPaymentSettingRepo) SetMultiple(ctx context.Context, settings map[string]string) error {
	if m.vals == nil {
		m.vals = map[string]string{}
	}
	for k, v := range settings {
		m.vals[k] = v
	}
	return nil
}
func (m *memPaymentSettingRepo) GetAll(ctx context.Context) (map[string]string, error) {
	out := make(map[string]string, len(m.vals))
	for k, v := range m.vals {
		out[k] = v
	}
	return out, nil
}
func (m *memPaymentSettingRepo) Delete(ctx context.Context, key string) error {
	delete(m.vals, key)
	return nil
}

func TestFirstRechargeDefaultsAndInviteValidity60Days(t *testing.T) {
	// Rule 3: Invite rebate validity default upgraded to 60 days
	require.Equal(t, 60, AffiliateRebateValidityDaysDefault)
	require.Equal(t, 60, ClampAffiliateRebateValidityDays(0))

	// Rule 1: Default newcomer first-recharge settings (disabled=false, 72h, 30d, 5%/8%/10%, best_of)
	repo := &memPaymentSettingRepo{vals: map[string]string{}}
	cfgSvc := NewPaymentConfigService(nil, repo, nil)
	cfg, err := cfgSvc.GetPaymentConfig(context.Background())
	require.NoError(t, err)
	require.False(t, cfg.FirstRechargeEnabled)
	require.Equal(t, 72, cfg.FirstRechargeWindowHours)
	require.Equal(t, 30, cfg.FirstRechargeBonusValidityDays)
	require.Equal(t, FirstRechargeStackModeBestOf, cfg.FirstRechargeStackMode)
	require.Equal(t, []FirstRechargeBonusTier{
		{MinAmount: 10, BonusPercent: 5},
		{MinAmount: 50, BonusPercent: 8},
		{MinAmount: 100, BonusPercent: 10},
	}, cfg.FirstRechargeBonusTiers)

	// Explicitly setting window_hours = 0 (unlimited time first recharge) and empty tiers [] must persist cleanly
	zeroHours := 0
	emptyTiers := []FirstRechargeBonusTier{}
	exclusive := FirstRechargeStackModeExclusive
	enabled := true
	validity := 45
	err = cfgSvc.UpdatePaymentConfig(context.Background(), UpdatePaymentConfigRequest{
		FirstRechargeEnabled:           &enabled,
		FirstRechargeWindowHours:       &zeroHours,
		FirstRechargeBonusValidityDays: &validity,
		FirstRechargeBonusTiers:        &emptyTiers,
		FirstRechargeStackMode:         &exclusive,
	})
	require.NoError(t, err)

	updated, err := cfgSvc.GetPaymentConfig(context.Background())
	require.NoError(t, err)
	require.True(t, updated.FirstRechargeEnabled)
	require.Equal(t, 0, updated.FirstRechargeWindowHours)
	require.Equal(t, 45, updated.FirstRechargeBonusValidityDays)
	require.Equal(t, FirstRechargeStackModeExclusive, updated.FirstRechargeStackMode)
	require.Empty(t, updated.FirstRechargeBonusTiers)
}

func TestNormalizeFirstRechargeBonusTiersValidation(t *testing.T) {
	capZero := 0.0
	capValid := 25.5
	tiers, err := NormalizeFirstRechargeBonusTiers([]FirstRechargeBonusTier{
		{MinAmount: 100, BonusPercent: 10, MaxBonusAmount: &capValid},
		{MinAmount: 10, BonusPercent: 5, MaxBonusAmount: &capZero},
	})
	require.NoError(t, err)
	require.Len(t, tiers, 2)
	require.Equal(t, 10.0, tiers[0].MinAmount)
	require.Nil(t, tiers[0].MaxBonusAmount, "zero max_bonus_amount should normalize to nil (uncapped)")
	require.Equal(t, 100.0, tiers[1].MinAmount)
	require.NotNil(t, tiers[1].MaxBonusAmount)
	require.Equal(t, 25.5, *tiers[1].MaxBonusAmount)

	// Percent > 100 rejected
	_, err = NormalizeFirstRechargeBonusTiers([]FirstRechargeBonusTier{{MinAmount: 10, BonusPercent: 101}})
	require.Error(t, err)

	// Percent < 0.01 rejected
	_, err = NormalizeFirstRechargeBonusTiers([]FirstRechargeBonusTier{{MinAmount: 10, BonusPercent: 0}})
	require.Error(t, err)

	// Duplicate min_amount rejected
	_, err = NormalizeFirstRechargeBonusTiers([]FirstRechargeBonusTier{
		{MinAmount: 10, BonusPercent: 5},
		{MinAmount: 10, BonusPercent: 8},
	})
	require.Error(t, err)
}

func TestResolveBalancePromoBestOfAndCoupons(t *testing.T) {
	maxCap := 20.0
	cfg := &PaymentConfig{
		Enabled:                        true,
		BalanceRechargeMultiplier:      1.0,
		RechargeBonusMode:              RechargeBonusModeBonus,
		RechargeBonusTiers:             []RechargeBonusTier{{MinAmount: 50, BonusPercent: 6}, {MinAmount: 100, BonusPercent: 10}},
		FirstRechargeEnabled:           true,
		FirstRechargeWindowHours:       72,
		FirstRechargeBonusValidityDays: 30,
		FirstRechargeStackMode:         FirstRechargeStackModeBestOf,
		FirstRechargeBonusTiers: []FirstRechargeBonusTier{
			{MinAmount: 10, BonusPercent: 5},
			{MinAmount: 50, BonusPercent: 8},
			{MinAmount: 100, BonusPercent: 10},
			{MinAmount: 300, BonusPercent: 10, MaxBonusAmount: &maxCap},
		},
	}

	// 1. $50: newcomer 8% ($4.00) > regular 6% ($3.00) -> newcomer wins; cash credited stays $50.00!
	q50 := resolveBalancePromoWithoutCoupon(cfg, 50, payment.DefaultPaymentCurrency, true)
	require.Equal(t, PromoSourceFirstRecharge, q50.AppliedPromoSource)
	require.Equal(t, 50.0, q50.CreditedCash)
	require.Equal(t, 0.0, q50.CashBonus)
	require.Equal(t, 4.0, q50.FirstRechargeBonus)
	require.Equal(t, 30, q50.FirstRechargeValidityDays)

	// 2. $100 tie: newcomer 10% ($10.00) == regular 10% ($10.00) -> regular permanent cash wins on tie!
	q100 := resolveBalancePromoWithoutCoupon(cfg, 100, payment.DefaultPaymentCurrency, true)
	require.Equal(t, PromoSourceRegularBonus, q100.AppliedPromoSource)
	require.Equal(t, 110.0, q100.CreditedCash)
	require.Equal(t, 10.0, q100.CashBonus)
	require.Equal(t, 0.0, q100.FirstRechargeBonus)

	// 3. Exclusive mode + max_bonus_amount cap: $300 in exclusive mode -> 10% capped at $20.00 (even if regular would give $30)
	exclusiveCfg := *cfg
	exclusiveCfg.FirstRechargeStackMode = FirstRechargeStackModeExclusive
	q300 := resolveBalancePromoWithoutCoupon(&exclusiveCfg, 300, payment.DefaultPaymentCurrency, true)
	require.Equal(t, PromoSourceFirstRecharge, q300.AppliedPromoSource)
	require.Equal(t, 300.0, q300.CreditedCash)
	require.Equal(t, 0.0, q300.CashBonus)
	require.Equal(t, 20.0, q300.FirstRechargeBonus)

	// 4. Anti-loop verification: affiliateRebateBaseAmount on a newcomer bonus order uses pure paid principal ($50), never $54!
	ord := &dbent.PaymentOrder{
		OrderType:                payment.OrderTypeBalance,
		Amount:                   q50.CreditedCash,
		BonusAmount:              q50.CashBonus,
		FirstRechargeBonusAmount: q50.FirstRechargeBonus,
	}
	require.Equal(t, 50.0, affiliateRebateBaseAmount(ord))

	// 5. Coupon interaction: non-stackable coupon replaces first-recharge bonus; stackable coupon coexists with winning first-recharge bonus
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	restoreClock := SetFirstRechargeNowFuncForTest(func() time.Time { return now })
	defer restoreClock()

	nonStackCoupon := coupon.Item{
		ID:        7,
		Status:    "available",
		ExpiresAt: now.Add(24 * time.Hour),
		Snapshot: coupon.Template{
			Name:      "NonStack 10% Bonus",
			Kind:      "bonus",
			Currency:  payment.DefaultPaymentCurrency,
			MinAmount: 10,
			Value:     10,
			ValidDays: 7,
			Stackable: false,
		},
	}
	cqNonStack, err := couponRechargeQuoteWithFirstRecharge(nonStackCoupon, cfg, 50, payment.DefaultPaymentCurrency, true)
	require.NoError(t, err)
	require.Equal(t, PromoSourceCoupon, cqNonStack.AppliedPromoSource)
	require.Equal(t, 0.0, cqNonStack.FirstRechargeBonusAmount)
	require.Equal(t, 55.0, cqNonStack.Credited)

	stackCoupon := nonStackCoupon
	stackCoupon.Snapshot.Stackable = true
	cqStack, err := couponRechargeQuoteWithFirstRecharge(stackCoupon, cfg, 50, payment.DefaultPaymentCurrency, true)
	require.NoError(t, err)
	require.Equal(t, PromoSourceFirstRecharge, cqStack.AppliedPromoSource)
	require.Equal(t, 4.0, cqStack.FirstRechargeBonusAmount)
	require.Equal(t, 30, cqStack.FirstRechargeBonusValidityDays)
	require.Equal(t, 55.0, cqStack.Credited, "cash side only includes $50 principal + $5 stackable coupon, not regular 6% bonus")

	// 6. Exclusive mode + stackable coupon below first-recharge tier ($30 < $50 first tier, while regular has $20 -> 6%):
	// Regular tier MUST NOT leak in exclusive mode, and reserveOrderCoupon must match CreateOrder quote!
	exclusiveBelowTierCfg := *cfg
	exclusiveBelowTierCfg.FirstRechargeStackMode = FirstRechargeStackModeExclusive
	exclusiveBelowTierCfg.RechargeBonusTiers = []RechargeBonusTier{{MinAmount: 20, BonusPercent: 6}}
	exclusiveBelowTierCfg.FirstRechargeBonusTiers = []FirstRechargeBonusTier{{MinAmount: 50, BonusPercent: 8}}

	cqExclusiveLow, err := couponRechargeQuoteWithFirstRecharge(stackCoupon, &exclusiveBelowTierCfg, 30, payment.DefaultPaymentCurrency, true)
	require.NoError(t, err)
	require.Equal(t, PromoSourceCoupon, cqExclusiveLow.AppliedPromoSource)
	require.Equal(t, 0.0, cqExclusiveLow.FirstRechargeBonusAmount)
	require.Equal(t, 33.0, cqExclusiveLow.Credited, "must only apply $30 + 10% stackable coupon ($3), NOT regular 6% tier in exclusive mode")
	require.Equal(t, 3.0, cqExclusiveLow.BonusAmount)

	// Verify reserveOrderCoupon uses req.firstRechargeEligible and succeeds without 409 COUPON_QUOTE_CHANGED
	client, mock, _ := newMockEntClient(t)
	paySvc := &PaymentService{entClient: client}
	snapJSON := `{"name":"NonStack 10% Bonus","kind":"bonus","currency":"CNY","min_amount":10,"value":10,"valid_days":7,"stackable":true}`
	mock.ExpectBegin()
	tx, err := client.Tx(context.Background())
	require.NoError(t, err)
	mock.ExpectQuery(`SELECT id,template_id,user_id,snapshot,source,status,order_id,expires_at,used_at,created_at FROM user_recharge_coupons`).
		WithArgs(int64(7), int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "template_id", "user_id", "snapshot", "source", "status", "order_id", "expires_at", "used_at", "created_at"}).
			AddRow(int64(7), int64(1), int64(42), []byte(snapJSON), "admin", "available", nil, now.Add(24*time.Hour), nil, now))
	mock.ExpectExec(`UPDATE user_recharge_coupons SET status='reserved'`).
		WithArgs(int64(7), int64(5001)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO recharge_coupon_orders`).
		WithArgs(int64(5001), int64(7), int64(42), 30.0, 0.0, 3.0, payment.DefaultPaymentCurrency).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	reserveReq := CreateOrderRequest{
		UserID:                42,
		CouponID:              7,
		Amount:                30,
		couponQuote:           cqExclusiveLow,
		firstRechargeEligible: true,
	}
	reserveOrd := &dbent.PaymentOrder{
		ID:                       5001,
		UserID:                   42,
		Amount:                   cqExclusiveLow.Credited,
		PayAmount:                cqExclusiveLow.PayAmount,
		BonusAmount:              cqExclusiveLow.BonusAmount,
		FeeRate:                  cqExclusiveLow.FeeRate,
		FirstRechargeBonusAmount: cqExclusiveLow.FirstRechargeBonusAmount,
		AppliedPromoSource:       cqExclusiveLow.AppliedPromoSource,
	}
	require.NoError(t, paySvc.reserveOrderCoupon(context.Background(), tx, reserveReq, reserveOrd, &exclusiveBelowTierCfg))
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestEvaluateFirstRechargeEligibilityAndProfileSummary(t *testing.T) {
	client, mock, _ := newMockEntClient(t)
	regAt := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	now := regAt.Add(24 * time.Hour) // 24h after signup (< 72h)
	restoreClock := SetFirstRechargeNowFuncForTest(func() time.Time { return now })
	defer restoreClock()

	repo := &memPaymentSettingRepo{vals: map[string]string{
		SettingPaymentEnabled:           "true",
		SettingFirstRechargeEnabled:     "true",
		SettingFirstRechargeWindowHours: "72",
	}}
	cfgSvc := NewPaymentConfigService(client, repo, nil)
	user := &User{ID: 42, CreatedAt: regAt}

	// Eligible newcomer (no prior balance orders or claims)
	mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	summary, err := cfgSvc.GetUserFirstRechargePromoSummary(context.Background(), user)
	require.NoError(t, err)
	require.NotNil(t, summary)
	require.True(t, summary.Eligible)
	require.Equal(t, 10.0, summary.MaxPercent)
	require.Equal(t, 30, summary.ValidityDays)
	require.NotNil(t, summary.ExpiresAt)
	require.Equal(t, regAt.Add(72*time.Hour).Format(time.RFC3339), *summary.ExpiresAt)

	// Window expired (80h after signup > 72h) -> ineligible without even hitting DB
	expiredUser := &User{ID: 43, CreatedAt: now.Add(-80 * time.Hour)}
	expiredSummary, err := cfgSvc.GetUserFirstRechargePromoSummary(context.Background(), expiredUser)
	require.NoError(t, err)
	require.Nil(t, expiredSummary)

	// Prior refunded balance order exists -> ineligible
	mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	ineligibleSummary, err := cfgSvc.GetUserFirstRechargePromoSummary(context.Background(), user)
	require.NoError(t, err)
	require.Nil(t, ineligibleSummary)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTwoPhaseFirstRechargeFulfillmentConcurrencyAndIdempotency(t *testing.T) {
	t.Run("first paid order claims slot and mints separate expiring grant", func(t *testing.T) {
		client, mock, _ := newMockEntClient(t)
		svc := &PaymentService{entClient: client}
		order := &dbent.PaymentOrder{
			ID:                             1001,
			UserID:                         88,
			OrderType:                      payment.OrderTypeBalance,
			Amount:                         100,
			BonusAmount:                    0,
			FirstRechargeBonusAmount:       10,
			FirstRechargeBonusValidityDays: 30,
		}

		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO user_first_recharge_claims`).
			WithArgs(int64(88), int64(1001), sqlmock.AnyArg(), 30).
			WillReturnRows(sqlmock.NewRows([]string{"order_id"}).AddRow(int64(1001)))
		mock.ExpectQuery(`INSERT INTO user_affiliate_rebate_grants`).
			WithArgs(int64(88), int64(1001), RebateGrantSourceFirstRechargeBonus, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), 30).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(501)))
		mock.ExpectExec(`UPDATE user_first_recharge_claims`).
			WithArgs(int64(501), int64(88), int64(1001)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`INSERT INTO "payment_audit_logs"`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9001)))
		mock.ExpectCommit()

		require.NoError(t, svc.applyFirstRechargeBonusForOrder(context.Background(), order))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("same order retry is idempotent without minting duplicate grant", func(t *testing.T) {
		client, mock, _ := newMockEntClient(t)
		svc := &PaymentService{entClient: client}
		order := &dbent.PaymentOrder{
			ID:                             1001,
			UserID:                         88,
			OrderType:                      payment.OrderTypeBalance,
			Amount:                         100,
			FirstRechargeBonusAmount:       10,
			FirstRechargeBonusValidityDays: 30,
		}

		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO user_first_recharge_claims`).
			WillReturnRows(sqlmock.NewRows([]string{"order_id"})) // conflict
		mock.ExpectQuery(`SELECT order_id, grant_id FROM user_first_recharge_claims`).
			WithArgs(int64(88)).
			WillReturnRows(sqlmock.NewRows([]string{"order_id", "grant_id"}).AddRow(int64(1001), int64(501)))
		mock.ExpectCommit()

		require.NoError(t, svc.applyFirstRechargeBonusForOrder(context.Background(), order))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("second concurrent paid order loses claim and skips duplicate bonus safely", func(t *testing.T) {
		client, mock, _ := newMockEntClient(t)
		svc := &PaymentService{entClient: client}
		secondOrder := &dbent.PaymentOrder{
			ID:                             1002,
			UserID:                         88,
			OrderType:                      payment.OrderTypeBalance,
			Amount:                         100,
			FirstRechargeBonusAmount:       10,
			FirstRechargeBonusValidityDays: 30,
		}

		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO user_first_recharge_claims`).
			WillReturnRows(sqlmock.NewRows([]string{"order_id"})) // conflict: user 88 already claimed by order 1001
		mock.ExpectQuery(`SELECT order_id, grant_id FROM user_first_recharge_claims`).
			WithArgs(int64(88)).
			WillReturnRows(sqlmock.NewRows([]string{"order_id", "grant_id"}).AddRow(int64(1001), int64(501)))
		mock.ExpectQuery(`INSERT INTO "payment_audit_logs"`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9002)))
		mock.ExpectCommit()

		require.NoError(t, svc.applyFirstRechargeBonusForOrder(context.Background(), secondOrder))
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

type stubRefundBalanceRepo struct {
	UserRepository
	balance float64
}

func (r stubRefundBalanceRepo) RefundableBalance(_ context.Context, _ int64) (float64, error) {
	return r.balance, nil
}

func TestFirstRechargePromoSummary_SubsiteAndDisabledPaymentGates(t *testing.T) {
	client, mock, _ := newMockEntClient(t)
	regAt := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	now := regAt.Add(12 * time.Hour)
	restoreClock := SetFirstRechargeNowFuncForTest(func() time.Time { return now })
	defer restoreClock()

	baseVals := func() map[string]string {
		return map[string]string{
			SettingPaymentEnabled:           "true",
			SettingBalancePayDisabled:       "false",
			SettingFirstRechargeEnabled:     "true",
			SettingFirstRechargeWindowHours: "72",
		}
	}
	user := &User{ID: 42, CreatedAt: regAt}

	t.Run("payment disabled returns nil without DB query", func(t *testing.T) {
		vals := baseVals()
		vals[SettingPaymentEnabled] = "false"
		cfgSvc := NewPaymentConfigService(client, &memPaymentSettingRepo{vals: vals}, nil)
		summary, err := cfgSvc.GetUserFirstRechargePromoSummary(context.Background(), user)
		require.NoError(t, err)
		require.Nil(t, summary)
	})

	t.Run("balance pay disabled returns nil without DB query", func(t *testing.T) {
		vals := baseVals()
		vals[SettingBalancePayDisabled] = "true"
		cfgSvc := NewPaymentConfigService(client, &memPaymentSettingRepo{vals: vals}, nil)
		summary, err := cfgSvc.GetUserFirstRechargePromoSummary(context.Background(), user)
		require.NoError(t, err)
		require.Nil(t, summary)
	})

	t.Run("EvaluateFirstRechargeEligibility respects disabled payment and balance flags", func(t *testing.T) {
		eligible, _, err := EvaluateFirstRechargeEligibility(context.Background(), client, &PaymentConfig{
			Enabled:                 false,
			BalanceDisabled:         false,
			FirstRechargeEnabled:    true,
			FirstRechargeBonusTiers: DefaultFirstRechargeBonusTiers(),
		}, user, now)
		require.NoError(t, err)
		require.False(t, eligible)

		eligible, _, err = EvaluateFirstRechargeEligibility(context.Background(), client, &PaymentConfig{
			Enabled:                 true,
			BalanceDisabled:         true,
			FirstRechargeEnabled:    true,
			FirstRechargeBonusTiers: DefaultFirstRechargeBonusTiers(),
		}, user, now)
		require.NoError(t, err)
		require.False(t, eligible)
	})

	t.Run("subsite user inherits online balance recharge and is eligible when enabled", func(t *testing.T) {
		subID := int64(77)
		subUser := &User{ID: 42, CreatedAt: regAt, SubsiteID: &subID}
		cfgSvc := NewPaymentConfigService(client, &memPaymentSettingRepo{vals: baseVals()}, nil)
		mock.ExpectQuery(`SELECT EXISTS`).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
		summary, err := cfgSvc.GetUserFirstRechargePromoSummary(context.Background(), subUser)
		require.NoError(t, err)
		require.NotNil(t, summary)
		require.True(t, summary.Eligible)
	})

	t.Run("subsite request context inherits online balance recharge and respects disabled flags", func(t *testing.T) {
		subCtx := WithSubsiteTenant(context.Background(), &Subsite{ID: 77, Status: StatusActive})

		cfgSvc := NewPaymentConfigService(client, &memPaymentSettingRepo{vals: baseVals()}, nil)
		mock.ExpectQuery(`SELECT EXISTS`).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
		summary, err := cfgSvc.GetUserFirstRechargePromoSummary(subCtx, user)
		require.NoError(t, err)
		require.NotNil(t, summary)
		require.True(t, summary.Eligible)

		disabledVals := baseVals()
		disabledVals[SettingBalancePayDisabled] = "true"
		disabledSvc := NewPaymentConfigService(client, &memPaymentSettingRepo{vals: disabledVals}, nil)
		summaryDisabled, err := disabledSvc.GetUserFirstRechargePromoSummary(subCtx, user)
		require.NoError(t, err)
		require.Nil(t, summaryDisabled)

		// Per-subsite payment_enabled=false disables first-recharge promo without hitting DB.
		payOff := false
		payOffCtx := WithSubsiteTenant(context.Background(), &Subsite{ID: 78, Status: StatusActive, PaymentEnabled: &payOff})
		summaryPayOff, err := cfgSvc.GetUserFirstRechargePromoSummary(payOffCtx, user)
		require.NoError(t, err)
		require.Nil(t, summaryPayOff)
	})

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestFirstRechargeStackableDiscountCouponUsesPostDiscountPayBase(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	restoreClock := SetFirstRechargeNowFuncForTest(func() time.Time { return now })
	defer restoreClock()

	cfg := &PaymentConfig{
		Enabled:                        true,
		BalanceRechargeMultiplier:      1.0,
		RechargeBonusMode:              RechargeBonusModeBonus,
		FirstRechargeEnabled:           true,
		FirstRechargeWindowHours:       72,
		FirstRechargeBonusValidityDays: 30,
		FirstRechargeStackMode:         FirstRechargeStackModeBestOf,
		FirstRechargeBonusTiers: []FirstRechargeBonusTier{
			{MinAmount: 10, BonusPercent: 5},
			{MinAmount: 50, BonusPercent: 8},
			{MinAmount: 100, BonusPercent: 10},
		},
	}

	// Stackable fixed discount (-20 on 100 -> payBase 80): must hit the 50 (8%) tier on 80 = 6.40, NOT 100 (10%) = 10.00.
	fixedCoupon := coupon.Item{
		ID:        21,
		Status:    "available",
		ExpiresAt: now.Add(24 * time.Hour),
		Snapshot: coupon.Template{
			Name:      "Stackable Fixed 20 Off",
			Kind:      "fixed",
			Currency:  payment.DefaultPaymentCurrency,
			MinAmount: 50,
			Value:     20,
			ValidDays: 7,
			Stackable: true,
		},
	}
	qFixed, err := couponRechargeQuoteWithFirstRecharge(fixedCoupon, cfg, 100, payment.DefaultPaymentCurrency, true)
	require.NoError(t, err)
	require.Equal(t, 80.0, qFixed.PayBase)
	require.Equal(t, PromoSourceFirstRecharge, qFixed.AppliedPromoSource)
	require.Equal(t, 6.4, qFixed.FirstRechargeBonusAmount)
	require.Equal(t, 30, qFixed.FirstRechargeBonusValidityDays)

	// Stackable percent discount (10% off on 100 -> payBase 90): must hit the 50 (8%) tier on 90 = 7.20, NOT 10.00.
	pctCoupon := coupon.Item{
		ID:        22,
		Status:    "available",
		ExpiresAt: now.Add(24 * time.Hour),
		Snapshot: coupon.Template{
			Name:      "Stackable 10% Off",
			Kind:      "percent",
			Currency:  payment.DefaultPaymentCurrency,
			MinAmount: 50,
			Value:     10,
			ValidDays: 7,
			Stackable: true,
		},
	}
	qPct, err := couponRechargeQuoteWithFirstRecharge(pctCoupon, cfg, 100, payment.DefaultPaymentCurrency, true)
	require.NoError(t, err)
	require.Equal(t, 90.0, qPct.PayBase)
	require.Equal(t, PromoSourceFirstRecharge, qPct.AppliedPromoSource)
	require.Equal(t, 7.2, qPct.FirstRechargeBonusAmount)
}

func TestFirstRechargeConcurrentDoubleOrderFallbackRegularBonus(t *testing.T) {
	client, mock, _ := newMockEntClient(t)
	cfgRepo := &memPaymentSettingRepo{vals: map[string]string{
		SettingPaymentEnabled:           "true",
		SettingBalanceRechargeMult:      "1",
		SettingRechargeBonusTiers:       `[{"min_amount":50,"bonus_percent":6}]`,
		SettingFirstRechargeEnabled:     "true",
		SettingFirstRechargeWindowHours: "72",
	}}
	cfgSvc := NewPaymentConfigService(client, cfgRepo, nil)

	redeemRepo := &paymentFulfillmentRedeemRepo{}
	credited := 0.0
	userRepo := &mockUserRepo{getByIDUser: &User{ID: 88, Balance: 100}}
	userRepo.updateBalanceFn = func(_ context.Context, id int64, amount float64) error {
		require.Equal(t, int64(88), id)
		credited += amount
		return nil
	}
	redeemSvc := NewRedeemService(redeemRepo, userRepo, nil, &paymentFulfillmentRedeemCacheStub{}, nil, client, nil, nil)
	svc := &PaymentService{
		entClient:     client,
		configService: cfgSvc,
		redeemService: redeemSvc,
		userRepo:      userRepo,
	}

	secondOrder := &dbent.PaymentOrder{
		ID:                             1002,
		UserID:                         88,
		OrderType:                      payment.OrderTypeBalance,
		RechargeCode:                   "PAY_1002",
		Amount:                         100,
		BonusAmount:                    0,
		FirstRechargeBonusAmount:       10,
		FirstRechargeBonusValidityDays: 30,
		AppliedPromoSource:             PromoSourceFirstRecharge,
	}

	// 1. Concurrent losing order commits read tx FIRST (no audit insert inside tx), records
	// FIRST_RECHARGE_BONUS_SKIPPED_CONCURRENT outside tx, credits deterministic FRFB_1002 ($6),
	// and syncs payment_orders.amount/bonus_amount (without touching updated_at!).
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO user_first_recharge_claims`).
		WillReturnRows(sqlmock.NewRows([]string{"order_id"})) // conflict: user 88 claimed by order 1001
	mock.ExpectQuery(`SELECT order_id, grant_id FROM user_first_recharge_claims`).
		WithArgs(int64(88)).
		WillReturnRows(sqlmock.NewRows([]string{"order_id", "grant_id"}).AddRow(int64(1001), int64(501)))
	mock.ExpectCommit()

	// Skipped audit log outside tx
	mock.ExpectQuery(`SELECT COUNT`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`INSERT INTO "payment_audit_logs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9002)))

	// Fallback redeem tx + payment_orders amount/bonus_amount sync + fallback audit log
	mock.ExpectBegin()
	mock.ExpectCommit()
	mock.ExpectExec(`(?s)UPDATE payment_orders\s+SET amount = ROUND\(\(amount \+ \$1\)::numeric, 2\),\s+bonus_amount = ROUND\(\(bonus_amount \+ \$1\)::numeric, 2\),\s+applied_promo_source = \$2,\s+first_recharge_bonus_amount = 0,\s+first_recharge_bonus_validity_days = 0\s+WHERE id = \$3\s+AND first_recharge_bonus_amount > 0`).
		WithArgs(decimal.NewFromFloat(6.0).Round(2), PromoSourceRegularBonus, int64(1002)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT COUNT`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`INSERT INTO "payment_audit_logs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9003)))

	require.NoError(t, svc.applyFirstRechargeBonusForOrder(context.Background(), secondOrder))
	require.InDelta(t, 6.0, credited, 1e-9)
	require.Equal(t, 1, redeemRepo.createCalls)
	fallbackCode := redeemRepo.codesByCode["FRFB_1002"]
	require.NotNil(t, fallbackCode, "expected deterministic fallback redeem code FRFB_1002")
	require.Equal(t, StatusUsed, fallbackCode.Status)
	require.InDelta(t, 6.0, fallbackCode.Value, 1e-9)
	require.InDelta(t, 106.0, secondOrder.Amount, 1e-9)
	require.InDelta(t, 6.0, secondOrder.BonusAmount, 1e-9)
	require.Equal(t, 0.0, secondOrder.FirstRechargeBonusAmount)
	require.Equal(t, PromoSourceRegularBonus, secondOrder.AppliedPromoSource)

	// 2. Retry on stale snapshot where FIRST_RECHARGE_BONUS_SKIPPED_CONCURRENT already exists:
	// tx commits cleanly without any INSERT inside tx (preventing PG pq.ErrInFailedTransaction),
	// skipped audit log sees existing count=1 (no duplicate insert), FRFB_1002 is already used,
	// and UPDATE payment_orders affects 0 rows -> NO double-credit and NO double-add!
	staleCopy := &dbent.PaymentOrder{
		ID:                             1002,
		UserID:                         88,
		OrderType:                      payment.OrderTypeBalance,
		RechargeCode:                   "PAY_1002",
		Amount:                         106,
		BonusAmount:                    6,
		FirstRechargeBonusAmount:       10,
		FirstRechargeBonusValidityDays: 30,
		AppliedPromoSource:             PromoSourceFirstRecharge,
	}
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO user_first_recharge_claims`).
		WillReturnRows(sqlmock.NewRows([]string{"order_id"}))
	mock.ExpectQuery(`SELECT order_id, grant_id FROM user_first_recharge_claims`).
		WithArgs(int64(88)).
		WillReturnRows(sqlmock.NewRows([]string{"order_id", "grant_id"}).AddRow(int64(1001), int64(501)))
	mock.ExpectCommit()
	mock.ExpectQuery(`SELECT COUNT`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1)) // already recorded -> no duplicate INSERT
	mock.ExpectExec(`UPDATE payment_orders`).
		WithArgs(decimal.NewFromFloat(6.0).Round(2), PromoSourceRegularBonus, int64(1002)).
		WillReturnResult(sqlmock.NewResult(0, 0)) // already synced -> 0 rows affected
	mock.ExpectQuery(`SELECT COUNT`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1)) // fallback audit already recorded

	require.NoError(t, svc.applyFirstRechargeBonusForOrder(context.Background(), staleCopy))
	require.InDelta(t, 6.0, credited, 1e-9)
	require.Equal(t, 1, redeemRepo.createCalls)
	require.InDelta(t, 106.0, staleCopy.Amount, 1e-9)
	require.InDelta(t, 6.0, staleCopy.BonusAmount, 1e-9)

	// 3. Crash-recovery retry: FRFB_1002 was redeemed before crash, but payment_orders was NOT yet synced.
	// Retry sees redeemActionSkipCompleted and STILL heals payment_orders.amount/bonus_amount!
	unsyncedRetry := &dbent.PaymentOrder{
		ID:                             1002,
		UserID:                         88,
		OrderType:                      payment.OrderTypeBalance,
		RechargeCode:                   "PAY_1002",
		Amount:                         100,
		BonusAmount:                    0,
		FirstRechargeBonusAmount:       10,
		FirstRechargeBonusValidityDays: 30,
		AppliedPromoSource:             PromoSourceFirstRecharge,
	}
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO user_first_recharge_claims`).
		WillReturnRows(sqlmock.NewRows([]string{"order_id"}))
	mock.ExpectQuery(`SELECT order_id, grant_id FROM user_first_recharge_claims`).
		WithArgs(int64(88)).
		WillReturnRows(sqlmock.NewRows([]string{"order_id", "grant_id"}).AddRow(int64(1001), int64(501)))
	mock.ExpectCommit()
	mock.ExpectQuery(`SELECT COUNT`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec(`UPDATE payment_orders`).
		WithArgs(decimal.NewFromFloat(6.0).Round(2), PromoSourceRegularBonus, int64(1002)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT COUNT`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`INSERT INTO "payment_audit_logs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9004)))

	require.NoError(t, svc.applyFirstRechargeBonusForOrder(context.Background(), unsyncedRetry))
	require.InDelta(t, 6.0, credited, 1e-9)
	require.InDelta(t, 106.0, unsyncedRetry.Amount, 1e-9)
	require.InDelta(t, 6.0, unsyncedRetry.BonusAmount, 1e-9)

	// 4. doBalance retry validation: synced order amount ($106) matches main redeem code ($100) + used FRFB_1002 ($6).
	usedBy := int64(88)
	mainCode := &RedeemCode{
		Code:   "PAY_1002",
		Type:   RedeemTypeBalance,
		Value:  100,
		Status: StatusUsed,
		UsedBy: &usedBy,
	}
	require.NoError(t, svc.validatePaymentRedeemCodeForFulfillment(context.Background(), secondOrder, mainCode))

	// 5. Full refund after fallback deducts synced Amount ($106 = $100 principal + $6 cash bonus), not just $100.
	refundSvcInsufficient := &PaymentService{
		entClient: client,
		userRepo:  stubRefundBalanceRepo{balance: 100.0},
	}
	planInsufficient := &RefundPlan{OrderID: 1002, Order: secondOrder, RefundAmount: secondOrder.Amount}
	resInsufficient := refundSvcInsufficient.prepDeduct(context.Background(), secondOrder, planInsufficient, false)
	require.NotNil(t, resInsufficient)
	require.True(t, resInsufficient.RequireForce)

	refundSvcSufficient := &PaymentService{
		entClient: client,
		userRepo:  stubRefundBalanceRepo{balance: 106.0},
	}
	planFull := &RefundPlan{OrderID: 1002, Order: secondOrder, RefundAmount: secondOrder.Amount}
	require.Nil(t, refundSvcSufficient.prepDeduct(context.Background(), secondOrder, planFull, false))
	require.InDelta(t, 106.0, planFull.BalanceToDeduct, 1e-9)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestFirstRechargeRefundAntiAbuseAndGrantReversal(t *testing.T) {
	t.Run("consumed first-recharge bonus blocks non-force full cash refund and scales without double-clawback", func(t *testing.T) {
		client, mock, _ := newMockEntClient(t)
		// User paid $100 -> $100 cash + $10 grant. User spent $10 grant via FIFO; cash balance is still $100!
		svc := &PaymentService{
			entClient: client,
			userRepo:  stubRefundBalanceRepo{balance: 100.0},
		}
		order := &dbent.PaymentOrder{
			ID:                       2001,
			UserID:                   77,
			OrderType:                payment.OrderTypeBalance,
			Amount:                   100.0,
			FirstRechargeBonusAmount: 10.0,
		}
		usageQueryRe := `(?s)SELECT COALESCE\(used_amount, 0\),\s*CASE WHEN status = 'active' AND expires_at > NOW\(\) THEN COALESCE\(remaining_amount, 0\) ELSE 0 END,\s*COALESCE\(reversed_amount, 0\)`
		usageCols := []string{"used_amount", "live_remaining", "reversed_amount"}

		// 1. Full refund ($100) with force=false requires $100 + $10 = $110 > $100 -> RequireForce: true!
		mock.ExpectQuery(usageQueryRe).
			WithArgs(int64(2001), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows(usageCols).AddRow(decimal.NewFromFloat(10.0), decimal.Zero, decimal.Zero))

		planFull := &RefundPlan{OrderID: 2001, Order: order, RefundAmount: 100.0}
		resFull := svc.prepDeduct(context.Background(), order, planFull, false)
		require.NotNil(t, resFull)
		require.True(t, resFull.RequireForce)

		// 2. Partial refund ($50) with fully consumed grant requires $50 + ($10 * 0.5) = $55 <= $100 -> allowed, deducts $55!
		mock.ExpectQuery(usageQueryRe).
			WithArgs(int64(2001), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows(usageCols).AddRow(decimal.NewFromFloat(10.0), decimal.Zero, decimal.Zero))

		planHalf := &RefundPlan{OrderID: 2001, Order: order, RefundAmount: 50.0}
		resHalf := svc.prepDeduct(context.Background(), order, planHalf, false)
		require.Nil(t, resHalf)
		require.Equal(t, 55.0, planHalf.BalanceToDeduct)

		// 3. Partial refund ($50) with partially used grant (used=$4, liveRemaining=$6): target clawback=$5 is fully
		// covered by liveRemaining=$6 -> $0 cash shortfall (NO double-clawback!).
		mock.ExpectQuery(usageQueryRe).
			WithArgs(int64(2001), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows(usageCols).AddRow(decimal.NewFromFloat(4.0), decimal.NewFromFloat(6.0), decimal.Zero))

		planPartialCovered := &RefundPlan{OrderID: 2001, Order: order, RefundAmount: 50.0}
		resPartialCovered := svc.prepDeduct(context.Background(), order, planPartialCovered, false)
		require.Nil(t, resPartialCovered)
		require.Equal(t, 50.0, planPartialCovered.BalanceToDeduct)

		// 4. Partial refund ($80) with partially used grant (used=$4, liveRemaining=$6): target clawback=$8,
		// liveRemaining covers $6 so cash only deducts shortfall $2 -> $80 + $2 = $82 (total clawback = $8, no double-clawback).
		mock.ExpectQuery(usageQueryRe).
			WithArgs(int64(2001), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows(usageCols).AddRow(decimal.NewFromFloat(4.0), decimal.NewFromFloat(6.0), decimal.Zero))

		planPartialShortfall := &RefundPlan{OrderID: 2001, Order: order, RefundAmount: 80.0}
		resPartialShortfall := svc.prepDeduct(context.Background(), order, planPartialShortfall, false)
		require.Nil(t, resPartialShortfall)
		require.Equal(t, 82.0, planPartialShortfall.BalanceToDeduct)

		// 5. Naturally expired grant (used_amount = 0, live_remaining = 0) -> does NOT penalize user; full $100 refund succeeds!
		mock.ExpectQuery(usageQueryRe).
			WithArgs(int64(2001), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows(usageCols).AddRow(decimal.Zero, decimal.Zero, decimal.Zero))

		planExpiredGrant := &RefundPlan{OrderID: 2001, Order: order, RefundAmount: 100.0}
		resExpiredGrant := svc.prepDeduct(context.Background(), order, planExpiredGrant, false)
		require.Nil(t, resExpiredGrant)
		require.Equal(t, 100.0, planExpiredGrant.BalanceToDeduct)

		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("reverseFirstRechargeBonusForRefundTx moves unspent remaining_amount to reversed_amount and sets exhausted when partially used", func(t *testing.T) {
		client, mock, _ := newMockEntClient(t)
		svc := &PaymentService{entClient: client}
		order := &dbent.PaymentOrder{
			ID:                       2002,
			UserID:                   77,
			OrderType:                payment.OrderTypeBalance,
			Amount:                   100.0,
			FirstRechargeBonusAmount: 10.0,
		}
		selectForUpdateRe := `(?s)SELECT id, initial_amount, used_amount, remaining_amount, reversed_amount\s+FROM user_affiliate_rebate_grants\s+WHERE source_order_id = \$1\s+AND source_type = \$2\s+AND status = 'active'\s+AND expires_at > NOW\(\)\s+FOR UPDATE`
		updateRe := `(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1,\s+reversed_amount\s+= reversed_amount \+ \$1,\s+status\s+= CASE\s+WHEN remaining_amount - \$1 > 0 THEN status\s+WHEN used_amount > 0 OR expired_amount > 0 THEN 'exhausted'\s+ELSE 'reversed'\s+END`
		grantCols := []string{"id", "initial_amount", "used_amount", "remaining_amount", "reversed_amount"}

		// 1. Full refund on partially used grant ($2.50 used, $7.50 remaining): reverses $7.50 and SQL transitions zeroed grant to 'exhausted'.
		planFull := &RefundPlan{OrderID: 2002, Order: order, RefundAmount: 100.0}
		mock.ExpectBegin()
		mock.ExpectQuery(selectForUpdateRe).
			WithArgs(int64(2002), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows(grantCols).
				AddRow(int64(601), decimal.NewFromFloat(10), decimal.NewFromFloat(2.5), decimal.NewFromFloat(7.5), decimal.Zero))
		mock.ExpectExec(updateRe).
			WithArgs(decimal.NewFromFloat(7.5), int64(601)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`INSERT INTO "payment_audit_logs"`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9003)))
		mock.ExpectCommit()

		reversed, err := svc.reverseFirstRechargeBonusForRefundTx(context.Background(), planFull)
		require.NoError(t, err)
		require.Equal(t, 7.5, reversed)

		// 2. Partial refund ($80/$100) on partially used grant ($4 used, $6 remaining): target clawback=$8,
		// caps grant reversal to remaining $6 (matching the $2 cash shortfall from prepDeduct -> zero double-clawback)
		// and transitions zeroed partially-used grant to status='exhausted'.
		planPartialZero := &RefundPlan{OrderID: 2002, Order: order, RefundAmount: 80.0}
		mock.ExpectBegin()
		mock.ExpectQuery(selectForUpdateRe).
			WithArgs(int64(2002), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows(grantCols).
				AddRow(int64(601), decimal.NewFromFloat(10), decimal.NewFromFloat(4.0), decimal.NewFromFloat(6.0), decimal.Zero))
		mock.ExpectExec(updateRe).
			WithArgs(decimal.NewFromFloat(6.0), int64(601)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`INSERT INTO "payment_audit_logs"`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9004)))
		mock.ExpectCommit()

		reversedPartial, err := svc.reverseFirstRechargeBonusForRefundTx(context.Background(), planPartialZero)
		require.NoError(t, err)
		require.Equal(t, 6.0, reversedPartial)

		// 3. Expired-but-unswept grant filtered out by expires_at > NOW(): no reversal written.
		mock.ExpectBegin()
		mock.ExpectQuery(selectForUpdateRe).
			WithArgs(int64(2002), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows(grantCols))
		mock.ExpectRollback()

		reversedExpired, err := svc.reverseFirstRechargeBonusForRefundTx(context.Background(), planFull)
		require.NoError(t, err)
		require.Equal(t, 0.0, reversedExpired)

		require.NoError(t, mock.ExpectationsWereMet())
	})
}
