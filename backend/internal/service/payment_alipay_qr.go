package service

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	alipayQRDefaultTimeoutMin    = 10
	alipayQRSlotCooldownDuration = 15 * time.Minute
	alipayQRClockSkewAllowance   = 10 * time.Second
	alipayQRPostPaidReleaseDelay = 2 * time.Second
	alipayQRReserveSafetyGap     = alipayQRClockSkewAllowance + 5*time.Second
	alipayQRRecoveryLookback     = 3 * time.Hour
	alipayQRMaxOffsetCents       = 99
)

// AlipayQRPaymentDetails describes the frozen unique-amount details for an
// Alipay static merchant QR order.
type AlipayQRPaymentDetails struct {
	AppID         string  `json:"app_id"`
	BasePayAmount float64 `json:"base_pay_amount"`
	ExactAmount   string  `json:"exact_amount"`
	OffsetMode    string  `json:"offset_mode"`
}

func PaymentOrderAlipayQRDetails(order *dbent.PaymentOrder) *AlipayQRPaymentDetails {
	if order == nil || psStringValue(order.ProviderKey) != payment.TypeAlipayQR {
		return nil
	}
	exact := psSnapshotStringValue(order.ProviderSnapshot["exact_pay_amount"])
	if exact == "" && order.PayAmount > 0 {
		exact = payment.FormatAmountForCurrency(order.PayAmount, PaymentOrderCurrency(order))
	}
	baseAmt, _ := strconv.ParseFloat(psSnapshotStringValue(order.ProviderSnapshot["base_pay_amount"]), 64)
	if baseAmt <= 0 {
		baseAmt = order.PayAmount
	}
	return &AlipayQRPaymentDetails{
		AppID:         psSnapshotStringValue(order.ProviderSnapshot["merchant_app_id"]),
		BasePayAmount: baseAmt,
		ExactAmount:   exact,
		OffsetMode:    psSnapshotStringValue(order.ProviderSnapshot["amount_offset_mode"]),
	}
}

func isAlipayQRManualAmountOrder(order *dbent.PaymentOrder) bool {
	if order == nil {
		return false
	}
	if psStringValue(order.ProviderKey) == payment.TypeAlipayQR {
		return true
	}
	if v, ok := order.ProviderSnapshot["manual_amount_required"].(bool); ok && v {
		return true
	}
	return false
}

