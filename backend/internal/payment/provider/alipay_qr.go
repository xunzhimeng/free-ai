package provider

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/smartwalle/alipay/v3"
)

const (
	alipayQRDefaultTimeoutMinutes = 10
	alipayQRMinTimeoutMinutes     = 2
	alipayQRMaxTimeoutMinutes     = 30

	alipayQROffsetModeExact     = "exact"
	alipayQROffsetModeDecrement = "decrement"
	alipayQROffsetModeIncrement = "increment"

	alipayQRBillCacheTTL       = 4 * time.Second
	alipayQRBillQueryLookback  = 2 * time.Hour
	alipayQRBillQueryPageSize  = "200"
	alipayQRBillMaxPages       = 5
	alipayQRClockSkewAllowance = 10 * time.Second
	alipayQRLatePaymentGrace   = 15 * time.Minute
)

var (
	alipayQRShanghaiLoc = mustLoadShanghaiLocation()

	// alipayQRBillQueryFn is injectable by tests to avoid live Alipay API calls.
	alipayQRBillQueryFn = func(ctx context.Context, client *alipay.Client, param alipay.BillAccountLogQuery) (*alipay.BillAccountLogQueryRsp, error) {
		return client.BillAccountLogQuery(ctx, param)
	}

	alipayQRBillCacheMu sync.Mutex
	alipayQRBillCache   = map[string]*alipayQRBillCacheEntry{}
)

type alipayQRBillCacheEntry struct {
	mu          sync.Mutex
	fetchedAt   time.Time
	windowStart time.Time
	items       []*alipay.AccountLogItem
}

func mustLoadShanghaiLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// AlipayQR implements payment.Provider and payment.OrderQueryProvider using a
// static Alipay merchant/personal receive QR code paired with official
// alipay.data.bill.accountlog.query polling.
type AlipayQR struct {
	instanceID string
	config     map[string]string

	appID           string
	qrCodeURL       string
	offsetMode      string
	timeoutMinutes  int
	billQueryWindow time.Duration

	mu     sync.Mutex
	client *alipay.Client
}

// NewAlipayQR creates a new Alipay static merchant QR provider instance.
// Required config keys: appId, privateKey, publicKey (or alipayPublicKey), qrCodeUrl.
// Optional keys: amountOffsetMode ("exact"|"decrement"|"increment"), orderTimeoutMinutes ("2".."30").
func NewAlipayQR(instanceID string, config map[string]string) (*AlipayQR, error) {
	appID := strings.TrimSpace(config["appId"])
	if appID == "" {
		return nil, fmt.Errorf("alipay_qr config missing required key: appId")
	}
	if strings.TrimSpace(config["privateKey"]) == "" {
		return nil, fmt.Errorf("alipay_qr config missing required key: privateKey")
	}
	pubKey := strings.TrimSpace(config["publicKey"])
	if pubKey == "" {
		pubKey = strings.TrimSpace(config["alipayPublicKey"])
	}
	if pubKey == "" {
		return nil, fmt.Errorf("alipay_qr config missing required key: publicKey (or alipayPublicKey)")
	}
	qrCodeURL := strings.TrimSpace(config["qrCodeUrl"])
	if err := ValidateAlipayQRCodeURL(qrCodeURL); err != nil {
		return nil, err
	}
	offsetMode := strings.ToLower(strings.TrimSpace(config["amountOffsetMode"]))
	if offsetMode == "" {
		offsetMode = alipayQROffsetModeExact
	}
	if offsetMode != alipayQROffsetModeExact && offsetMode != alipayQROffsetModeDecrement && offsetMode != alipayQROffsetModeIncrement {
		return nil, fmt.Errorf("alipay_qr amountOffsetMode must be exact, decrement, or increment")
	}
	timeoutMinutes := alipayQRDefaultTimeoutMinutes
	if raw := strings.TrimSpace(config["orderTimeoutMinutes"]); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < alipayQRMinTimeoutMinutes || v > alipayQRMaxTimeoutMinutes {
			return nil, fmt.Errorf("alipay_qr orderTimeoutMinutes must be between %d and %d", alipayQRMinTimeoutMinutes, alipayQRMaxTimeoutMinutes)
		}
		timeoutMinutes = v
	}
	cfgCopy := make(map[string]string, len(config))
	for k, v := range config {
		cfgCopy[k] = v
	}
	return &AlipayQR{
		instanceID:      instanceID,
		config:          cfgCopy,
		appID:           appID,
		qrCodeURL:       qrCodeURL,
		offsetMode:      offsetMode,
		timeoutMinutes:  timeoutMinutes,
		billQueryWindow: alipayQRBillQueryLookback,
	}, nil
}

