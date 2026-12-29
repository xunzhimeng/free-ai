package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

// rebateGrantHoldItem 记录预冻结（BatchImage / VideoPrecharge）占用的单个返现批次份额。
type rebateGrantHoldItem struct {
	GrantID int64  `json:"grant_id"`
	Amount  string `json:"amount"`
}

type lockedRebateGrant struct {
	id        int64
	remaining decimal.Decimal
}

const selectSpendableRebateGrantsForUpdateSQL = `
	SELECT id, remaining_amount
	FROM user_affiliate_rebate_grants
	WHERE user_id = $1
	  AND status = 'active'
	  AND remaining_amount > 0
	  AND expires_at > NOW()
	  AND (frozen_until IS NULL OR frozen_until <= NOW())
	ORDER BY expires_at ASC, id ASC
	FOR UPDATE
`

// consumeAffiliateRebateGrantsTx 按 expires_at ASC, id ASC (FIFO) 优先扣减用户有效邀请返现批次额度。
func consumeAffiliateRebateGrantsTx(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
	requested decimal.Decimal,
) (decimal.Decimal, []rebateGrantHoldItem, error) {
	if userID <= 0 || !requested.IsPositive() {
		return decimal.Zero, nil, nil
	}

	rows, err := tx.QueryContext(ctx, selectSpendableRebateGrantsForUpdateSQL, userID)
	if err != nil {
		return decimal.Zero, nil, err
	}
	var grants []lockedRebateGrant
	for rows.Next() {
		var g lockedRebateGrant
		if err := rows.Scan(&g.id, &g.remaining); err != nil {
			_ = rows.Close()
			return decimal.Zero, nil, err
		}
		if g.remaining.IsPositive() {
			grants = append(grants, g)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return decimal.Zero, nil, err
	}
	if err := rows.Close(); err != nil {
		return decimal.Zero, nil, err
	}
	if len(grants) == 0 {
		return decimal.Zero, nil, nil
	}

	consumed := decimal.Zero
	items := make([]rebateGrantHoldItem, 0, len(grants))
	for _, g := range grants {
		needed := requested.Sub(consumed)
		if !needed.IsPositive() {
			break
		}
		take := g.remaining
		if take.GreaterThan(needed) {
			take = needed
		}
		newRemaining := g.remaining.Sub(take)
		newStatus := "active"
		if !newRemaining.IsPositive() {
			newStatus = "exhausted"
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE user_affiliate_rebate_grants
			SET remaining_amount = remaining_amount - $1,
			    used_amount = used_amount + $1,
			    status = $2,
			    updated_at = NOW()
			WHERE id = $3
		`, take, newStatus, g.id); err != nil {
			return decimal.Zero, nil, err
		}
		consumed = consumed.Add(take)
		items = append(items, rebateGrantHoldItem{
			GrantID: g.id,
			Amount:  take.StringFixed(service.UsageBillingMonetaryScale),
		})
	}
	return consumed, items, nil
}

// releaseAffiliateRebateHoldItemsTx 退回预冻结占用的邀请返现批次额度（逆序 LIFO 优先退回较晚到期的批次）。
// 若退回时该批次已到期（expires_at <= NOW()），转入 expired_amount 而绝不复活为可用余额。
func releaseAffiliateRebateHoldItemsTx(
	ctx context.Context,
	tx *sql.Tx,
	items []rebateGrantHoldItem,
	releaseAmount decimal.Decimal,
) error {
	if len(items) == 0 || !releaseAmount.IsPositive() {
		return nil
	}
	toRelease := releaseAmount
	for i := len(items) - 1; i >= 0 && toRelease.IsPositive(); i-- {
		heldAmt, err := decimal.NewFromString(items[i].Amount)
		if err != nil {
			return fmt.Errorf("parse rebate hold item amount %q: %w", items[i].Amount, err)
		}
		if !heldAmt.IsPositive() {
			continue
		}
		refund := heldAmt
		if refund.GreaterThan(toRelease) {
			refund = toRelease
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE user_affiliate_rebate_grants
			SET remaining_amount = CASE WHEN expires_at > NOW() THEN remaining_amount + $1 ELSE remaining_amount END,
			    expired_amount   = CASE WHEN expires_at > NOW() THEN expired_amount   ELSE expired_amount + $1 END,
			    used_amount      = used_amount - $1,
			    status           = CASE
			                         WHEN expires_at > NOW() THEN 'active'
			                         WHEN remaining_amount > 0 THEN status
			                         ELSE 'expired'
			                       END,
			    updated_at       = NOW()
			WHERE id = $2 AND used_amount >= $1
		`, refund, items[i].GrantID)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return fmt.Errorf("rebate grant %d release invariant mismatch for amount %s", items[i].GrantID, refund.String())
		}
		toRelease = toRelease.Sub(refund)
	}
	return nil
}

func parseRebateGrantHoldDetail(raw []byte) ([]rebateGrantHoldItem, decimal.Decimal, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, decimal.Zero, nil
	}
	var items []rebateGrantHoldItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, decimal.Zero, fmt.Errorf("unmarshal rebate_hold_detail: %w", err)
	}
	total := decimal.Zero
	for _, item := range items {
		amt, err := decimal.NewFromString(item.Amount)
		if err != nil {
			return nil, decimal.Zero, fmt.Errorf("parse rebate_hold_detail amount: %w", err)
		}
		total = total.Add(amt)
	}
	return items, total, nil
}

// deductUsageBillingWallet 优先按 FIFO 扣减有效邀请返现批次，剩余不足部分再扣减 users.balance。
func deductUsageBillingWallet(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
	amount float64,
) (newBalance float64, rebateDeducted float64, sufficient bool, err error) {
	reqDec := usageBillingAmount(amount)
	if !reqDec.IsPositive() {
		var bal float64
		qErr := tx.QueryRowContext(ctx, `SELECT balance FROM users WHERE id = $1 AND deleted_at IS NULL`, userID).Scan(&bal)
		if errors.Is(qErr, sql.ErrNoRows) {
			return 0, 0, false, service.ErrUserNotFound
		}
		if qErr != nil {
			return 0, 0, false, qErr
		}
		return bal, 0, true, nil
	}

	// 先锁定 users 行再锁返现批次，与其余扣费/预冻结路径保持统一的全局加锁顺序
	// （users -> user_affiliate_rebate_grants），杜绝并发扣费下的 AB-BA 死锁。
	var currentBalance float64
	if qErr := tx.QueryRowContext(ctx, `SELECT balance FROM users WHERE id = $1 AND deleted_at IS NULL FOR NO KEY UPDATE`, userID).Scan(&currentBalance); qErr != nil {
		if errors.Is(qErr, sql.ErrNoRows) {
			return 0, 0, false, service.ErrUserNotFound
		}
		return 0, 0, false, qErr
	}

	rebateConsumed, _, err := consumeAffiliateRebateGrantsTx(ctx, tx, userID, reqDec)
	if err != nil {
		return 0, 0, false, err
	}
	cashDec := reqDec.Sub(rebateConsumed)
	if !cashDec.IsPositive() {
		return currentBalance, rebateConsumed.InexactFloat64(), true, nil
	}

	newBal, cashSufficient, err := deductUsageBillingBalance(ctx, tx, userID, cashDec.InexactFloat64())
	if err != nil {
		return 0, 0, false, err
	}
	return newBal, rebateConsumed.InexactFloat64(), cashSufficient, nil
}
