//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type firstRechargeHandlerSettingRepo struct {
	vals map[string]string
}

func (m *firstRechargeHandlerSettingRepo) Get(_ context.Context, key string) (*service.Setting, error) {
	return &service.Setting{Key: key, Value: m.vals[key]}, nil
}
func (m *firstRechargeHandlerSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	return m.vals[key], nil
}
func (m *firstRechargeHandlerSettingRepo) Set(_ context.Context, key, value string) error {
	m.vals[key] = value
	return nil
}
func (m *firstRechargeHandlerSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := m.vals[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}
func (m *firstRechargeHandlerSettingRepo) SetMultiple(_ context.Context, s map[string]string) error {
	for k, v := range s {
		m.vals[k] = v
	}
	return nil
}
func (m *firstRechargeHandlerSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	return m.vals, nil
}
func (m *firstRechargeHandlerSettingRepo) Delete(_ context.Context, key string) error {
	delete(m.vals, key)
	return nil
}

type firstRechargeHandlerUserRepo struct {
	service.UserRepository
	user *service.User
}

func (r firstRechargeHandlerUserRepo) GetByID(_ context.Context, _ int64) (*service.User, error) {
	copied := *r.user
	return &copied, nil
}

type stubWalletSummaryHydrator struct {
	summary *service.AffiliateRebateWalletSummary
}

func (h stubWalletSummaryHydrator) GetUserRebateProfileFields(_ context.Context, _ int64) (float64, float64, float64, *time.Time, error) {
	return h.summary.RebateBalance, h.summary.RebateFrozenBalance, h.summary.RebateNextExpireAmount, h.summary.RebateNextExpireAt, nil
}

func (h stubWalletSummaryHydrator) GetUserRebateWalletSummary(_ context.Context, _ int64) (*service.AffiliateRebateWalletSummary, error) {
	return h.summary, nil
}

func TestCheckoutInfoAndAuthMeExposeFirstRechargeContracts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))

	regAt := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	now := regAt.Add(12 * time.Hour)
	restoreClock := service.SetFirstRechargeNowFuncForTest(func() time.Time { return now })
	defer restoreClock()

	settingRepo := &firstRechargeHandlerSettingRepo{vals: map[string]string{
		service.SettingPaymentEnabled:       "true",
		service.SettingFirstRechargeEnabled: "true",
		service.SettingFirstRechargeNotice:  "Newcomer 72h promo",
	}}
	user := &service.User{
		ID:        99,
		Email:     "newcomer@example.com",
		Username:  "newcomer",
		Role:      "user",
		Status:    "active",
		Balance:   25.0,
		CreatedAt: regAt,
		UpdatedAt: regAt,
	}
	userRepo := &userHandlerRepoStub{user: user}
	cfgSvc := service.NewPaymentConfigService(client, settingRepo, nil)
	paySvc := service.NewPaymentService(client, payment.NewRegistry(), nil, nil, nil, cfgSvc, userRepo, nil, nil)
	payHandler := NewPaymentHandler(paySvc, cfgSvc)

	// 1. GET /api/v1/payment/checkout-info returns first_recharge_bonus contract
	mock.ExpectQuery(`SELECT .* FROM "payment_provider_instances"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT .* FROM "payment_provider_instances"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT .* FROM "subscription_plans"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs(int64(99)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	w1 := httptest.NewRecorder()
	c1, _ := gin.CreateTestContext(w1)
	c1.Request = httptest.NewRequest(http.MethodGet, "/api/v1/payment/checkout-info", nil)
	c1.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 99})
	payHandler.GetCheckoutInfo(c1)
	require.Equal(t, http.StatusOK, w1.Code)

	var checkoutBody struct {
		Code int `json:"code"`
		Data struct {
			FirstRechargeBonus *service.FirstRechargeCheckoutInfo `json:"first_recharge_bonus"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &checkoutBody))
	require.NotNil(t, checkoutBody.Data.FirstRechargeBonus)
	fr := checkoutBody.Data.FirstRechargeBonus
	require.True(t, fr.Enabled)
	require.True(t, fr.Eligible)
	require.Equal(t, 72, fr.WindowHours)
	require.Equal(t, 30, fr.ValidityDays)
	require.Equal(t, "best_of", fr.StackMode)
	require.Equal(t, "Newcomer 72h promo", fr.Notice)
	require.NotNil(t, fr.ExpiresAt)
	require.Equal(t, regAt.Add(72*time.Hour).Format(time.RFC3339), *fr.ExpiresAt)
	require.Len(t, fr.Tiers, 3)

	// 2. GET /api/v1/auth/me returns first_recharge_promo + rebate_balance_breakdown
	userSvc := service.NewUserService(userRepo, settingRepo, nil, nil)
	userSvc.SetRebateWalletHydrator(stubWalletSummaryHydrator{
		summary: &service.AffiliateRebateWalletSummary{
			RebateBalance:        14.5,
			AffiliateBalance:     4.5,
			FirstRechargeBalance: 10.0,
		},
	})
	userSvc.SetFirstRechargePromoHydrator(cfgSvc)

	mock.ExpectQuery(`SELECT .* FROM "payment_provider_instances"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs(int64(99)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	authHandler := NewAuthHandler(&config.Config{RunMode: config.RunModeStandard}, nil, userSvc, nil, nil, nil, nil, nil)
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	c2.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 99})
	authHandler.GetCurrentUser(c2)
	require.Equal(t, http.StatusOK, w2.Code)

	var meBody struct {
		Code int `json:"code"`
		Data struct {
			RebateBalance          float64                            `json:"rebate_balance"`
			RebateBalanceBreakdown service.RebateBalanceBreakdown     `json:"rebate_balance_breakdown"`
			FirstRechargePromo     *service.FirstRechargePromoSummary `json:"first_recharge_promo"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &meBody))
	require.Equal(t, 14.5, meBody.Data.RebateBalance)
	require.Equal(t, 4.5, meBody.Data.RebateBalanceBreakdown.Affiliate)
	require.Equal(t, 10.0, meBody.Data.RebateBalanceBreakdown.FirstRecharge)
	require.NotNil(t, meBody.Data.FirstRechargePromo)
	require.True(t, meBody.Data.FirstRechargePromo.Eligible)
	require.Equal(t, 10.0, meBody.Data.FirstRechargePromo.MaxPercent)
	require.Equal(t, 30, meBody.Data.FirstRechargePromo.ValidityDays)
	require.NoError(t, mock.ExpectationsWereMet())
}