// ValidateAlipayQRCodeURL checks that the configured static QR code payload is
// a valid HTTPS URL (e.g. https://qr.alipay.com/fkx...).
func ValidateAlipayQRCodeURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("alipay_qr config missing required key: qrCodeUrl")
	}
	if len(raw) > 1024 || strings.ContainsAny(raw, " \r\n\t") {
		return fmt.Errorf("alipay_qr qrCodeUrl is invalid")
	}
	parsed, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || strings.TrimSpace(parsed.Host) == "" {
		return fmt.Errorf("alipay_qr qrCodeUrl must be a valid https:// URL (e.g. https://qr.alipay.com/...)")
	}
	return nil
}

func (a *AlipayQR) getClient() (*alipay.Client, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		return a.client, nil
	}
	client, err := alipay.New(a.appID, normalizeAlipayPEMKey(a.config["privateKey"]), true)
	if err != nil {
		return nil, fmt.Errorf("alipay_qr init client: %w", err)
	}
	pubKey := strings.TrimSpace(a.config["publicKey"])
	if pubKey == "" {
		pubKey = strings.TrimSpace(a.config["alipayPublicKey"])
	}
	if err := client.LoadAliPayPublicKey(normalizeAlipayPEMKey(pubKey)); err != nil {
		return nil, fmt.Errorf("alipay_qr load public key: %w", err)
	}
	a.client = client
	return a.client, nil
}

// normalizeAlipayPEMKey strips optional PEM headers/newlines so admins can paste
// either single-line base64 keys or multi-line PEM blocks cleanly.
func normalizeAlipayPEMKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "-----BEGIN") {
		return strings.NewReplacer("\r", "", "\n", "", " ", "").Replace(raw)
	}
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-----") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "")
}

func (a *AlipayQR) Name() string        { return "Alipay Merchant QR" }
func (a *AlipayQR) ProviderKey() string { return payment.TypeAlipayQR }
func (a *AlipayQR) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{payment.TypeAlipay}
}

func (a *AlipayQR) MerchantIdentityMetadata() map[string]string {
	if a == nil || a.appID == "" {
		return nil
	}
	return map[string]string{
		"app_id":   a.appID,
		"currency": payment.DefaultPaymentCurrency,
	}
}

func (a *AlipayQR) CreatePayment(_ context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if _, err := a.getClient(); err != nil {
		return nil, err
	}
	return &payment.CreatePaymentResponse{
		QRCode:   a.qrCodeURL,
		Currency: payment.DefaultPaymentCurrency,
	}, nil
}

func (a *AlipayQR) QueryOrder(_ context.Context, _ string) (*payment.QueryOrderResponse, error) {
	return nil, fmt.Errorf("alipay_qr requires order amount and time window via QueryPaymentOrder")
}

func (a *AlipayQR) VerifyNotification(_ context.Context, _ string, _ map[string]string) (*payment.PaymentNotification, error) {
	return nil, fmt.Errorf("alipay_qr does not accept push webhooks; payments are reconciled via account log query")
}

func (a *AlipayQR) Refund(_ context.Context, _ payment.RefundRequest) (*payment.RefundResponse, error) {
	return nil, fmt.Errorf("alipay_qr refunds require manual handling in Alipay app")
}

