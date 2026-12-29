//go:build unit

package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestDeductUsageBillingWallet_FIFORebateGrantsFullCover(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	// Deadlock-safe lock order: lock users FOR NO KEY UPDATE before locking rebate grants.
	mock.ExpectQuery(lockUserBalanceForBillingSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(0.0))

	// Two active grants in FIFO expires_at order: grant #11 ($1.50), grant #15 ($3.00)
	mock.ExpectQuery(selectRebateGrantsSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "remaining_amount"}).
			AddRow(int64(11), "1.50000000").
			AddRow(int64(15), "3.00000000"))

	// Grant #11 exhausted ($1.50), Grant #15 partially used ($1.00) for total $2.50
	mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1`).
		WithArgs(decimal.RequireFromString("1.5"), "exhausted", int64(11)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1`).
		WithArgs(decimal.RequireFromString("1"), "active", int64(15)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	newBal, rebateDeducted, sufficient, err := deductUsageBillingWallet(ctx, tx, 42, 2.5)
	require.NoError(t, err)
	require.True(t, sufficient)
	require.InDelta(t, 0.0, newBal, 1e-9)
	require.InDelta(t, 2.5, rebateDeducted, 1e-9)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductUsageBillingWallet_PartialRebateThenCashBalance(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	mock.ExpectQuery(lockUserBalanceForBillingSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(10.0))

	mock.ExpectQuery(selectRebateGrantsSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "remaining_amount"}).
			AddRow(int64(11), "1.25000000"))
	mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1`).
		WithArgs(decimal.RequireFromString("1.25"), "exhausted", int64(11)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	// Remaining $2.75 deducted from users.balance ($10.00 -> $7.25)
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(2.75, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(7.25))
	mock.ExpectCommit()

	newBal, rebateDeducted, sufficient, err := deductUsageBillingWallet(ctx, tx, 42, 4.0)
	require.NoError(t, err)
	require.True(t, sufficient)
	require.InDelta(t, 7.25, newBal, 1e-9)
	require.InDelta(t, 1.25, rebateDeducted, 1e-9)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestApplyUsageBillingBatchBalance_SplitsRebateAndCashAcrossBatch(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	mock.ExpectQuery(`(?s)SELECT balance\s+FROM users\s+WHERE id = \$1 AND deleted_at IS NULL\s+FOR NO KEY UPDATE`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow("10.00000000"))

	mock.ExpectQuery(selectRebateGrantsSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "remaining_amount"}).
			AddRow(int64(21), "5.00000000"))
	mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1`).
		WithArgs(decimal.RequireFromString("5"), "exhausted", int64(21)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	// Total batch = 3 + 4 = 7, rebate = 5, cash = 2 -> new balance = 8
	mock.ExpectQuery(`(?s)UPDATE users\s+SET balance = balance - \$1`).
		WithArgs(decimal.RequireFromString("2"), int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow("8.00000000"))
	mock.ExpectCommit()

	cmds := []*service.UsageBillingCommand{
		{UserID: 42, BalanceCost: 3.0},
		{UserID: 42, BalanceCost: 4.0},
	}
	applied := []bool{true, true}
	outcomes := []service.UsageBillingBatchOutcome{
		{Result: &service.UsageBillingApplyResult{Applied: true}},
		{Result: &service.UsageBillingApplyResult{Applied: true}},
	}

	require.NoError(t, applyUsageBillingBatchBalance(ctx, tx, 42, cmds, applied, outcomes))
	// Cmd 0 ($3): 100% rebate, balance remains 10
	require.InDelta(t, 3.0, outcomes[0].Result.RebateDeducted, 1e-9)
	require.InDelta(t, 10.0, *outcomes[0].Result.NewBalance, 1e-9)
	require.False(t, outcomes[0].Result.BalanceOverdrafted)
	// Cmd 1 ($4): $2 rebate + $2 cash, balance drops to 8
	require.InDelta(t, 2.0, outcomes[1].Result.RebateDeducted, 1e-9)
	require.InDelta(t, 8.0, *outcomes[1].Result.NewBalance, 1e-9)
	require.False(t, outcomes[1].Result.BalanceOverdrafted)

	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReleaseAffiliateRebateHoldItemsTx_ExpiryAwareSQL(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	items := []rebateGrantHoldItem{
		{GrantID: 101, Amount: "2.00000000"},
		{GrantID: 102, Amount: "3.00000000"},
	}

	// LIFO release of $4.00: releases $3.00 to grant #102 first, then $1.00 to grant #101
	// SQL checks CASE WHEN expires_at > NOW() THEN remaining_amount + $1 ELSE remaining_amount END
	mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = CASE WHEN expires_at > NOW\(\)`).
		WithArgs(decimal.RequireFromString("3"), int64(102)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = CASE WHEN expires_at > NOW\(\)`).
		WithArgs(decimal.RequireFromString("1"), int64(101)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	require.NoError(t, releaseAffiliateRebateHoldItemsTx(ctx, tx, items, decimal.RequireFromString("4.0")))
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAffiliateRepo_BindInviterRejectsCrossSubsite(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	drv := entsql.OpenDB(dialect.Postgres, db)
	entClient := dbent.NewClient(dbent.Driver(drv))
	repo := NewAffiliateRepository(entClient, db)

	mock.ExpectBegin()
	mock.ExpectQuery(`(?s)SELECT \(u1\.subsite_id IS NOT DISTINCT FROM u2\.subsite_id\)`).
		WithArgs(int64(200), int64(100)).
		WillReturnRows(sqlmock.NewRows([]string{"same"}).AddRow(false))
	mock.ExpectRollback()

	bound, err := repo.BindInviter(ctx, 200, 100)
	require.False(t, bound)
	require.ErrorIs(t, err, service.ErrAffiliateCodeInvalid)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAffiliateRepo_CountAndFilterQualifiedInvitees_UppercasePaymentOrderStatus(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	drv := entsql.OpenDB(dialect.Postgres, db)
	entClient := dbent.NewClient(dbent.Driver(drv))
	repo := NewAffiliateRepository(entClient, db)
	grantRepo, ok := repo.(service.AffiliateGrantRepository)
	require.True(t, ok)

	// Verify CountQualifiedInvitees SQL matches uppercase COMPLETED / PAID / PARTIALLY_REFUNDED and net positive amount - refund_amount
	mock.ExpectQuery(`(?s)FROM user_affiliates ua.*FROM payment_orders po.*po\.status IN \('COMPLETED', 'PAID', 'PARTIALLY_REFUNDED'.*\(po\.amount - COALESCE\(po\.refund_amount, 0\)\) > 0`).
		WithArgs(int64(10), int64(25)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(6)))

	cnt, err := grantRepo.CountQualifiedInvitees(ctx, 10, "paid", 25)
	require.NoError(t, err)
	require.Equal(t, 6, cnt)

	// Verify FilterQualifiedInviteeIDs SQL also matches uppercase payment_orders.status
	mock.ExpectQuery(`(?s)SELECT ua\.user_id.*FROM payment_orders po.*po\.status IN \('COMPLETED', 'PAID', 'PARTIALLY_REFUNDED'.*\(po\.amount - COALESCE\(po\.refund_amount, 0\)\) > 0`).
		WithArgs(int64(10)).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(int64(21)).AddRow(int64(25)))

	qualified, err := grantRepo.FilterQualifiedInviteeIDs(ctx, 10, "paid")
	require.NoError(t, err)
	require.Equal(t, map[int64]bool{21: true, 25: true}, qualified)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRebateDeductUsageBillingWallet_LocksUsersBeforeGrants(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	// Strict sqlmock ordering guarantees users FOR NO KEY UPDATE executes BEFORE user_affiliate_rebate_grants FOR UPDATE.
	mock.ExpectQuery(lockUserBalanceForBillingSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(5.0))
	mock.ExpectQuery(`(?s)SELECT id, remaining_amount\s+FROM user_affiliate_rebate_grants.*ORDER BY expires_at ASC, id ASC\s+FOR UPDATE`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "remaining_amount"}).AddRow(int64(7), "3.00000000"))
	mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1`).
		WithArgs(decimal.RequireFromString("2"), "active", int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	newBal, rebateDeducted, sufficient, err := deductUsageBillingWallet(ctx, tx, 42, 2.0)
	require.NoError(t, err)
	require.True(t, sufficient)
	require.InDelta(t, 5.0, newBal, 1e-9)
	require.InDelta(t, 2.0, rebateDeducted, 1e-9)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAffiliateClawBackRebateGrantsTx_SingleAscendingLockAndPriorityOrder(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	drv := entsql.OpenDB(dialect.Postgres, db)
	entClient := dbent.NewClient(dbent.Driver(drv))

	baseTime := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)

	// One single ascending lock query matching consumption order + expires_at > NOW().
	mock.ExpectQuery(`(?s)SELECT id, ledger_id, source_user_id, remaining_amount, expires_at\s+FROM user_affiliate_rebate_grants\s+WHERE user_id = \$1\s+AND status = 'active'\s+AND source_type <> 'first_recharge_bonus'\s+AND remaining_amount > 0\s+AND expires_at > NOW\(\)\s+ORDER BY expires_at ASC, id ASC\s+FOR UPDATE`).
		WithArgs(int64(10)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "ledger_id", "source_user_id", "remaining_amount", "expires_at"}).
			AddRow(int64(10), sql.NullInt64{}, sql.NullInt64{Int64: 999, Valid: true}, decimal.RequireFromString("3"), baseTime.Add(10*24*time.Hour)).
			AddRow(int64(20), sql.NullInt64{}, sql.NullInt64{Int64: 200, Valid: true}, decimal.RequireFromString("2"), baseTime.Add(20*24*time.Hour)).
			AddRow(int64(30), sql.NullInt64{Int64: 501, Valid: true}, sql.NullInt64{Int64: 200, Valid: true}, decimal.RequireFromString("1.5"), baseTime.Add(30*24*time.Hour)).
			AddRow(int64(40), sql.NullInt64{}, sql.NullInt64{Int64: 888, Valid: true}, decimal.RequireFromString("4"), baseTime.Add(40*24*time.Hour)))

	// Reversal ledger insert for ledger 501, amount 6.0
	mock.ExpectQuery(`(?s)INSERT INTO user_affiliate_ledger`).
		WithArgs(int64(501), 6.0, nil).
		WillReturnRows(sqlmock.NewRows([]string{"frozen"}).AddRow(false))

	// In-memory priority clawback: #30 (same ledger, 1.5) -> #20 (same invitee, 2.0) -> #40 (latest expiry, 2.5).
	// #10 (earlier expiry) is untouched; updates iterate candidates in ascending lock order (#20, #30, #40).
	updateGrantRe := `(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1,\s+reversed_amount\s+= reversed_amount \+ \$1`
	mock.ExpectExec(updateGrantRe).
		WithArgs(decimal.RequireFromString("2"), int64(20)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(updateGrantRe).
		WithArgs(decimal.RequireFromString("1.5"), int64(30)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(updateGrantRe).
		WithArgs(decimal.RequireFromString("2.5"), int64(40)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`(?s)UPDATE user_affiliates\s+SET aff_debt_amount = aff_debt_amount \+ \$1`).
		WithArgs(decimal.Zero, decimal.RequireFromString("6"), int64(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	totalReversed, totalDebt, err := clawBackRebateGrantsTx(ctx, entClient, 10, 200, []service.AffiliateReversal{
		{LedgerID: 501, Amount: 6.0},
	})
	require.NoError(t, err)
	require.True(t, totalReversed.Equal(decimal.RequireFromString("6")))
	require.True(t, totalDebt.IsZero())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRebateFullCoverSkipsAutoCredit_SingleAndStagedBatch(t *testing.T) {
	t.Run("single applyUsageBillingEffects skips advanceAutoCreditAfterDebit on 100% rebate cover", func(t *testing.T) {
		ctx := context.Background()
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		mock.ExpectBegin()
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)

		mock.ExpectQuery(lockUserBalanceForBillingSQL).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(1.0))
		mock.ExpectQuery(selectRebateGrantsSQL).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "remaining_amount"}).AddRow(int64(11), "5.00000000"))
		mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1`).
			WithArgs(decimal.RequireFromString("2.5"), "active", int64(11)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		// No auto_credit queries expected!
		mock.ExpectCommit()

		result := &service.UsageBillingApplyResult{Applied: true}
		err = (&usageBillingRepository{}).applyUsageBillingEffects(ctx, tx, &service.UsageBillingCommand{
			UserID:      42,
			BalanceCost: 2.5,
		}, result)
		require.NoError(t, err)
		require.InDelta(t, 2.5, result.RebateDeducted, 1e-9)
		require.InDelta(t, 1.0, *result.NewBalance, 1e-9)
		require.NoError(t, tx.Commit())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("staged batch applyStagedBatchEffects skips advanceAutoCreditAfterDebit on 100% rebate cover", func(t *testing.T) {
		ctx := context.Background()
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		mock.ExpectBegin()
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)

		mock.ExpectQuery(lockUserBalanceForBillingSQL).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow("1.00000000"))
		mock.ExpectQuery(selectRebateGrantsSQL).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "remaining_amount"}).AddRow(int64(21), "5.00000000"))
		mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1`).
			WithArgs(decimal.RequireFromString("5"), "exhausted", int64(21)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		// No users balance UPDATE and no auto_credit queries expected!
		mock.ExpectCommit()

		cmds := []*service.UsageBillingCommand{
			{UserID: 42, BalanceCost: 2.0},
			{UserID: 42, BalanceCost: 3.0},
		}
		applied := []bool{true, true}
		outcomes := []service.UsageBillingBatchOutcome{
			{Result: &service.UsageBillingApplyResult{Applied: true}},
			{Result: &service.UsageBillingApplyResult{Applied: true}},
		}
		require.NoError(t, (&usageBillingRepository{}).applyStagedBatchEffects(ctx, tx, 42, cmds, applied, outcomes))
		require.InDelta(t, 2.0, outcomes[0].Result.RebateDeducted, 1e-9)
		require.InDelta(t, 3.0, outcomes[1].Result.RebateDeducted, 1e-9)
		require.NoError(t, tx.Commit())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("staged batch applyStagedBatchEffects triggers advanceAutoCreditAfterDebit when cash is debited", func(t *testing.T) {
		ctx := context.Background()
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		mock.ExpectBegin()
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)

		mock.ExpectQuery(lockUserBalanceForBillingSQL).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow("10.00000000"))
		mock.ExpectQuery(selectRebateGrantsSQL).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "remaining_amount"}).AddRow(int64(21), "5.00000000"))
		mock.ExpectExec(`(?s)UPDATE user_affiliate_rebate_grants\s+SET remaining_amount = remaining_amount - \$1`).
			WithArgs(decimal.RequireFromString("5"), "exhausted", int64(21)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`(?s)UPDATE users\s+SET balance = balance - \$1`).
			WithArgs(decimal.RequireFromString("2"), int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow("8.00000000"))
		expectNoAutoCreditConfig(mock)
		mock.ExpectCommit()

		cmds := []*service.UsageBillingCommand{
			{UserID: 42, BalanceCost: 3.0},
			{UserID: 42, BalanceCost: 4.0},
		}
		applied := []bool{true, true}
		outcomes := []service.UsageBillingBatchOutcome{
			{Result: &service.UsageBillingApplyResult{Applied: true}},
			{Result: &service.UsageBillingApplyResult{Applied: true}},
		}
		require.NoError(t, (&usageBillingRepository{}).applyStagedBatchEffects(ctx, tx, 42, cmds, applied, outcomes))
		require.NoError(t, tx.Commit())
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestVideoPrechargeCapture_FullRebateSkipsAutoCredit(t *testing.T) {
	makePrecharge := func(taskID string) *service.VideoPrecharge {
		cmd := service.UsageBillingCommand{
			RequestID:   service.StableGrokVideoBillingRequestID(taskID),
			UserID:      42,
			APIKeyID:    7,
			AccountID:   9,
			BalanceCost: 2.0,
		}
		cmd.Normalize()
		return &service.VideoPrecharge{
			Task:   service.VideoTask{ID: taskID, TaskID: taskID, UserID: 42, APIKeyID: 7, AccountID: 9},
			Amount: 2.0,
			State:  "capture",
			Event: service.UsageBillingEvent{
				Version: 1,
				Command: cmd,
				Usage: service.UsageLog{
					RequestID:  cmd.RequestID,
					UserID:     42,
					APIKeyID:   7,
					AccountID:  9,
					ActualCost: 2.0,
					VideoCount: 1,
					Model:      "sora-2",
					CreatedAt:  time.Now(),
				},
			},
		}
	}

	t.Run("100% rebate capture skips advanceAutoCreditAfterDebit", func(t *testing.T) {
		ctx := context.Background()
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		v := makePrecharge("vid_full_rebate")
		mock.ExpectBegin()
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)

		// 1. claimUsageBillingKey (event dedup)
		mock.ExpectQuery(`INSERT INTO usage_billing_dedup`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		mock.ExpectQuery(`SELECT request_fingerprint.*FROM usage_billing_dedup_archive`).WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}))
		// 2. videoMoney capture dedup + owned hold (100% rebate)
		mock.ExpectQuery(`INSERT INTO usage_billing_dedup`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
		mock.ExpectQuery(`SELECT request_fingerprint.*FROM usage_billing_dedup_archive`).WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}))
		mock.ExpectQuery(`SELECT id, balance, COALESCE\(frozen_balance, 0\) FROM users WHERE id=\$1 AND deleted_at IS NULL FOR NO KEY UPDATE`).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "balance", "frozen_balance"}).AddRow(int64(42), 1.0, 0.0))
		mock.ExpectQuery(`SELECT user_id,hold_amount,state,rebate_hold_detail FROM batch_image_money_holds`).
			WithArgs("video:vid_full_rebate", int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "hold_amount", "state", "rebate_hold_detail"}).
				AddRow(int64(42), 2.0, "held", []byte(`[{"grant_id":101,"amount":"2.00000000"}]`)))
		// hold exists, not released
		mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup\s+WHERE request_id = \$1 AND api_key_id = \$2`).
			WillReturnRows(sqlmock.NewRows([]string{"?column?"}).AddRow(1))
		mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup\s+WHERE request_id = \$1 AND api_key_id = \$2`).
			WillReturnError(sql.ErrNoRows)
		mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup_archive\s+WHERE request_id = \$1 AND api_key_id = \$2`).
			WillReturnError(sql.ErrNoRows)
		mock.ExpectExec(`UPDATE batch_image_money_holds SET state='captured'`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		// 3. NO auto_credit queries expected! Directly inserts usage_logs.
		mock.ExpectQuery(`INSERT INTO usage_logs`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(int64(1), time.Now()))
		mock.ExpectCommit()

		require.NoError(t, captureVideo(ctx, tx, v))
		require.InDelta(t, 2.0, v.Event.Usage.RebateCost, 1e-9)
		require.NoError(t, tx.Commit())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("cash capture still triggers advanceAutoCreditAfterDebit", func(t *testing.T) {
		ctx := context.Background()
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		v := makePrecharge("vid_cash_only")
		mock.ExpectBegin()
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)

		mock.ExpectQuery(`INSERT INTO usage_billing_dedup`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		mock.ExpectQuery(`SELECT request_fingerprint.*FROM usage_billing_dedup_archive`).WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}))
		mock.ExpectQuery(`INSERT INTO usage_billing_dedup`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
		mock.ExpectQuery(`SELECT request_fingerprint.*FROM usage_billing_dedup_archive`).WillReturnRows(sqlmock.NewRows([]string{"request_fingerprint"}))
		mock.ExpectQuery(`SELECT id, balance, COALESCE\(frozen_balance, 0\) FROM users WHERE id=\$1 AND deleted_at IS NULL FOR NO KEY UPDATE`).
			WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "balance", "frozen_balance"}).AddRow(int64(42), 8.0, 2.0))
		mock.ExpectQuery(`SELECT user_id,hold_amount,state,rebate_hold_detail FROM batch_image_money_holds`).
			WithArgs("video:vid_cash_only", int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "hold_amount", "state", "rebate_hold_detail"}).
				AddRow(int64(42), 2.0, "held", nil))
		// captureUsageBillingBatchImageBalance verifies hold exists and release did not happen
		mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup\s+WHERE request_id = \$1 AND api_key_id = \$2`).
			WillReturnRows(sqlmock.NewRows([]string{"?column?"}).AddRow(1))
		mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup\s+WHERE request_id = \$1 AND api_key_id = \$2`).
			WillReturnError(sql.ErrNoRows)
		mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup_archive\s+WHERE request_id = \$1 AND api_key_id = \$2`).
			WillReturnError(sql.ErrNoRows)
		mock.ExpectQuery(captureBatchImageHoldSQL).
			WithArgs(2.0, 2.0, int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"balance", "frozen_balance"}).AddRow(8.0, 0.0))
		mock.ExpectExec(`UPDATE batch_image_money_holds SET state=\$3,actual_amount=\$4`).
			WithArgs("video:vid_cash_only", int64(7), "captured", 2.0).
			WillReturnResult(sqlmock.NewResult(0, 1))
		// Cash was debited -> advanceAutoCreditAfterDebit MUST run!
		expectNoAutoCreditConfig(mock)
		mock.ExpectQuery(`INSERT INTO usage_logs`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(int64(2), time.Now()))
		mock.ExpectCommit()

		require.NoError(t, captureVideo(ctx, tx, v))
		require.InDelta(t, 0.0, v.Event.Usage.RebateCost, 1e-9)
		require.NoError(t, tx.Commit())
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

