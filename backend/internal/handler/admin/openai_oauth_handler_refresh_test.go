//go:build unit

package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type openAIManualRefreshAccountRepo struct {
	service.AccountRepository
	account  *service.Account
	casCalls int
}

func (r *openAIManualRefreshAccountRepo) GetByID(_ context.Context, id int64) (*service.Account, error) {
	if r.account == nil || r.account.ID != id {
		return nil, service.ErrAccountNotFound
	}
	cp := *r.account
	cp.Credentials = make(map[string]any, len(r.account.Credentials))
	for k, v := range r.account.Credentials {
		cp.Credentials[k] = v
	}
	return &cp, nil
}

func (r *openAIManualRefreshAccountRepo) UpdateOpenAIOAuthCredentialsIfUnchanged(
	_ context.Context,
	id int64,
	expectedCredentials map[string]any,
	expectedProxyID *int64,
	credentials map[string]any,
) (bool, error) {
	r.casCalls++
	if r.account == nil || r.account.ID != id || !reflect.DeepEqual(r.account.Credentials, expectedCredentials) || !reflect.DeepEqual(r.account.ProxyID, expectedProxyID) {
		return false, nil
	}
	r.account.Credentials = make(map[string]any, len(credentials))
	for k, v := range credentials {
		r.account.Credentials[k] = v
	}
	return true, nil
}

type openAIManualRefreshCache struct {
	lockAcquired bool
	deleteCalls  int
	releaseCalls int
}

func (c *openAIManualRefreshCache) GetAccessToken(context.Context, string) (string, error) {
	return "", nil
}
func (c *openAIManualRefreshCache) SetAccessToken(context.Context, string, string, time.Duration) error {
	return nil
}
func (c *openAIManualRefreshCache) DeleteAccessToken(context.Context, string) error {
	c.deleteCalls++
	return nil
}
func (c *openAIManualRefreshCache) AcquireRefreshLock(context.Context, string, time.Duration) (bool, error) {
	return c.lockAcquired, nil
}
func (c *openAIManualRefreshCache) ReleaseRefreshLock(context.Context, string) error {
	c.releaseCalls++
	return nil
}

type openAIManualRefreshOAuthClient struct {
	resp  *openai.TokenResponse
	calls int
}

func (c *openAIManualRefreshOAuthClient) ExchangeCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return nil, nil
}
func (c *openAIManualRefreshOAuthClient) RefreshToken(context.Context, string, string) (*openai.TokenResponse, error) {
	c.calls++
	return c.resp, nil
}
func (c *openAIManualRefreshOAuthClient) RefreshTokenWithClientID(context.Context, string, string, string) (*openai.TokenResponse, error) {
	c.calls++
	return c.resp, nil
}

type openAIManualRefreshInvalidator struct {
	calls     int
	accountID int64
}

func (i *openAIManualRefreshInvalidator) InvalidateToken(_ context.Context, account *service.Account) error {
	i.calls++
	if account != nil {
		i.accountID = account.ID
	}
	return nil
}

func newTestOpenAIManualRefreshFixture(t *testing.T, lockAcquired bool) (
	*service.Account,
	*openAIManualRefreshAccountRepo,
	*openAIManualRefreshCache,
	*openAIManualRefreshOAuthClient,
	*openAIManualRefreshInvalidator,
	*service.OpenAIOAuthService,
	*service.OAuthRefreshAPI,
) {
	t.Helper()
	account := &service.Account{
		ID:       777,
		Name:     "openai-oauth-manual",
		Platform: service.PlatformOpenAI,
		Type:     service.AccountTypeOAuth,
		Status:   service.StatusActive,
		Credentials: map[string]any{
			"access_token":  "old-access",
			"refresh_token": "old-refresh",
			"expires_at":    time.Now().Add(12 * time.Hour).UTC().Format(time.RFC3339),
		},
	}
	repo := &openAIManualRefreshAccountRepo{account: account}
	cache := &openAIManualRefreshCache{lockAcquired: lockAcquired}
	oauthClient := &openAIManualRefreshOAuthClient{
		resp: &openai.TokenResponse{
			AccessToken:  "new-access",
			RefreshToken: "new-refresh",
			ExpiresIn:    3600,
		},
	}
	invalidator := &openAIManualRefreshInvalidator{}
	oauthSvc := service.NewOpenAIOAuthService(nil, oauthClient)
	refreshAPI := service.NewOAuthRefreshAPI(repo, cache)
	return account, repo, cache, oauthClient, invalidator, oauthSvc, refreshAPI
}

