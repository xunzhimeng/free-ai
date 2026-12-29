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

func TestFirstRechargeRefundAntiAbuseAndGrantReversal(t *testing.T) {
	t.Run("consumed first-recharge bonus blocks non-force full cash refund and scales proportionally", func(t *testing.T) {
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

		// 1. Full refund ($100) with force=false requires $100 + $10 = $110 > $100 -> RequireForce: true!
		mock.ExpectQuery(`SELECT COALESCE\(used_amount, 0\)`).
			WithArgs(int64(2001), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows([]string{"used_amount"}).AddRow(decimal.NewFromFloat(10.0)))

		planFull := &RefundPlan{OrderID: 2001, Order: order, RefundAmount: 100.0}
		resFull := svc.prepDeduct(context.Background(), order, planFull, false)
		require.NotNil(t, resFull)
		require.True(t, resFull.RequireForce)

		// 2. Partial refund ($50) with force=false requires $50 + ($10 * 0.5) = $55 <= $100 -> allowed, deducts $55!
		mock.ExpectQuery(`SELECT COALESCE\(used_amount, 0\)`).
			WithArgs(int64(2001), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows([]string{"used_amount"}).AddRow(decimal.NewFromFloat(10.0)))

		planHalf := &RefundPlan{OrderID: 2001, Order: order, RefundAmount: 50.0}
		resHalf := svc.prepDeduct(context.Background(), order, planHalf, false)
		require.Nil(t, resHalf)
		require.Equal(t, 55.0, planHalf.BalanceToDeduct)

		// 3. Naturally expired grant (used_amount = 0, expired_amount = 10) -> does NOT penalize user; full $100 refund succeeds!
		mock.ExpectQuery(`SELECT COALESCE\(used_amount, 0\)`).
			WithArgs(int64(2001), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows([]string{"used_amount"}).AddRow(decimal.Zero))

		planExpiredGrant := &RefundPlan{OrderID: 2001, Order: order, RefundAmount: 100.0}
		resExpiredGrant := svc.prepDeduct(context.Background(), order, planExpiredGrant, false)
		require.Nil(t, resExpiredGrant)
		require.Equal(t, 100.0, planExpiredGrant.BalanceToDeduct)

		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("reverseFirstRechargeBonusForRefundTx moves unspent remaining_amount to reversed_amount", func(t *testing.T) {
		client, mock, _ := newMockEntClient(t)
		svc := &PaymentService{entClient: client}
		order := &dbent.PaymentOrder{
			ID:                       2002,
			UserID:                   77,
			OrderType:                payment.OrderTypeBalance,
			Amount:                   100.0,
			FirstRechargeBonusAmount: 10.0,
		}
		plan := &RefundPlan{OrderID: 2002, Order: order, RefundAmount: 100.0}

		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT id, initial_amount, remaining_amount, reversed_amount`).
			WithArgs(int64(2002), RebateGrantSourceFirstRechargeBonus).
			WillReturnRows(sqlmock.NewRows([]string{"id", "initial_amount", "remaining_amount", "reversed_amount"}).
				AddRow(int64(601), decimal.NewFromFloat(10), decimal.NewFromFloat(7.5), decimal.Zero))
		mock.ExpectExec(`UPDATE user_affiliate_rebate_grants`).
			WithArgs(sqlmock.AnyArg(), int64(601)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`INSERT INTO "payment_audit_logs"`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9003)))
		mock.ExpectCommit()

		reversed, err := svc.reverseFirstRechargeBonusForRefundTx(context.Background(), plan)
		require.NoError(t, err)
		require.Equal(t, 7.5, reversed)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
