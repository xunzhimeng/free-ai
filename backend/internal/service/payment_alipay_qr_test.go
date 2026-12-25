package service

import (
	"strconv"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

func TestBuildAlipayQRCandidateCents(t *testing.T) {
	// Default ("") and explicit "exact" prioritize the exact base amount first,
	// then step down (-1..-99 cents) only for concurrent collisions.
	for _, mode := range []string{"", "exact"} {
		exact := buildAlipayQRCandidateCents(1000, mode)
		require.Len(t, exact, 100)
		require.Equal(t, int64(1000), exact[0])
		require.Equal(t, int64(999), exact[1])
		require.Equal(t, int64(901), exact[len(exact)-1])
	}

	// Exact mode for tiny amounts (0.01 / 0.05 CNY) still starts at baseCents,
	// then exhausts available decrements before falling back to increments.
	exactSmall := buildAlipayQRCandidateCents(1, "exact")
	require.Len(t, exactSmall, 100)
	require.Equal(t, []int64{1, 2, 3}, exactSmall[:3])

	exactFive := buildAlipayQRCandidateCents(5, "exact")
	require.Len(t, exactFive, 100)
	require.Equal(t, []int64{5, 4, 3, 2, 1, 6}, exactFive[:6])

	// Explicit decrement starts at -1 cent and never includes 0 offset.
	dec := buildAlipayQRCandidateCents(1000, "decrement")
	require.Len(t, dec, 99)
	require.Equal(t, int64(999), dec[0])
	require.Equal(t, int64(901), dec[len(dec)-1])
	for _, c := range dec {
		require.NotEqual(t, int64(1000), c)
	}

	// Small 0.01 CNY order cannot decrement below 1 cent; falls back to increment.
	small := buildAlipayQRCandidateCents(1, "decrement")
	require.Len(t, small, 99)
	require.Equal(t, int64(2), small[0])

	// Small 0.05 CNY order decrements 4..1 then falls back to 6..100.
	five := buildAlipayQRCandidateCents(5, "decrement")
	require.Len(t, five, 99)
	require.Equal(t, []int64{4, 3, 2, 1, 6}, five[:5])

	// Increment mode starts at +1 cent and never includes 0 offset.
	inc := buildAlipayQRCandidateCents(1000, "increment")
	require.Len(t, inc, 99)
	require.Equal(t, int64(1001), inc[0])
	require.Equal(t, int64(1099), inc[len(inc)-1])
}

func TestValidateAlipayQRReceipt(t *testing.T) {
	now := time.Now()
	providerKey := payment.TypeAlipayQR
	order := &dbent.PaymentOrder{
		ID:          42,
		PayAmount:   9.99,
		ProviderKey: &providerKey,
		CreatedAt:   now.Add(-2 * time.Minute),
		ExpiresAt:   now.Add(8 * time.Minute),
		ProviderSnapshot: map[string]any{
			"merchant_app_id": "2017032006310835",
			"exact_pay_amount": "9.99",
			"base_pay_amount":  "10.00",
		},
	}

	validMeta := map[string]string{
		"app_id":              "2017032006310835",
		"receipt_id":          "2026122500001000001",
		"exact_amount":        "9.99",
		"transaction_time_ms": strconv.FormatInt(now.Add(-1*time.Minute).UnixMilli(), 10),
	}
	require.NoError(t, validateAlipayQRReceipt(order, validMeta))

	badApp := map[string]string{
		"app_id":              "other-app",
		"receipt_id":          "2026122500001000001",
		"exact_amount":        "9.99",
		"transaction_time_ms": validMeta["transaction_time_ms"],
	}
	require.ErrorContains(t, validateAlipayQRReceipt(order, badApp), "app_id")

	badAmt := map[string]string{
		"app_id":              "2017032006310835",
		"receipt_id":          "2026122500001000001",
		"exact_amount":        "10.00",
		"transaction_time_ms": validMeta["transaction_time_ms"],
	}
	require.ErrorContains(t, validateAlipayQRReceipt(order, badAmt), "amount")

	tooEarly := map[string]string{
		"app_id":              "2017032006310835",
		"receipt_id":          "2026122500001000001",
		"exact_amount":        "9.99",
		"transaction_time_ms": strconv.FormatInt(now.Add(-5*time.Minute).UnixMilli(), 10),
	}
	require.ErrorContains(t, validateAlipayQRReceipt(order, tooEarly), "window")
}

func TestAlipayQRVisibleMethodRouting(t *testing.T) {
	require.Equal(t, payment.TypeAlipayQR, payment.GetBasePaymentType(payment.TypeAlipayQR))
	require.Equal(t, VisibleMethodSourceAlipayQR, NormalizeVisibleMethodSource(payment.TypeAlipay, "alipay_qr"))

	key, ok := VisibleMethodProviderKeyForSource(payment.TypeAlipay, VisibleMethodSourceAlipayQR)
	require.True(t, ok)
	require.Equal(t, payment.TypeAlipayQR, key)

	methods := enabledVisibleMethodsForProvider(payment.TypeAlipayQR, "alipay")
	require.Equal(t, []string{payment.TypeAlipay}, methods)

	avail := buildVisibleMethodSourceAvailability([]*dbent.PaymentProviderInstance{
		{ProviderKey: payment.TypeAlipayQR, SupportedTypes: "alipay", Enabled: true},
	})
	require.True(t, avail[VisibleMethodSourceAlipayQR])
}
