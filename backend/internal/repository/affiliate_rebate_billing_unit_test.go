//go:build unit

package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
)

func TestDeductUsageBillingWallet_FIFORebateGrantsFullCover(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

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

	// Cash balance read (untouched at $0.00!)
	mock.ExpectQuery(`SELECT balance FROM users WHERE id = \$1 AND deleted_at IS NULL`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(0.0))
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

