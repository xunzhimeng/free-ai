package provider

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/smartwalle/alipay/v3"
	"github.com/stretchr/testify/require"
)

func generateTestAlipayQRKeys(t *testing.T) (privKeyB64 string, pubKeyB64 string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(pkcs8), base64.StdEncoding.EncodeToString(pubDER)
}

func TestNewAlipayQRValidation(t *testing.T) {
	priv, pub := generateTestAlipayQRKeys(t)

	_, err := NewAlipayQR("1", map[string]string{
		"privateKey": priv,
		"publicKey":  pub,
		"qrCodeUrl":  "https://qr.alipay.com/fkx123",
	})
	require.ErrorContains(t, err, "appId")

	_, err = NewAlipayQR("1", map[string]string{
		"appId":      "2017032006310835",
		"privateKey": priv,
		"publicKey":  pub,
		"qrCodeUrl":  "http://qr.alipay.com/fkx123",
	})
	require.ErrorContains(t, err, "https://")

	_, err = NewAlipayQR("1", map[string]string{
		"appId":            "2017032006310835",
		"privateKey":       priv,
		"publicKey":        pub,
		"qrCodeUrl":        "https://qr.alipay.com/fkx123",
		"amountOffsetMode": "random",
	})
	require.ErrorContains(t, err, "amountOffsetMode")

	_, err = NewAlipayQR("1", map[string]string{
		"appId":               "2017032006310835",
		"privateKey":          priv,
		"publicKey":           pub,
		"qrCodeUrl":           "https://qr.alipay.com/fkx123",
		"orderTimeoutMinutes": "1",
	})
	require.ErrorContains(t, err, "orderTimeoutMinutes")

	// Also verify PEM-wrapped private key works cleanly.
	privDER, _ := base64.StdEncoding.DecodeString(priv)
	privPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}))

	p, err := NewAlipayQR("1", map[string]string{
		"appId":      "2017032006310835",
		"privateKey": privPEM,
		"publicKey":  pub,
		"qrCodeUrl":  "https://qr.alipay.com/fkx141322vvv1p8dpagib78",
	})
	require.NoError(t, err)
	require.Equal(t, alipayQROffsetModeExact, p.offsetMode)
	require.Equal(t, payment.TypeAlipayQR, p.ProviderKey())
	require.Equal(t, []payment.PaymentType{payment.TypeAlipay}, p.SupportedTypes())

	for _, mode := range []string{"exact", "decrement", "increment"} {
		pm, modeErr := NewAlipayQR("1", map[string]string{
			"appId":            "2017032006310835",
			"privateKey":       priv,
			"publicKey":        pub,
			"qrCodeUrl":        "https://qr.alipay.com/fkx141322vvv1p8dpagib78",
			"amountOffsetMode": mode,
		})
		require.NoError(t, modeErr)
		require.Equal(t, mode, pm.offsetMode)
	}

	createResp, err := p.CreatePayment(context.Background(), payment.CreatePaymentRequest{
		OrderID: "ORDER-1",
		Amount:  "9.99",
	})
	require.NoError(t, err)
	require.Equal(t, "https://qr.alipay.com/fkx141322vvv1p8dpagib78", createResp.QRCode)
	require.Empty(t, createResp.TradeNo)
	require.Empty(t, createResp.PayURL)
	require.Equal(t, payment.DefaultPaymentCurrency, createResp.Currency)
}

