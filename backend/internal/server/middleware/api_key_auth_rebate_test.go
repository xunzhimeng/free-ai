//go:build unit

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type rebateAdmissionUserRepoStub struct {
	service.UserRepository
	user *service.User
}

func (r *rebateAdmissionUserRepoStub) GetByID(_ context.Context, _ int64) (*service.User, error) {
	return r.user, nil
}

type rebateAdmissionReaderStub struct {
	spendable float64
	expiresAt *time.Time
}

func (r *rebateAdmissionReaderStub) GetSpendableRebateSummary(_ context.Context, _ int64) (float64, *time.Time, error) {
	return r.spendable, r.expiresAt, nil
}

func TestAPIKeyAuth_AllowsZeroCashBalanceWhenActiveRebateGrantExists(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{RunMode: config.RunModeStandard}
	user := &service.User{
		ID:      77,
		Balance: 0, // Zero pure cash balance
		Status:  service.StatusActive,
	}
	repo := &stubApiKeyRepo{
		getByKey: func(_ context.Context, key string) (*service.APIKey, error) {
			return &service.APIKey{
				ID:     10,
				UserID: user.ID,
				Key:    key,
				Status: service.StatusAPIKeyActive,
				User:   user,
			}, nil
		},
	}

	billingSvc := service.NewBillingCacheService(nil, &rebateAdmissionUserRepoStub{user: user}, nil, nil, nil, nil, cfg, nil)
	defer billingSvc.Stop()

	exp := time.Now().Add(24 * time.Hour)
	rebateReader := &rebateAdmissionReaderStub{spendable: 5.0, expiresAt: &exp}
	billingSvc.SetAffiliateRebateReader(rebateReader)

	apiKeySvc := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
	apiKeySvc.SetBillingCacheService(billingSvc)

	for _, tc := range []struct {
		name string
		mw   gin.HandlerFunc
	}{
		{name: "standard_gateway", mw: gin.HandlerFunc(NewAPIKeyAuthMiddleware(apiKeySvc, nil, cfg))},
		{name: "google_gateway", mw: APIKeyAuthWithSubscriptionGoogle(apiKeySvc, nil, cfg)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(tc.mw)
			r.POST("/v1/messages", func(c *gin.Context) { c.Status(http.StatusOK) })

			// 1. Active rebate = $5.00 -> admitted (200 OK) despite cash balance == 0
			rebateReader.spendable = 5.0
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			req.Header.Set("x-api-key", "sk-rebate-only")
			req.Header.Set("x-goog-api-key", "sk-rebate-only")
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusOK, w.Code)

			// 2. Once rebate expires or is exhausted (spendable = 0) -> rejected with 403 INSUFFICIENT_BALANCE
			rebateReader.spendable = 0
			w = httptest.NewRecorder()
			req = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			req.Header.Set("x-api-key", "sk-rebate-only")
			req.Header.Set("x-goog-api-key", "sk-rebate-only")
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusForbidden, w.Code)
		})
	}
}