// lockAlipayQRProviderInstance serializes provider config edits, deletion, and
// order creation for one Alipay QR instance.
func lockAlipayQRProviderInstance(ctx context.Context, tx *dbent.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('alipay-qr-instance:' || $1::text,0))`, id)
	return err
}

func (s *PaymentService) validateAlipayQRSelectionInTx(ctx context.Context, tx *dbent.Tx, req CreateOrderRequest, sel *payment.InstanceSelection) error {
	changed := func() error {
		return infraerrors.Conflict("ALIPAY_QR_INSTANCE_CHANGED", "payment instance changed; retry to select the current configuration")
	}
	id, err := strconv.ParseInt(sel.InstanceID, 10, 64)
	if err != nil || id <= 0 {
		return changed()
	}
	if err := lockAlipayQRProviderInstance(ctx, tx, id); err != nil {
		return err
	}
	current, err := tx.PaymentProviderInstance.Get(ctx, id)
	if dbent.IsNotFound(err) {
		return changed()
	}
	if err != nil {
		return err
	}
	if current.ProviderKey != payment.TypeAlipayQR || !current.Enabled || !payment.InstanceSupportsType(current.SupportedTypes, req.PaymentType) {
		return changed()
	}
	configService := s.configService
	if configService == nil {
		configService = &PaymentConfigService{}
	}
	config, err := configService.decryptConfig(current.Config)
	if err != nil {
		return err
	}
	if current.PaymentMode != "" {
		if config == nil {
			config = map[string]string{}
		}
		config["paymentMode"] = current.PaymentMode
	}
	if !maps.Equal(config, sel.Config) {
		return changed()
	}
	return nil
}

func (s *PaymentConfigService) updateAlipayQRProviderInstance(ctx context.Context, id int64, req UpdateProviderInstanceRequest) (*dbent.PaymentProviderInstance, error) {
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockAlipayQRProviderInstance(ctx, tx, id); err != nil {
		return nil, err
	}
	current, err := tx.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if current.ProviderKey != payment.TypeAlipayQR {
		return nil, infraerrors.Conflict("ALIPAY_QR_INSTANCE_CHANGED", "payment instance changed; reload before saving")
	}
	transactional := *s
	transactional.entClient = tx.Client()
	updated, err := transactional.updateProviderInstance(ctx, id, req, current)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updated.Unwrap(), nil
}

func (s *PaymentConfigService) deleteAlipayQRProviderInstance(ctx context.Context, id int64) error {
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockAlipayQRProviderInstance(ctx, tx, id); err != nil {
		return err
	}
	current, err := tx.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return err
	}
	if current.ProviderKey != payment.TypeAlipayQR {
		return infraerrors.Conflict("ALIPAY_QR_INSTANCE_CHANGED", "payment instance changed; reload before deleting")
	}
	transactional := *s
	transactional.entClient = tx.Client()
	if err := transactional.deleteProviderInstance(ctx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// buildAlipayQRCandidateCents produces candidate payable amounts (in CNY cents).
//   - "exact" (default): tries baseCents first so single-user orders pay the exact
//     original integer amount (e.g. ¥10.00), stepping down (-0.01, -0.02, ...)
//     only when a concurrent order holds that slot in its active/cooldown window.
//   - "decrement": always applies a negative cent offset (-0.01, -0.02, ...).
//   - "increment": always applies a positive cent offset (+0.01, +0.02, ...).
func buildAlipayQRCandidateCents(baseCents int64, offsetMode string) []int64 {
	if baseCents <= 0 {
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(offsetMode))
	if mode == "" {
		mode = "exact"
	}
	if mode == "increment" {
		candidates := make([]int64, 0, alipayQRMaxOffsetCents)
		for d := int64(1); d <= alipayQRMaxOffsetCents; d++ {
			candidates = append(candidates, baseCents+d)
		}
		return candidates
	}
	targetCount := alipayQRMaxOffsetCents
	if mode == "exact" {
		targetCount = alipayQRMaxOffsetCents + 1
	}
	candidates := make([]int64, 0, targetCount)
	if mode == "exact" {
		candidates = append(candidates, baseCents)
	}
	// Step down (-0.01, -0.02, ..., down to 0.01 CNY), falling back to increment
	// only if baseCents is too small (e.g. 0.01 CNY test order) or all decrement
	// slots are occupied.
	for d := int64(1); d <= alipayQRMaxOffsetCents; d++ {
		if baseCents-d >= 1 {
			candidates = append(candidates, baseCents-d)
		}
	}
	if len(candidates) < targetCount {
		for d := int64(1); d <= alipayQRMaxOffsetCents && len(candidates) < targetCount; d++ {
			candidates = append(candidates, baseCents+d)
		}
	}
	return candidates
}

// reserveAlipayQRPaymentAmount locks the receiving Alipay appId, reserves a
// unique cent slot in alipay_qr_allocations (held through cooldown_until while
// unpaid, and released shortly after successful settlement), and updates
// order.PayAmount and ProviderSnapshot with the exact payable amount.
func reserveAlipayQRPaymentAmount(ctx context.Context, tx *dbent.Tx, order *dbent.PaymentOrder, cfg map[string]string) (*dbent.PaymentOrder, error) {
	appID := strings.TrimSpace(cfg["appId"])
	if appID == "" {
		return nil, fmt.Errorf("alipay_qr missing appId")
	}
	baseStr := payment.FormatAmountForCurrency(order.PayAmount, payment.DefaultPaymentCurrency)
	baseCents, err := payment.AmountToMinorUnit(baseStr, payment.DefaultPaymentCurrency)
	if err != nil || baseCents <= 0 {
		return nil, fmt.Errorf("invalid alipay_qr order amount: %s", baseStr)
	}
	offsetMode := strings.ToLower(strings.TrimSpace(cfg["amountOffsetMode"]))
	switch offsetMode {
	case "exact", "decrement", "increment":
	default:
		offsetMode = "exact"
	}
	candidates := buildAlipayQRCandidateCents(baseCents, offsetMode)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no candidate cent slots for amount %s", baseStr)
	}

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('alipay-qr-match:' || $1, 0))`, appID); err != nil {
		return nil, err
	}

	// Keep a safety gap beyond cooldown_until (> clock-skew allowance) so a
	// newly created order can never overlap a recently released paid order's
	// receipt timestamp even under ±10s clock skew.
	occupiedCutoff := time.Now().Add(-alipayQRReserveSafetyGap)
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT amount_cents FROM alipay_qr_allocations WHERE app_id=$1 AND cooldown_until>$2`, appID, occupiedCutoff)
	if err != nil {
		return nil, err
	}
	occupied := make(map[int64]struct{})
	for rows.Next() {
		var occupiedCents int64
		if scanErr := rows.Scan(&occupiedCents); scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		occupied[occupiedCents] = struct{}{}
	}
	if closeErr := rows.Close(); closeErr != nil {
		return nil, closeErr
	}

	var allocatedCents int64
	for _, candidate := range candidates {
		if _, busy := occupied[candidate]; !busy {
			allocatedCents = candidate
			break
		}
	}
	if allocatedCents <= 0 {
		return nil, infraerrors.TooManyRequests("ALIPAY_QR_AMOUNT_BUSY", "too many concurrent orders at this amount; try another amount or retry shortly")
	}

	cooldownUntil := order.ExpiresAt.Add(alipayQRSlotCooldownDuration)
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO alipay_qr_allocations(app_id,order_id,base_amount_cents,amount_cents,starts_at,expires_at,cooldown_until,user_id,client_ip) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		appID, order.ID, baseCents, allocatedCents,
		order.CreatedAt.Truncate(time.Millisecond),
		order.ExpiresAt.Truncate(time.Millisecond),
		cooldownUntil.Truncate(time.Millisecond),
		order.UserID, order.ClientIP,
	); err != nil {
		return nil, fmt.Errorf("reserve alipay_qr amount slot: %w", err)
	}

	exactDecimal := decimal.NewFromInt(allocatedCents).Div(decimal.NewFromInt(100))
	exactStr := exactDecimal.StringFixed(2)
	exactFloat, _ := exactDecimal.Float64()

	snapshot := make(map[string]any, len(order.ProviderSnapshot)+5)
	for k, v := range order.ProviderSnapshot {
		snapshot[k] = v
	}
	snapshot["merchant_app_id"] = appID
	snapshot["currency"] = payment.DefaultPaymentCurrency
	snapshot["base_pay_amount"] = baseStr
	snapshot["exact_pay_amount"] = exactStr
	snapshot["amount_offset_mode"] = offsetMode
	snapshot["manual_amount_required"] = true

	return tx.PaymentOrder.UpdateOneID(order.ID).
		SetPayAmount(exactFloat).
		SetProviderSnapshot(snapshot).
		Save(ctx)
}

func validateAlipayQRReceipt(order *dbent.PaymentOrder, metadata map[string]string) error {
	d := PaymentOrderAlipayQRDetails(order)
	if d == nil || d.AppID == "" || d.ExactAmount == "" {
		return fmt.Errorf("alipay_qr order snapshot is incomplete")
	}
	if strings.TrimSpace(metadata["app_id"]) != d.AppID {
		return fmt.Errorf("alipay_qr receipt app_id mismatch")
	}
	if strings.TrimSpace(metadata["receipt_id"]) == "" {
		return fmt.Errorf("alipay_qr receipt_id is required")
	}
	expectedCents, err := payment.AmountToMinorUnit(d.ExactAmount, payment.DefaultPaymentCurrency)
	if err != nil || expectedCents <= 0 {
		return fmt.Errorf("alipay_qr invalid order exact amount")
	}
	paidCents, err := payment.AmountToMinorUnit(strings.TrimSpace(metadata["exact_amount"]), payment.DefaultPaymentCurrency)
	if err != nil || paidCents != expectedCents {
		return fmt.Errorf("alipay_qr receipt amount does not match frozen order amount")
	}
	atMs, err := strconv.ParseInt(strings.TrimSpace(metadata["transaction_time_ms"]), 10, 64)
	if err != nil {
		return fmt.Errorf("alipay_qr receipt timestamp is missing or invalid")
	}
	at := time.UnixMilli(atMs)
	minTime := order.CreatedAt.Add(-alipayQRClockSkewAllowance)
	maxTime := order.ExpiresAt.Add(alipayQRSlotCooldownDuration)
	if at.Before(minTime) || at.After(maxTime) || at.After(time.Now().Add(2*time.Minute)) {
		return fmt.Errorf("alipay_qr receipt timestamp is outside the order payment window")
	}
	return nil
}

func (s *PaymentService) claimAlipayQRReceiptWithMetadata(ctx context.Context, order *dbent.PaymentOrder, tradeNo string, metadata map[string]string) error {
	if err := validateAlipayQRReceipt(order, metadata); err != nil {
		return err
	}
	d := PaymentOrderAlipayQRDetails(order)
	receiptID := strings.TrimSpace(metadata["receipt_id"])
	expectedCents, err := payment.AmountToMinorUnit(d.ExactAmount, payment.DefaultPaymentCurrency)
	if err != nil {
		return err
	}
	atMs, err := strconv.ParseInt(strings.TrimSpace(metadata["transaction_time_ms"]), 10, 64)
	if err != nil {
		return err
	}
	at := time.UnixMilli(atMs)

	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('alipay-qr-match:' || $1, 0))`, d.AppID); err != nil {
		return err
	}

	// Keep historical allocations even after cancellation/expiry: a late payment
	// must only settle if it maps uniquely to this order's active window.
	rows, err := tx.QueryContext(
		ctx,
		`SELECT count(*), COALESCE(min(order_id),0) FROM alipay_qr_allocations WHERE app_id=$1 AND amount_cents=$2 AND starts_at - INTERVAL '10 seconds' <= $3 AND cooldown_until >= $3`,
		d.AppID, expectedCents, at,
	)
	if err != nil {
		return err
	}
	var count, owner int64
	if !rows.Next() {
		_ = rows.Close()
		return fmt.Errorf("alipay_qr candidate allocation query returned no result")
	}
	scanErr := rows.Scan(&count, &owner)
	closeErr := rows.Close()
	if scanErr != nil {
		return scanErr
	}
	if closeErr != nil {
		return closeErr
	}
	if count != 1 || owner != order.ID {
		return infraerrors.Conflict("ALIPAY_QR_PAYMENT_AMBIGUOUS", "multiple or mismatched orders overlap this transfer; manual reconciliation required")
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO alipay_qr_receipts(app_id,receipt_id,trade_no,amount_cents,order_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
		d.AppID, receiptID, strings.TrimSpace(tradeNo), expectedCents, order.ID,
	); err != nil {
		return fmt.Errorf("claim alipay_qr receipt: %w", err)
	}

	claimRows, err := tx.QueryContext(ctx, `SELECT order_id FROM alipay_qr_receipts WHERE app_id=$1 AND receipt_id=$2`, d.AppID, receiptID)
	if err != nil {
		return err
	}
	if !claimRows.Next() {
		_ = claimRows.Close()
		return fmt.Errorf("alipay_qr order already has a different receipt")
	}
	var receiptOwner int64
	scanErr = claimRows.Scan(&receiptOwner)
	closeErr = claimRows.Close()
	if scanErr != nil {
		return scanErr
	}
	if closeErr != nil {
		return closeErr
	}
	if receiptOwner != order.ID {
		return fmt.Errorf("alipay_qr receipt already belongs to another order")
	}
	// Release the reserved amount slot shortly after settlement so subsequent
	// orders in exact mode can reuse the clean integer amount without waiting
	// for the full 15-minute unpaid cooldown window.
	releaseAt := at
	if now := time.Now(); now.After(releaseAt) {
		releaseAt = now
	}
	releaseAt = releaseAt.Add(alipayQRPostPaidReleaseDelay).Truncate(time.Millisecond)
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE alipay_qr_allocations SET cooldown_until = LEAST(cooldown_until, $2) WHERE order_id = $1`,
		order.ID, releaseAt,
	); err != nil {
		return fmt.Errorf("release alipay_qr allocation cooldown: %w", err)
	}
	return tx.Commit()
}

// ReconcileAlipayQRPaymentOrders sweeps recent pending/expired/cancelled
// alipay_qr orders against alipay.data.bill.accountlog.query so late payments
// or closed browser tabs still credit automatically.
func (s *PaymentService) ReconcileAlipayQRPaymentOrders(ctx context.Context) (int, error) {
	rows, err := s.entClient.QueryContext(
		ctx,
		`SELECT o.id FROM payment_orders o JOIN alipay_qr_allocations a ON a.order_id=o.id WHERE o.provider_key='alipay_qr' AND o.status IN ('PENDING','EXPIRED','CANCELLED') AND o.paid_at IS NULL AND a.cooldown_until > NOW() - INTERVAL '3 hours' ORDER BY a.last_checked_at NULLS FIRST, o.id LIMIT 100`,
	)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}

	recovered := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		_, _ = s.entClient.ExecContext(ctx, `UPDATE alipay_qr_allocations SET last_checked_at=NOW() WHERE order_id=$1`, id)
		order, err := s.entClient.PaymentOrder.Get(ctx, id)
		if err != nil {
			continue
		}
		if s.reconcilePaid(ctx, order) == checkPaidResultAlreadyPaid {
			recovered++
		}
	}
	return recovered, nil
}

// AdminManualConfirmAlipayQROrder lets an administrator manually confirm and
// fulfill an unpaid alipay_qr order (e.g. when a user typed the integer amount
// instead of the allocated cent-offset amount or paid after auto-reconcile window).
func (s *PaymentService) AdminManualConfirmAlipayQROrder(ctx context.Context, orderID int64, tradeNo, note string) (*dbent.PaymentOrder, error) {
	order, err := s.entClient.PaymentOrder.Get(ctx, orderID)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, infraerrors.NotFound("NOT_FOUND", "order not found")
		}
		return nil, err
	}
	if psStringValue(order.ProviderKey) != payment.TypeAlipayQR {
		return nil, infraerrors.BadRequest("MANUAL_CONFIRM_UNSUPPORTED", "manual confirmation is only supported for Alipay Merchant QR orders")
	}
	if order.PaidAt != nil || order.Status == OrderStatusPaid || order.Status == OrderStatusRecharging || order.Status == OrderStatusCompleted {
		return order, nil
	}
	if order.Status != OrderStatusPending && order.Status != OrderStatusExpired && order.Status != OrderStatusCancelled {
		return nil, infraerrors.BadRequest("INVALID_ORDER_STATUS", fmt.Sprintf("order status %s cannot be manually confirmed", order.Status))
	}

	resolvedTradeNo := strings.TrimSpace(tradeNo)
	if resolvedTradeNo == "" {
		resolvedTradeNo = fmt.Sprintf("MANUAL-%s-%d", order.OutTradeNo, time.Now().Unix())
	}
	s.writeAuditLog(ctx, order.ID, "ADMIN_MANUAL_CONFIRM", "admin", map[string]any{
		"tradeNo":    resolvedTradeNo,
		"payAmount":  order.PayAmount,
		"prevStatus": order.Status,
		"note":       strings.TrimSpace(note),
	})
	if err := s.toPaid(ctx, order, resolvedTradeNo, order.PayAmount, payment.TypeAlipayQR); err != nil {
		slog.Error("admin manual confirm alipay_qr failed", "orderID", order.ID, "error", err)
		return nil, err
	}
	_, _ = s.entClient.ExecContext(
		ctx,
		`UPDATE alipay_qr_allocations SET cooldown_until = LEAST(cooldown_until, $2) WHERE order_id = $1`,
		order.ID, time.Now().Add(alipayQRPostPaidReleaseDelay).Truncate(time.Millisecond),
	)
	return s.entClient.PaymentOrder.Get(ctx, order.ID)
}