// QueryPaymentOrder polls alipay.data.bill.accountlog.query (with a short
// shared per-appId cache) and matches an incoming merchant QR payment by exact
// CNY cent amount and order payment window.
func (a *AlipayQR) QueryPaymentOrder(ctx context.Context, req payment.OrderQueryRequest) (*payment.QueryOrderResponse, error) {
	expectedCents, err := payment.AmountToMinorUnit(strings.TrimSpace(req.Amount), payment.DefaultPaymentCurrency)
	if err != nil || expectedCents <= 0 {
		return nil, fmt.Errorf("alipay_qr invalid expected order amount: %q", req.Amount)
	}
	if req.CreatedAt.IsZero() {
		return nil, fmt.Errorf("alipay_qr order created_at is required")
	}
	windowStart := req.CreatedAt.Add(-alipayQRClockSkewAllowance)
	windowEnd := req.ExpiresAt
	if windowEnd.IsZero() {
		windowEnd = req.CreatedAt.Add(time.Duration(a.timeoutMinutes) * time.Minute)
	}
	windowEnd = windowEnd.Add(alipayQRLatePaymentGrace)

	items, err := a.fetchRecentAccountLogs(ctx, windowStart)
	if err != nil {
		return nil, err
	}

	var matched *alipay.AccountLogItem
	var matchedAt time.Time
	matchCount := 0

	for _, item := range items {
		transAt, cents, receiptID, ok := parseAlipayQRReceiptItem(item)
		if !ok || receiptID == "" {
			continue
		}
		if cents != expectedCents {
			continue
		}
		if transAt.Before(windowStart) || transAt.After(windowEnd) {
			continue
		}
		matchCount++
		if matchCount == 1 {
			matched = item
			matchedAt = transAt
		}
	}

	if matchCount == 0 {
		return &payment.QueryOrderResponse{
			TradeNo:  req.OrderID,
			Status:   payment.ProviderStatusPending,
			Metadata: a.MerchantIdentityMetadata(),
		}, nil
	}
	if matchCount > 1 {
		return nil, fmt.Errorf("alipay_qr ambiguous bill match: found %d receipts for amount %s", matchCount, req.Amount)
	}

	receiptID := alipayQRItemReceiptID(matched)
	tradeNo := strings.TrimSpace(matched.AliPayOrderNo)
	if tradeNo == "" {
		tradeNo = receiptID
	}
	paidAmount, err := strconv.ParseFloat(strings.TrimSpace(matched.TransAmount), 64)
	if err != nil {
		paidAmount = float64(expectedCents) / 100.0
	}
	metadata := a.MerchantIdentityMetadata()
	metadata["receipt_id"] = receiptID
	metadata["alipay_order_no"] = strings.TrimSpace(matched.AliPayOrderNo)
	metadata["account_log_id"] = strings.TrimSpace(matched.AccountLogId)
	metadata["exact_amount"] = strings.TrimSpace(matched.TransAmount)
	metadata["transaction_time_ms"] = strconv.FormatInt(matchedAt.UnixMilli(), 10)
	metadata["bill_type"] = strings.TrimSpace(matched.Type)

	return &payment.QueryOrderResponse{
		TradeNo:  tradeNo,
		Status:   payment.ProviderStatusPaid,
		Amount:   paidAmount,
		PaidAt:   matchedAt.UTC().Format(time.RFC3339),
		Metadata: metadata,
	}, nil
}

// parseAlipayQRReceiptItem filters official BillAccountLogQuery items so only
// genuine incoming merchant/personal QR payments pass. Live probing verified:
//   - Merchant QR payment: Direction="收入", Type="交易", OtherAccount non-empty
//   - Internal Yu'e Bao / bank sweep: Type="" (rejected)
//   - Red packets: Type="红包" (rejected)
func parseAlipayQRReceiptItem(item *alipay.AccountLogItem) (time.Time, int64, string, bool) {
	if item == nil {
		return time.Time{}, 0, "", false
	}
	if strings.TrimSpace(item.Direction) != "收入" {
		return time.Time{}, 0, "", false
	}
	itemType := strings.TrimSpace(item.Type)
	if itemType != "交易" && itemType != "转账" {
		return time.Time{}, 0, "", false
	}
	if strings.TrimSpace(item.OtherAccount) == "" {
		return time.Time{}, 0, "", false
	}
	receiptID := alipayQRItemReceiptID(item)
	if receiptID == "" {
		return time.Time{}, 0, "", false
	}
	amtStr := strings.TrimSpace(item.TransAmount)
	if amtStr == "" || strings.HasPrefix(amtStr, "-") {
		return time.Time{}, 0, "", false
	}
	cents, err := payment.AmountToMinorUnit(amtStr, payment.DefaultPaymentCurrency)
	if err != nil || cents <= 0 {
		return time.Time{}, 0, "", false
	}
	transAt, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(item.TransDt), alipayQRShanghaiLoc)
	if err != nil {
		return time.Time{}, 0, "", false
	}
	return transAt, cents, receiptID, true
}

