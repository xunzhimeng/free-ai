package repository

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

const affiliateRebateBatchesDefaultLimit = 50

func normalizeRebateGrantSourceType(raw string, sourceOrderID *int64) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "recharge", "redeem", "admin", "legacy_migration", service.RebateGrantSourceFirstRechargeBonus:
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		if sourceOrderID != nil && *sourceOrderID > 0 {
			return "recharge"
		}
		return "recharge"
	}
}

func deriveAffiliateRatePercent(amount, baseAmount float64) float64 {
	if amount <= 0 || baseAmount <= 0 {
		return 0
	}
	r, _ := decimal.NewFromFloat(amount).Div(decimal.NewFromFloat(baseAmount)).Mul(decimal.NewFromInt(100)).Round(2).Float64()
	if r < 0 {
		return 0
	}
	if r > 100 {
		return 100
	}
	return r
}

func (r *affiliateRepository) AccrueRebateGrant(ctx context.Context, params service.AffiliateGrantAccrualParams) (bool, error) {
	amountDec := decimal.NewFromFloat(params.Amount).Round(service.UsageBillingMonetaryScale)
	if params.InviterID <= 0 || !amountDec.IsPositive() {
		return false, nil
	}

	validityDays := service.ClampAffiliateRebateValidityDays(params.ValidityDays)
	sourceType := normalizeRebateGrantSourceType(params.SourceType, params.SourceOrderID)
	rateDec := decimal.NewFromFloat(params.RatePercent).Round(2)
	if rateDec.IsNegative() {
		rateDec = decimal.Zero
	}
	baseDec := decimal.Zero
	if params.BaseAmount > 0 {
		baseDec = decimal.NewFromFloat(params.BaseAmount).Round(service.UsageBillingMonetaryScale)
	}

	var applied bool
	err := r.withTx(ctx, func(txCtx context.Context, txClient *dbent.Client) error {
		rows, err := txClient.QueryContext(txCtx, `
			SELECT aff_debt_amount
			FROM user_affiliates
			WHERE user_id = $1
			FOR UPDATE
		`, params.InviterID)
		if err != nil {
			return fmt.Errorf("lock inviter affiliate profile: %w", err)
		}
		if !rows.Next() {
			_ = rows.Close()
			if rErr := rows.Err(); rErr != nil {
				return rErr
			}
			applied = false
			return nil
		}
		var debtDec decimal.Decimal
		if err := rows.Scan(&debtDec); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}

		debtOffset := decimal.Zero
		if debtDec.IsPositive() {
			if debtDec.GreaterThan(amountDec) {
				debtOffset = amountDec
			} else {
				debtOffset = debtDec
			}
		}
		netGrant := amountDec.Sub(debtOffset)

		if _, err := txClient.ExecContext(txCtx, `
			UPDATE user_affiliates
			SET aff_debt_amount = GREATEST(aff_debt_amount - $1, 0),
			    aff_history_quota = aff_history_quota + $2,
			    updated_at = NOW()
			WHERE user_id = $3
		`, debtOffset, amountDec, params.InviterID); err != nil {
			return fmt.Errorf("update inviter affiliate totals: %w", err)
		}

		var ledgerQuery string
		var ledgerArgs []any
		var inviteeArg any
		if params.InviteeUserID > 0 {
			inviteeArg = params.InviteeUserID
		}
		if params.FreezeHours > 0 {
			ledgerQuery = `
				INSERT INTO user_affiliate_ledger (
					user_id, action, amount, source_user_id, source_order_id, frozen_until, base_amount, created_at, updated_at
				) VALUES (
					$1, 'accrue', $2, $3, $4, NOW() + make_interval(hours => $5), $6, NOW(), NOW()
				)
				RETURNING id, frozen_until
			`
			ledgerArgs = []any{
				params.InviterID,
				amountDec,
				inviteeArg,
				nullableInt64Arg(params.SourceOrderID),
				params.FreezeHours,
				affiliateBaseAmountArg(params.BaseAmount),
			}
		} else {
			ledgerQuery = `
				INSERT INTO user_affiliate_ledger (
					user_id, action, amount, source_user_id, source_order_id, base_amount, created_at, updated_at
				) VALUES (
					$1, 'accrue', $2, $3, $4, $5, NOW(), NOW()
				)
				RETURNING id, frozen_until
			`
			ledgerArgs = []any{
				params.InviterID,
				amountDec,
				inviteeArg,
				nullableInt64Arg(params.SourceOrderID),
				affiliateBaseAmountArg(params.BaseAmount),
			}
		}

		ledgerRows, err := txClient.QueryContext(txCtx, ledgerQuery, ledgerArgs...)
		if err != nil {
			return fmt.Errorf("insert affiliate accrue ledger: %w", err)
		}
		if !ledgerRows.Next() {
			_ = ledgerRows.Close()
			if rErr := ledgerRows.Err(); rErr != nil {
				return rErr
			}
			return fmt.Errorf("insert affiliate accrue ledger returned no id")
		}
		var ledgerID int64
		var frozenUntil sql.NullTime
		if err := ledgerRows.Scan(&ledgerID, &frozenUntil); err != nil {
			_ = ledgerRows.Close()
			return err
		}
		if err := ledgerRows.Close(); err != nil {
			return err
		}

		if netGrant.IsPositive() {
			var frozenArg any
			if frozenUntil.Valid {
				frozenArg = frozenUntil.Time
			}
			if _, err := txClient.ExecContext(txCtx, `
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
					frozen_until,
					expires_at,
					status,
					created_at,
					updated_at
				) VALUES (
					$1, $2, $3, $4, $5,
					$6, $7, $8, $8,
					$9,
					COALESCE($9::timestamptz, NOW()) + make_interval(days => $10),
					'active',
					NOW(),
					NOW()
				)
			`,
				params.InviterID,
				ledgerID,
				inviteeArg,
				nullableInt64Arg(params.SourceOrderID),
				sourceType,
				rateDec,
				baseDec,
				netGrant,
				frozenArg,
				validityDays,
			); err != nil {
				return fmt.Errorf("insert affiliate rebate grant: %w", err)
			}
		}

		applied = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return applied, nil
}

type clawBackGrantCandidate struct {
	id           int64
	ledgerID     sql.NullInt64
	sourceUserID sql.NullInt64
	remaining    decimal.Decimal
	expiresAt    time.Time
	deducted     decimal.Decimal
}

// clawBackRebateGrantsTx 在退款扣回时按“原入账批次 -> 同被邀请人未过期批次 -> 其他未过期有效批次（最晚到期优先）-> 待冲抵欠额 aff_debt_amount”顺序回收，
// 绝不触碰邀请人现金余额 users.balance。
// 为避免与消费路径（ORDER BY expires_at ASC, id ASC FOR UPDATE）产生 AB-BA 死锁，
// 事务内先以统一升序一次性锁定所有未过期候选批次，再在内存中按优先级扣回并写回。
func clawBackRebateGrantsTx(
	ctx context.Context,
	client affiliateQueryExecer,
	inviterID, inviteeUserID int64,
	reversals []service.AffiliateReversal,
) (decimal.Decimal, decimal.Decimal, error) {
	type positiveReversal struct {
		item   service.AffiliateReversal
		amount decimal.Decimal
	}
	positive := make([]positiveReversal, 0, len(reversals))
	for _, item := range reversals {
		itemDec := decimal.NewFromFloat(item.Amount).Round(service.UsageBillingMonetaryScale)
		if !itemDec.IsPositive() {
			continue
		}
		positive = append(positive, positiveReversal{item: item, amount: itemDec})
	}
	if len(positive) == 0 {
		return decimal.Zero, decimal.Zero, nil
	}

	// 一次性按与消费路径一致的 (expires_at ASC, id ASC) 顺序加锁所有未过期、非首充有效批次
	rows, err := client.QueryContext(ctx, `
		SELECT id, ledger_id, source_user_id, remaining_amount, expires_at
		FROM user_affiliate_rebate_grants
		WHERE user_id = $1
		  AND status = 'active'
		  AND source_type <> 'first_recharge_bonus'
		  AND remaining_amount > 0
		  AND expires_at > NOW()
		ORDER BY expires_at ASC, id ASC
		FOR UPDATE
	`, inviterID)
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	var candidates []clawBackGrantCandidate
	for rows.Next() {
		var g clawBackGrantCandidate
		if err := rows.Scan(&g.id, &g.ledgerID, &g.sourceUserID, &g.remaining, &g.expiresAt); err != nil {
			_ = rows.Close()
			return decimal.Zero, decimal.Zero, err
		}
		if g.remaining.IsPositive() {
			candidates = append(candidates, g)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return decimal.Zero, decimal.Zero, err
	}
	if err := rows.Close(); err != nil {
		return decimal.Zero, decimal.Zero, err
	}

	totalReversed := decimal.Zero
	totalDebtAdded := decimal.Zero
	orderIdx := make([]int, len(candidates))

	for _, rev := range positive {
		if _, err := insertAffiliateReversal(ctx, client, rev.item); err != nil {
			return decimal.Zero, decimal.Zero, err
		}
		totalReversed = totalReversed.Add(rev.amount)
		shortfall := rev.amount

		for i := range candidates {
			orderIdx[i] = i
		}
		priorityOf := func(c *clawBackGrantCandidate) int {
			if c.ledgerID.Valid && c.ledgerID.Int64 == rev.item.LedgerID {
				return 0
			}
			if inviteeUserID > 0 && c.sourceUserID.Valid && c.sourceUserID.Int64 == inviteeUserID {
				return 1
			}
			return 2
		}
		sort.SliceStable(orderIdx, func(i, j int) bool {
			ci, cj := &candidates[orderIdx[i]], &candidates[orderIdx[j]]
			pi, pj := priorityOf(ci), priorityOf(cj)
			if pi != pj {
				return pi < pj
			}
			if !ci.expiresAt.Equal(cj.expiresAt) {
				return ci.expiresAt.After(cj.expiresAt)
			}
			return ci.id > cj.id
		})

		for _, idx := range orderIdx {
			if !shortfall.IsPositive() {
				break
			}
			c := &candidates[idx]
			if !c.remaining.IsPositive() {
				continue
			}
			take := c.remaining
			if take.GreaterThan(shortfall) {
				take = shortfall
			}
			c.remaining = c.remaining.Sub(take)
			c.deducted = c.deducted.Add(take)
			shortfall = shortfall.Sub(take)
		}

		// 已全部消费完毕无法扣回的差额记入 aff_debt_amount，由未来新增返现自动冲抵
		if shortfall.IsPositive() {
			totalDebtAdded = totalDebtAdded.Add(shortfall)
		}
	}

	for i := range candidates {
		c := &candidates[i]
		if !c.deducted.IsPositive() {
			continue
		}
		if _, err := client.ExecContext(ctx, `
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
		`, c.deducted, c.id); err != nil {
			return decimal.Zero, decimal.Zero, err
		}
	}

	if totalReversed.IsPositive() {
		if _, err := client.ExecContext(ctx, `
			UPDATE user_affiliates
			SET aff_debt_amount = aff_debt_amount + $1,
			    aff_history_quota = GREATEST(aff_history_quota - $2, 0),
			    updated_at = NOW()
			WHERE user_id = $3
		`, totalDebtAdded, totalReversed, inviterID); err != nil {
			return decimal.Zero, decimal.Zero, fmt.Errorf("update affiliate debt after reversal: %w", err)
		}
	}
	return totalReversed, totalDebtAdded, nil
}

func (r *affiliateRepository) CountQualifiedInvitees(ctx context.Context, inviterID int64, qualification string, includePaidInviteeID int64) (int, error) {
	if inviterID <= 0 {
		return 0, nil
	}
	client := clientFromContext(ctx, r.client)
	mode := service.NormalizeAffiliateTierQualification(qualification)
	if mode == service.AffiliateTierQualificationRegistered {
		count, err := scanInt64(ctx, client, `
			SELECT COUNT(*)
			FROM user_affiliates ua
			JOIN users u ON u.id = ua.user_id AND u.deleted_at IS NULL
			WHERE ua.inviter_id = $1
		`, inviterID)
		return int(count), err
	}

	count, err := scanInt64(ctx, client, `
		SELECT COUNT(*)
		FROM user_affiliates ua
		JOIN users u ON u.id = ua.user_id AND u.deleted_at IS NULL
		WHERE ua.inviter_id = $1
		  AND (
		      ($2::bigint > 0 AND ua.user_id = $2::bigint)
		      OR EXISTS (
		          SELECT 1
		          FROM payment_orders po
		          WHERE po.user_id = ua.user_id
		            AND po.status IN ('COMPLETED', 'PAID', 'PARTIALLY_REFUNDED', 'completed', 'paid', 'partially_refunded')
		            AND (po.amount - COALESCE(po.refund_amount, 0)) > 0
		      )
		      OR (
		          SELECT COALESCE(SUM(ual.amount), 0)
		          FROM user_affiliate_ledger ual
		          WHERE ual.user_id = $1
		            AND ual.source_user_id = ua.user_id
		            AND ual.action IN ('accrue', 'reverse')
		      ) > 0
		  )
	`, inviterID, includePaidInviteeID)
	return int(count), err
}

func (r *affiliateRepository) FilterQualifiedInviteeIDs(ctx context.Context, inviterID int64, qualification string) (map[int64]bool, error) {
	result := make(map[int64]bool)
	if inviterID <= 0 {
		return result, nil
	}
	client := clientFromContext(ctx, r.client)
	mode := service.NormalizeAffiliateTierQualification(qualification)
	var query string
	if mode == service.AffiliateTierQualificationRegistered {
		query = `
			SELECT ua.user_id
			FROM user_affiliates ua
			JOIN users u ON u.id = ua.user_id AND u.deleted_at IS NULL
			WHERE ua.inviter_id = $1
		`
	} else {
		query = `
			SELECT ua.user_id
			FROM user_affiliates ua
			JOIN users u ON u.id = ua.user_id AND u.deleted_at IS NULL
			WHERE ua.inviter_id = $1
			  AND (
			      EXISTS (
			          SELECT 1
			          FROM payment_orders po
			          WHERE po.user_id = ua.user_id
			            AND po.status IN ('COMPLETED', 'PAID', 'PARTIALLY_REFUNDED', 'completed', 'paid', 'partially_refunded')
			            AND (po.amount - COALESCE(po.refund_amount, 0)) > 0
			      )
			      OR (
			          SELECT COALESCE(SUM(ual.amount), 0)
			          FROM user_affiliate_ledger ual
			          WHERE ual.user_id = $1
			            AND ual.source_user_id = ua.user_id
			            AND ual.action IN ('accrue', 'reverse')
			      ) > 0
			  )
		`
	}
	rows, err := client.QueryContext(ctx, query, inviterID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		result[uid] = true
	}
	return result, rows.Err()
}

func (r *affiliateRepository) GetSpendableRebateSummary(ctx context.Context, userID int64) (float64, *time.Time, error) {
	if userID <= 0 {
		return 0, nil, nil
	}
	client := clientFromContext(ctx, r.client)
	rows, err := client.QueryContext(ctx, `
		SELECT COALESCE(SUM(remaining_amount), 0)::double precision,
		       MIN(expires_at)
		FROM user_affiliate_rebate_grants
		WHERE user_id = $1
		  AND status = 'active'
		  AND remaining_amount > 0
		  AND expires_at > NOW()
		  AND (frozen_until IS NULL OR frozen_until <= NOW())
	`, userID)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return 0, nil, rows.Err()
	}
	var spendable float64
	var nearest sql.NullTime
	if err := rows.Scan(&spendable, &nearest); err != nil {
		return 0, nil, err
	}
	var nearestPtr *time.Time
	if nearest.Valid && spendable > 0 {
		t := nearest.Time.UTC()
		nearestPtr = &t
	}
	return spendable, nearestPtr, rows.Err()
}

func (r *affiliateRepository) GetUserRebateWalletSummary(ctx context.Context, userID int64) (*service.AffiliateRebateWalletSummary, error) {
	if userID <= 0 {
		return nil, service.ErrUserNotFound
	}
	client := clientFromContext(ctx, r.client)
	rows, err := client.QueryContext(ctx, `
		WITH active_grants AS (
			SELECT remaining_amount,
			       source_type,
			       expires_at,
			       (frozen_until IS NOT NULL AND frozen_until > NOW()) AS is_frozen
			FROM user_affiliate_rebate_grants
			WHERE user_id = $1
			  AND status = 'active'
			  AND remaining_amount > 0
			  AND expires_at > NOW()
		),
		nearest_exp AS (
			SELECT MIN(expires_at) AS next_expire_at
			FROM active_grants
			WHERE NOT is_frozen
		),
		all_grants AS (
			SELECT COALESCE(SUM(used_amount), 0)::double precision AS used_total,
			       COALESCE(SUM(expired_amount + CASE WHEN status = 'active' AND expires_at <= NOW() THEN remaining_amount ELSE 0 END), 0)::double precision AS expired_total,
			       COALESCE(SUM(CASE WHEN source_type <> 'first_recharge_bonus' THEN GREATEST(initial_amount - reversed_amount, 0) ELSE 0 END), 0)::double precision AS grant_net_earned
			FROM user_affiliate_rebate_grants
			WHERE user_id = $1
		)
		SELECT u.balance::double precision,
		       COALESCE((SELECT SUM(remaining_amount)::double precision FROM active_grants WHERE NOT is_frozen), 0),
		       COALESCE((SELECT SUM(remaining_amount)::double precision FROM active_grants WHERE NOT is_frozen AND source_type <> 'first_recharge_bonus'), 0),
		       COALESCE((SELECT SUM(remaining_amount)::double precision FROM active_grants WHERE NOT is_frozen AND source_type = 'first_recharge_bonus'), 0),
		       COALESCE((SELECT SUM(remaining_amount)::double precision FROM active_grants WHERE is_frozen), 0),
		       COALESCE(ua.aff_debt_amount, 0)::double precision,
		       ag.used_total,
		       ag.expired_total,
		       GREATEST(COALESCE(ua.aff_history_quota, 0)::double precision, ag.grant_net_earned),
		       COALESCE((
		           SELECT SUM(g.remaining_amount)::double precision
		           FROM active_grants g, nearest_exp ne
		           WHERE NOT g.is_frozen
		             AND ne.next_expire_at IS NOT NULL
		             AND g.expires_at <= ne.next_expire_at + INTERVAL '1 second'
		       ), 0),
		       (SELECT next_expire_at FROM nearest_exp)
		FROM users u
		LEFT JOIN user_affiliates ua ON ua.user_id = u.id
		CROSS JOIN all_grants ag
		WHERE u.id = $1 AND u.deleted_at IS NULL
	`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if rErr := rows.Err(); rErr != nil {
			return nil, rErr
		}
		return nil, service.ErrUserNotFound
	}
	var out service.AffiliateRebateWalletSummary
	var nextExp sql.NullTime
	if err := rows.Scan(
		&out.CashBalance,
		&out.RebateBalance,
		&out.AffiliateBalance,
		&out.FirstRechargeBalance,
		&out.RebateFrozenBalance,
		&out.RebateDebtAmount,
		&out.RebateUsedTotal,
		&out.RebateExpiredTotal,
		&out.RebateHistoryTotal,
		&out.RebateNextExpireAmount,
		&nextExp,
	); err != nil {
		return nil, err
	}
	if nextExp.Valid && out.RebateNextExpireAmount > 0 {
		t := nextExp.Time.UTC()
		out.RebateNextExpireAt = &t
	}
	return &out, rows.Err()
}

func (r *affiliateRepository) ListUserRebateBatches(ctx context.Context, userID int64, limit int) ([]service.AffiliateRebateBatch, error) {
	if userID <= 0 {
		return []service.AffiliateRebateBatch{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = affiliateRebateBatchesDefaultLimit
	}
	client := clientFromContext(ctx, r.client)
	rows, err := client.QueryContext(ctx, `
		SELECT g.id,
		       g.source_type,
		       COALESCE(u.email, ''),
		       COALESCE(u.username, ''),
		       g.base_amount::double precision,
		       g.rate_percent::double precision,
		       g.initial_amount::double precision,
		       g.remaining_amount::double precision,
		       g.used_amount::double precision,
		       g.reversed_amount::double precision,
		       g.expired_amount::double precision,
		       g.frozen_until,
		       g.created_at,
		       g.expires_at,
		       g.status,
		       (g.status = 'active' AND g.expires_at <= NOW()) AS is_runtime_expired
		FROM user_affiliate_rebate_grants g
		LEFT JOIN users u ON u.id = g.source_user_id
		WHERE g.user_id = $1
		ORDER BY CASE WHEN g.status = 'active' AND g.remaining_amount > 0 AND g.expires_at > NOW() THEN 0 ELSE 1 END,
		         g.expires_at ASC,
		         g.id DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	batches := make([]service.AffiliateRebateBatch, 0)
	for rows.Next() {
		var b service.AffiliateRebateBatch
		var inviteeEmail, inviteeUsername string
		var frozenUntil sql.NullTime
		var runtimeExpired bool
		if err := rows.Scan(
			&b.ID,
			&b.SourceType,
			&inviteeEmail,
			&inviteeUsername,
			&b.BaseAmount,
			&b.RatePercent,
			&b.InitialAmount,
			&b.RemainingAmount,
			&b.UsedAmount,
			&b.ReversedAmount,
			&b.ExpiredAmount,
			&frozenUntil,
			&b.CreatedAt,
			&b.ExpiresAt,
			&b.Status,
			&runtimeExpired,
		); err != nil {
			return nil, err
		}
		b.CreatedAt = b.CreatedAt.UTC()
		b.ExpiresAt = b.ExpiresAt.UTC()
		if frozenUntil.Valid {
			t := frozenUntil.Time.UTC()
			b.FrozenUntil = &t
		}
		if runtimeExpired {
			b.ExpiredAmount += b.RemainingAmount
			b.RemainingAmount = 0
			b.Status = "expired"
		}
		if strings.TrimSpace(inviteeEmail) != "" {
			b.InviteeLabel = inviteeEmail
		} else {
			b.InviteeLabel = strings.TrimSpace(inviteeUsername)
		}
		batches = append(batches, b)
	}
	return batches, rows.Err()
}

// ExpireDueRebateGrants 批量将已到期的 active 返现批次标记为 expired 并写审计流水。
func (r *affiliateRepository) ExpireDueRebateGrants(ctx context.Context, now time.Time, limit int) ([]int64, int, error) {
	if limit <= 0 {
		limit = 200
	}
	var affectedUsers []int64
	var expiredCount int
	err := r.withTx(ctx, func(txCtx context.Context, txClient *dbent.Client) error {
		rows, err := txClient.QueryContext(txCtx, `
			WITH due AS (
				SELECT id, user_id, ledger_id, source_user_id, source_order_id, remaining_amount
				FROM user_affiliate_rebate_grants
				WHERE status = 'active'
				  AND remaining_amount > 0
				  AND expires_at <= $1
				ORDER BY expires_at ASC, id ASC
				LIMIT $2
				FOR UPDATE SKIP LOCKED
			),
			updated AS (
				UPDATE user_affiliate_rebate_grants g
				SET expired_amount   = g.expired_amount + due.remaining_amount,
				    remaining_amount = 0,
				    status           = 'expired',
				    updated_at       = NOW()
				FROM due
				WHERE g.id = due.id
				RETURNING due.user_id, due.ledger_id, due.source_user_id, due.source_order_id, due.remaining_amount
			),
			ledgers AS (
				INSERT INTO user_affiliate_ledger (
					user_id, action, amount, source_user_id, source_order_id, source_ledger_id, created_at, updated_at
				)
				SELECT user_id, 'expire', -(remaining_amount), source_user_id, source_order_id, ledger_id, NOW(), NOW()
				FROM updated
				WHERE ledger_id IS NOT NULL
			)
			SELECT user_id, COUNT(*)::integer
			FROM updated
			GROUP BY user_id
		`, now.UTC(), limit)
		if err != nil {
			return fmt.Errorf("expire due rebate grants: %w", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var uid int64
			var cnt int
			if err := rows.Scan(&uid, &cnt); err != nil {
				return err
			}
			affectedUsers = append(affectedUsers, uid)
			expiredCount += cnt
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, err
	}
	return affectedUsers, expiredCount, nil
}