func TestOpenAIOAuthHandler_RefreshAccountToken_UsesOAuthRefreshAPIAndInvalidatesCache(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account, repo, cache, oauthClient, invalidator, oauthSvc, refreshAPI := newTestOpenAIManualRefreshFixture(t, true)

	adminSvc := newStubAdminService()
	adminSvc.getAccountResult = account
	h := NewOpenAIOAuthHandler(oauthSvc, adminSvc, nil, nil)
	h.SetOAuthRefreshAPI(refreshAPI)
	h.SetTokenCacheInvalidator(invalidator)

	router := gin.New()
	router.POST("/api/v1/admin/openai/accounts/:id/refresh", h.RefreshAccountToken)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/openai/accounts/777/refresh", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 1, oauthClient.calls)
	require.Equal(t, 1, repo.casCalls)
	require.Equal(t, 0, adminSvc.updateAccountCalls, "must persist through OAuthRefreshAPI CAS instead of unversioned UpdateAccount")
	require.Equal(t, "new-access", repo.account.Credentials["access_token"])
	require.NotNil(t, repo.account.Credentials["_token_version"])
	require.Equal(t, 1, cache.deleteCalls)
	require.Equal(t, 1, cache.releaseCalls)
	require.Equal(t, 1, invalidator.calls)
	require.Equal(t, int64(777), invalidator.accountID)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, float64(0), resp["code"])
}

func TestOpenAIOAuthHandler_RefreshAccountToken_Returns409WhenLockHeld(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account, repo, _, oauthClient, invalidator, oauthSvc, refreshAPI := newTestOpenAIManualRefreshFixture(t, false)

	adminSvc := newStubAdminService()
	adminSvc.getAccountResult = account
	h := NewOpenAIOAuthHandler(oauthSvc, adminSvc, nil, nil)
	h.SetOAuthRefreshAPI(refreshAPI)
	h.SetTokenCacheInvalidator(invalidator)

	router := gin.New()
	router.POST("/api/v1/admin/openai/accounts/:id/refresh", h.RefreshAccountToken)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/openai/accounts/777/refresh", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Zero(t, oauthClient.calls)
	require.Zero(t, repo.casCalls)
	require.Zero(t, invalidator.calls)
}

func TestAccountHandler_RefreshSingleAccount_OpenAIUsesOAuthRefreshAPI(t *testing.T) {
	t.Run("success_uses_cas_and_invalidates", func(t *testing.T) {
		account, repo, cache, oauthClient, invalidator, oauthSvc, refreshAPI := newTestOpenAIManualRefreshFixture(t, true)
		adminSvc := newStubAdminService()
		h := NewAccountHandler(adminSvc, nil, oauthSvc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, invalidator)
		h.SetOAuthRefreshAPI(refreshAPI)

		updated, warning, err := h.refreshSingleAccount(context.Background(), account)
		require.NoError(t, err)
		require.Empty(t, warning)
		require.NotNil(t, updated)
		require.Equal(t, "new-access", updated.Credentials["access_token"])
		require.NotNil(t, updated.Credentials["_token_version"])
		require.Equal(t, 1, oauthClient.calls)
		require.Equal(t, 1, repo.casCalls)
		require.Equal(t, 0, adminSvc.updateAccountCalls)
		require.Equal(t, 1, cache.deleteCalls)
		require.Equal(t, 1, invalidator.calls)
	})

	t.Run("lock_held_returns_conflict", func(t *testing.T) {
		account, repo, _, oauthClient, invalidator, oauthSvc, refreshAPI := newTestOpenAIManualRefreshFixture(t, false)
		adminSvc := newStubAdminService()
		h := NewAccountHandler(adminSvc, nil, oauthSvc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, invalidator)
		h.SetOAuthRefreshAPI(refreshAPI)

		updated, warning, err := h.refreshSingleAccount(context.Background(), account)
		require.Error(t, err)
		require.Nil(t, updated)
		require.Empty(t, warning)
		require.Contains(t, err.Error(), "already in progress")
		require.Zero(t, oauthClient.calls)
		require.Zero(t, repo.casCalls)
		require.Zero(t, invalidator.calls)
	})
}