func alipayQRItemReceiptID(item *alipay.AccountLogItem) string {
	if item == nil {
		return ""
	}
	if id := strings.TrimSpace(item.AccountLogId); id != "" {
		return id
	}
	return strings.TrimSpace(item.AliPayOrderNo)
}

func (a *AlipayQR) fetchRecentAccountLogs(ctx context.Context, neededFrom time.Time) ([]*alipay.AccountLogItem, error) {
	entry := getAlipayQRBillCacheEntry(a.appID)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	now := time.Now()
	queryStart := now.Add(-a.billQueryWindow)
	if !neededFrom.IsZero() && neededFrom.Before(queryStart) {
		// Cap lookback to 24h to stay fast and well within Alipay's 31-day API limit.
		earliest := now.Add(-24 * time.Hour)
		if neededFrom.Before(earliest) {
			queryStart = earliest
		} else {
			queryStart = neededFrom
		}
	}

	if !entry.fetchedAt.IsZero() && now.Sub(entry.fetchedAt) < alipayQRBillCacheTTL && !entry.windowStart.After(neededFrom) {
		return entry.items, nil
	}

	client, err := a.getClient()
	if err != nil {
		return nil, err
	}

	startStr := queryStart.In(alipayQRShanghaiLoc).Format("2006-01-02 15:04:05")
	endStr := now.Add(2 * time.Minute).In(alipayQRShanghaiLoc).Format("2006-01-02 15:04:05")

	var all []*alipay.AccountLogItem
	for page := 1; page <= alipayQRBillMaxPages; page++ {
		rsp, err := alipayQRBillQueryFn(ctx, client, alipay.BillAccountLogQuery{
			StartTime: startStr,
			EndTime:   endStr,
			PageNo:    strconv.Itoa(page),
			PageSize:  alipayQRBillQueryPageSize,
		})
		if err != nil {
			return nil, fmt.Errorf("alipay_qr BillAccountLogQuery: %w", err)
		}
		if rsp == nil {
			return nil, fmt.Errorf("alipay_qr BillAccountLogQuery: empty response")
		}
		if rsp.IsFailure() {
			return nil, fmt.Errorf("alipay_qr BillAccountLogQuery failed: %s", rsp.Error.Error())
		}
		all = append(all, rsp.DetailList...)
		totalSize, _ := strconv.Atoi(strings.TrimSpace(rsp.TotalSize))
		if len(rsp.DetailList) == 0 || (totalSize > 0 && len(all) >= totalSize) {
			break
		}
	}

	entry.fetchedAt = time.Now()
	entry.windowStart = queryStart
	entry.items = all
	return all, nil
}

func getAlipayQRBillCacheEntry(appID string) *alipayQRBillCacheEntry {
	alipayQRBillCacheMu.Lock()
	defer alipayQRBillCacheMu.Unlock()
	entry := alipayQRBillCache[appID]
	if entry == nil {
		entry = &alipayQRBillCacheEntry{}
		alipayQRBillCache[appID] = entry
	}
	return entry
}

// resetAlipayQRBillCacheForTests clears cached bill items between unit tests.
func resetAlipayQRBillCacheForTests() {
	alipayQRBillCacheMu.Lock()
	defer alipayQRBillCacheMu.Unlock()
	alipayQRBillCache = map[string]*alipayQRBillCacheEntry{}
}

// Ensure interface compliance.
var (
	_ payment.Provider                 = (*AlipayQR)(nil)
	_ payment.OrderQueryProvider       = (*AlipayQR)(nil)
	_ payment.MerchantIdentityProvider = (*AlipayQR)(nil)
)
