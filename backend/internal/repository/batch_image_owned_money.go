package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

// Lock order is dedup -> user -> owned hold -> rebate grants. All changes commit with the claim.
// A completed hold cannot spend another job's share of pooled frozen_balance.
func applyOwnedBatchImageMoney(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand, operation string,
	apply func(context.Context, *sql.Tx, *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error),
) (*service.BatchImageBalanceHoldResult, error) {
	wantID := map[string]string{"hold": service.BatchImageHoldRequestID(cmd.BatchID),
		"capture": service.BatchImageCaptureRequestID(cmd.BatchID), "release": service.BatchImageReleaseRequestID(cmd.BatchID)}[operation]
	if cmd.RequestID != wantID || cmd.BatchID == "" {
		return nil, service.ErrUsageBillingRequestConflict
	}
	var user int64
	var userBalance, userFrozen float64
	userLockSQL := "SELECT id, balance, COALESCE(frozen_balance, 0) FROM users WHERE id=$1 AND deleted_at IS NULL FOR NO KEY UPDATE"
	if operation == "hold" {
		// Hold may later update users.balance/frozen_balance (matching reserveUsageBillingBatchImageBalance's FOR UPDATE);
		// acquiring FOR UPDATE upfront avoids upgrading the users row lock while holding grant locks.
		userLockSQL = "SELECT id, balance, COALESCE(frozen_balance, 0) FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE"
	}
	if err := tx.QueryRowContext(ctx, userLockSQL, cmd.UserID).Scan(&user, &userBalance, &userFrozen); err != nil {
		return nil, err
	}
	var owner int64
	var hold float64
	var state string
	var rawRebateDetail []byte
	err := tx.QueryRowContext(ctx, "SELECT user_id,hold_amount,state,rebate_hold_detail FROM batch_image_money_holds WHERE batch_id=$1 AND api_key_id=$2 FOR UPDATE", cmd.BatchID, cmd.APIKeyID).Scan(&owner, &hold, &state, &rawRebateDetail)
	if errors.Is(err, sql.ErrNoRows) {
		if operation == "capture" && cmd.HoldAmount == 0 && cmd.ActualAmount == 0 {
			// Free jobs deliberately skip ReserveBatchImageBalance. Record a
			// zero-money terminal receipt without touching pooled frozen funds.
			_, err = tx.ExecContext(ctx, `INSERT INTO batch_image_money_holds(batch_id,api_key_id,user_id,hold_amount,actual_amount,state)
				VALUES($1,$2,$3,0,0,'captured')`, cmd.BatchID, cmd.APIKeyID, cmd.UserID)
			return &service.BatchImageBalanceHoldResult{}, err
		}
		if operation == "release" {
			claimed, err := batchImageHoldClaimExists(ctx, tx, service.BatchImageHoldRequestID(cmd.BatchID), cmd.APIKeyID)
			if err != nil {
				return nil, err
			}
			if !claimed {
				// Record a terminal released tombstone so a racing Submit that
				// arrives at ReserveBatchImageBalance later is rejected instead
				// of freezing funds whose release dedup key was already claimed.
				_, err = tx.ExecContext(ctx, `INSERT INTO batch_image_money_holds(batch_id,api_key_id,user_id,hold_amount,actual_amount,state)
					VALUES($1,$2,$3,0,0,'released')`, cmd.BatchID, cmd.APIKeyID, cmd.UserID)
				return &service.BatchImageBalanceHoldResult{}, err
			}
		}
		if operation != "hold" {
			return nil, service.ErrBatchImageLegacyMoneyPrecision
		}

		holdDec := usageBillingAmount(cmd.HoldAmount)
		rebateHeldDec, rebateItems, err := consumeAffiliateRebateGrantsTx(ctx, tx, cmd.UserID, holdDec)
		if err != nil {
			return nil, err
		}
		var rebateDetailArg any
		if len(rebateItems) > 0 {
			encoded, marshalErr := json.Marshal(rebateItems)
			if marshalErr != nil {
				return nil, marshalErr
			}
			rebateDetailArg = string(encoded)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO batch_image_money_holds(batch_id,api_key_id,user_id,hold_amount,state,rebate_hold_detail)
			VALUES($1,$2,$3,$4,'held',$5::jsonb)`, cmd.BatchID, cmd.APIKeyID, cmd.UserID, cmd.HoldAmount, rebateDetailArg); err != nil {
			return nil, err
		}

		cashHoldDec := holdDec.Sub(rebateHeldDec)
		if !cashHoldDec.IsPositive() {
			var pendingDec, leasedDec, remainingRebateDec decimal.Decimal
			if err := tx.QueryRowContext(ctx, `
				SELECT
					(SELECT COALESCE(SUM(amount_usd), 0) FROM billing_balance_pending WHERE user_id = $1),
					(SELECT COALESCE(SUM(reserved_amount), 0) FROM personal_transfer_leases WHERE user_id = $1),
					(SELECT COALESCE(SUM(remaining_amount), 0)
					 FROM user_affiliate_rebate_grants
					 WHERE user_id = $1
					   AND status = 'active'
					   AND remaining_amount > 0
					   AND expires_at > NOW()
					   AND (frozen_until IS NULL OR frozen_until <= NOW()))
			`, cmd.UserID).Scan(&pendingDec, &leasedDec, &remainingRebateDec); err != nil {
				return nil, err
			}
			userBalDec := decimal.NewFromFloat(userBalance)
			if userBalDec.LessThan(leasedDec) || userBalDec.Add(remainingRebateDec).LessThan(pendingDec.Add(leasedDec)) {
				return nil, service.ErrBatchImageInsufficientBalance
			}
			return &service.BatchImageBalanceHoldResult{
				NewBalance:     &userBalance,
				FrozenBalance:  &userFrozen,
				RebateDeducted: rebateHeldDec.InexactFloat64(),
			}, nil
		}
		cashCmd := *cmd
		cashCmd.HoldAmount = cashHoldDec.InexactFloat64()
		res, err := apply(ctx, tx, &cashCmd)
		if err != nil {
			return nil, err
		}
		if res != nil {
			res.RebateDeducted = rebateHeldDec.InexactFloat64()
		}
		return res, nil
	}
	if err != nil {
		return nil, err
	}
	if owner != cmd.UserID || hold != cmd.HoldAmount || state != "held" || operation == "hold" {
		return nil, service.ErrUsageBillingRequestConflict
	}

	rebateItems, rebateHeldDec, err := parseRebateGrantHoldDetail(rawRebateDetail)
	if err != nil {
		return nil, err
	}
	if len(rebateItems) == 0 {
		result, err := apply(ctx, tx, cmd)
		if err != nil {
			return nil, err
		}
		next := "captured"
		if operation == "release" {
			next = "released"
		}
		_, err = tx.ExecContext(ctx, `UPDATE batch_image_money_holds SET state=$3,actual_amount=$4 WHERE batch_id=$1 AND api_key_id=$2`, cmd.BatchID, cmd.APIKeyID, next, cmd.ActualAmount)
		return result, err
	}

	holdDec := usageBillingAmount(cmd.HoldAmount)
	cashHoldDec := holdDec.Sub(rebateHeldDec)
	var result *service.BatchImageBalanceHoldResult

	if operation == "release" {
		if cmd.BatchID != "" {
			captured, capErr := batchImageHoldClaimExists(ctx, tx, service.BatchImageCaptureRequestID(cmd.BatchID), cmd.APIKeyID)
			if capErr != nil {
				return nil, capErr
			}
			if captured {
				return nil, service.ErrUsageBillingRequestConflict
			}
		}
		if err := releaseAffiliateRebateHoldItemsTx(ctx, tx, rebateItems, rebateHeldDec); err != nil {
			return nil, err
		}
		if cashHoldDec.IsPositive() {
			cashCmd := *cmd
			cashCmd.HoldAmount = cashHoldDec.InexactFloat64()
			result, err = apply(ctx, tx, &cashCmd)
			if err != nil {
				return nil, err
			}
		} else {
			result = &service.BatchImageBalanceHoldResult{
				NewBalance:    &userBalance,
				FrozenBalance: &userFrozen,
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE batch_image_money_holds SET state='released',actual_amount=$3 WHERE batch_id=$1 AND api_key_id=$2`, cmd.BatchID, cmd.APIKeyID, cmd.ActualAmount)
		return result, err
	}

	// operation == "capture"
	if cmd.ActualAmount-cmd.HoldAmount > 0.00000001 {
		return nil, service.ErrBatchImageSettlementCostExceedsHold
	}
	if cmd.BatchID != "" {
		held, heldErr := batchImageHoldClaimExists(ctx, tx, service.BatchImageHoldRequestID(cmd.BatchID), cmd.APIKeyID)
		if heldErr != nil {
			return nil, heldErr
		}
		if !held {
			return nil, service.ErrUsageBillingRequestConflict
		}
		released, relErr := batchImageHoldClaimExists(ctx, tx, service.BatchImageReleaseRequestID(cmd.BatchID), cmd.APIKeyID)
		if relErr != nil {
			return nil, relErr
		}
		if released {
			return nil, service.ErrUsageBillingRequestConflict
		}
	}

	actualDec := usageBillingAmount(cmd.ActualAmount)
	rebateActualDec := actualDec
	if rebateActualDec.GreaterThan(rebateHeldDec) {
		rebateActualDec = rebateHeldDec
	}
	rebateRefundDec := rebateHeldDec.Sub(rebateActualDec)
	if rebateRefundDec.IsPositive() {
		if err := releaseAffiliateRebateHoldItemsTx(ctx, tx, rebateItems, rebateRefundDec); err != nil {
			return nil, err
		}
	}

	cashActualDec := actualDec.Sub(rebateActualDec)
	if cashActualDec.GreaterThan(cashHoldDec) {
		cashActualDec = cashHoldDec
	}
	if cashHoldDec.IsPositive() {
		cashCmd := *cmd
		cashCmd.HoldAmount = cashHoldDec.InexactFloat64()
		cashCmd.ActualAmount = cashActualDec.InexactFloat64()
		result, err = apply(ctx, tx, &cashCmd)
		if err != nil {
			return nil, err
		}
	} else {
		result = &service.BatchImageBalanceHoldResult{
			NewBalance:    &userBalance,
			FrozenBalance: &userFrozen,
		}
	}
	if result != nil {
		result.RebateDeducted = rebateActualDec.InexactFloat64()
	}
	_, err = tx.ExecContext(ctx, `UPDATE batch_image_money_holds SET state='captured',actual_amount=$3 WHERE batch_id=$1 AND api_key_id=$2`, cmd.BatchID, cmd.APIKeyID, cmd.ActualAmount)
	return result, err
}