func TestAlipayQRQueryPaymentOrderFilteringAndCache(t *testing.T) {
	resetAlipayQRBillCacheForTests()
	t.Cleanup(resetAlipayQRBillCacheForTests)

	priv, pub := generateTestAlipayQRKeys(t)
	p, err := NewAlipayQR("1", map[string]string{
		"appId":      "2017032006310835",
		"privateKey": priv,
		"publicKey":  pub,
		"qrCodeUrl":  "https://qr.alipay.com/fkx141322vvv1p8dpagib78",
	})
	require.NoError(t, err)

	now := time.Now().In(alipayQRShanghaiLoc).Truncate(time.Second)
	orderCreated := now.Add(-2 * time.Minute)
	orderExpires := now.Add(8 * time.Minute)
	paidAt := now.Add(-1 * time.Minute)

	var calls atomic.Int32
	origFn := alipayQRBillQueryFn
	t.Cleanup(func() { alipayQRBillQueryFn = origFn })
	alipayQRBillQueryFn = func(_ context.Context, _ *alipay.Client, _ alipay.BillAccountLogQuery) (*alipay.BillAccountLogQueryRsp, error) {
		calls.Add(1)
		return &alipay.BillAccountLogQueryRsp{
			Error:     alipay.Error{Code: alipay.CodeSuccess},
			TotalSize: "4",
			DetailList: []*alipay.AccountLogItem{
				// Internal Yu'e Bao sweep with empty Type must be ignored even if amount matches.
				{
					TransDt:       paidAt.Format("2006-01-02 15:04:05"),
					Direction:     "收入",
					TransAmount:   "9.98",
					Type:          "",
					OtherAccount:  "self",
					AccountLogId:  "log-internal-1",
					AliPayOrderNo: "ord-internal-1",
				},
				// Red packet income must be ignored.
				{
					TransDt:       paidAt.Format("2006-01-02 15:04:05"),
					Direction:     "收入",
					TransAmount:   "9.97",
					Type:          "红包",
					OtherAccount:  "friend@example.com",
					AccountLogId:  "log-redpacket-1",
					AliPayOrderNo: "ord-redpacket-1",
				},
				// Outgoing payment must be ignored.
				{
					TransDt:       paidAt.Format("2006-01-02 15:04:05"),
					Direction:     "支出",
					TransAmount:   "-9.99",
					Type:          "交易",
					OtherAccount:  "shop@example.com",
					AccountLogId:  "log-out-1",
					AliPayOrderNo: "ord-out-1",
				},
				// Genuine merchant QR receipt matching live probe schema.
				{
					TransDt:       paidAt.Format("2006-01-02 15:04:05"),
					Direction:     "收入",
					TransAmount:   "9.99",
					Type:          "交易",
					OtherAccount:  "buyer*(b***@qq.com)",
					AccountLogId:  "2026122500001000001",
					AliPayOrderNo: "2026122522001400001234567890",
				},
			},
		}, nil
	}

	// 1. Exact match on genuine merchant QR receipt.
	resp, err := p.QueryPaymentOrder(context.Background(), payment.OrderQueryRequest{
		OrderID:   "OUT-1",
		Amount:    "9.99",
		CreatedAt: orderCreated,
		ExpiresAt: orderExpires,
	})
	require.NoError(t, err)
	require.Equal(t, payment.ProviderStatusPaid, resp.Status)
	require.Equal(t, "2026122522001400001234567890", resp.TradeNo)
	require.InDelta(t, 9.99, resp.Amount, 0.0001)
	require.Equal(t, "2026122500001000001", resp.Metadata["receipt_id"])
	require.Equal(t, "2017032006310835", resp.Metadata["app_id"])
	require.Equal(t, int32(1), calls.Load())

	// 2. Internal sweep (9.98, Type="") and red packet (9.97, Type="红包") must stay PENDING,
	//    and both should reuse the 4-second per-appId cache without extra upstream calls.
	respInternal, err := p.QueryPaymentOrder(context.Background(), payment.OrderQueryRequest{
		OrderID:   "OUT-2",
		Amount:    "9.98",
		CreatedAt: orderCreated,
		ExpiresAt: orderExpires,
	})
	require.NoError(t, err)
	require.Equal(t, payment.ProviderStatusPending, respInternal.Status)

	respRedPacket, err := p.QueryPaymentOrder(context.Background(), payment.OrderQueryRequest{
		OrderID:   "OUT-3",
		Amount:    "9.97",
		CreatedAt: orderCreated,
		ExpiresAt: orderExpires,
	})
	require.NoError(t, err)
	require.Equal(t, payment.ProviderStatusPending, respRedPacket.Status)
	require.Equal(t, int32(1), calls.Load())

	// 3. Receipt outside order window (order created after payment) stays PENDING.
	respLateOrder, err := p.QueryPaymentOrder(context.Background(), payment.OrderQueryRequest{
		OrderID:   "OUT-4",
		Amount:    "9.99",
		CreatedAt: paidAt.Add(30 * time.Second),
		ExpiresAt: paidAt.Add(10 * time.Minute),
	})
	require.NoError(t, err)
	require.Equal(t, payment.ProviderStatusPending, respLateOrder.Status)
}

func TestAlipayQRQueryPaymentOrderRejectsAmbiguousReceipts(t *testing.T) {
	resetAlipayQRBillCacheForTests()
	t.Cleanup(resetAlipayQRBillCacheForTests)

	priv, pub := generateTestAlipayQRKeys(t)
	p, err := NewAlipayQR("1", map[string]string{
		"appId":      "2017032006310835",
		"privateKey": priv,
		"publicKey":  pub,
		"qrCodeUrl":  "https://qr.alipay.com/fkx141322vvv1p8dpagib78",
	})
	require.NoError(t, err)

	now := time.Now().In(alipayQRShanghaiLoc).Truncate(time.Second)
	origFn := alipayQRBillQueryFn
	t.Cleanup(func() { alipayQRBillQueryFn = origFn })
	alipayQRBillQueryFn = func(_ context.Context, _ *alipay.Client, _ alipay.BillAccountLogQuery) (*alipay.BillAccountLogQueryRsp, error) {
		return &alipay.BillAccountLogQueryRsp{
			Error:     alipay.Error{Code: alipay.CodeSuccess},
			TotalSize: "2",
			DetailList: []*alipay.AccountLogItem{
				{
					TransDt:       now.Add(-30 * time.Second).Format("2006-01-02 15:04:05"),
					Direction:     "收入",
					TransAmount:   "9.99",
					Type:          "交易",
					OtherAccount:  "a@example.com",
					AccountLogId:  "log-1",
					AliPayOrderNo: "ord-1",
				},
				{
					TransDt:       now.Add(-15 * time.Second).Format("2006-01-02 15:04:05"),
					Direction:     "收入",
					TransAmount:   "9.99",
					Type:          "交易",
					OtherAccount:  "b@example.com",
					AccountLogId:  "log-2",
					AliPayOrderNo: "ord-2",
				},
			},
		}, nil
	}

	_, err = p.QueryPaymentOrder(context.Background(), payment.OrderQueryRequest{
		OrderID:   "OUT-AMB",
		Amount:    "9.99",
		CreatedAt: now.Add(-2 * time.Minute),
		ExpiresAt: now.Add(8 * time.Minute),
	})
	require.ErrorContains(t, err, "ambiguous")
}
