//go:build unit

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type stubSubsiteMiddlewareRepo struct {
	service.SubsiteRepository
	sites map[string]*service.Subsite
}

func (r *stubSubsiteMiddlewareRepo) Resolve(_ context.Context, host string) (*service.Subsite, bool, error) {
	if s, ok := r.sites[host]; ok {
		return s, true, nil
	}
	return nil, false, nil
}

type stubSubsiteSettingRepo struct {
	service.SettingRepository
	values map[string]string
}

func (r *stubSubsiteSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	if v, ok := r.values[key]; ok {
		return v, nil
	}
	return "", service.ErrSettingNotFound
}

func (r *stubSubsiteSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := r.values[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

func TestSubsiteTenantMiddleware_BidirectionalContextTagging(t *testing.T) {
	gin.SetMode(gin.TestMode)

	siteB := &service.Subsite{ID: 42, Status: "active", SiteName: "Tenant B"}
	repo := &stubSubsiteMiddlewareRepo{sites: map[string]*service.Subsite{"b.example.com": siteB}}
	settingRepo := &stubSubsiteSettingRepo{values: map[string]string{"subsites_enabled": "true"}}
	settings := service.NewSettingService(settingRepo, &config.Config{})
	subsiteSvc := service.NewSubsiteService(repo, settings)

	r := gin.New()
	r.Use(SubsiteTenant(subsiteSvc))
	r.GET("/probe", func(c *gin.Context) {
		ctx := c.Request.Context()
		idB := int64(42)
		mainUser := &service.User{ID: 1, SubsiteID: nil}
		subUser := &service.User{ID: 2, SubsiteID: &idB}
		tenant, hasTenant := service.SubsiteTenantFromContext(ctx)
		var tenantID int64
		if hasTenant {
			tenantID = tenant.ID
		}
		c.JSON(http.StatusOK, gin.H{
			"is_main":         service.IsMainSiteRequest(ctx),
			"tenant_id":       tenantID,
			"main_user_ok":    service.CheckSubsiteUser(ctx, mainUser) == nil,
			"subsite_user_ok": service.CheckSubsiteUser(ctx, subUser) == nil,
		})
	})

	// Request to main site domain tags main site and blocks subsite user.
	wMain := httptest.NewRecorder()
	reqMain := httptest.NewRequest(http.MethodGet, "https://main.example.com/probe", nil)
	reqMain.Host = "main.example.com"
	r.ServeHTTP(wMain, reqMain)
	require.Equal(t, http.StatusOK, wMain.Code)
	require.Contains(t, wMain.Body.String(), `"is_main":true`)
	require.Contains(t, wMain.Body.String(), `"main_user_ok":true`)
	require.Contains(t, wMain.Body.String(), `"subsite_user_ok":false`)

	// Request to Tenant B domain tags Tenant B and blocks main site user.
	wSub := httptest.NewRecorder()
	reqSub := httptest.NewRequest(http.MethodGet, "https://b.example.com/probe", nil)
	reqSub.Host = "b.example.com"
	r.ServeHTTP(wSub, reqSub)
	require.Equal(t, http.StatusOK, wSub.Code)
	require.Contains(t, wSub.Body.String(), `"is_main":false`)
	require.Contains(t, wSub.Body.String(), `"tenant_id":42`)
	require.Contains(t, wSub.Body.String(), `"main_user_ok":false`)
	require.Contains(t, wSub.Body.String(), `"subsite_user_ok":true`)

	// Turning off subsites_enabled rejects known subsite domain with 404.
	settingRepo.values["subsites_enabled"] = "false"
	wOff := httptest.NewRecorder()
	reqOff := httptest.NewRequest(http.MethodGet, "https://b.example.com/probe", nil)
	reqOff.Host = "b.example.com"
	r.ServeHTTP(wOff, reqOff)
	require.Equal(t, http.StatusNotFound, wOff.Code)
}
