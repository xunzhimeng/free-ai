//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type rankingHandlerRepoStub struct {
	service.UsageLogRepository
	entries []service.SiteRankingSnapshotEntry
}

func (r *rankingHandlerRepoStub) QueryTenantUserRankingSnapshot(_ context.Context, _ *int64, _, _ time.Time) ([]service.SiteRankingSnapshotEntry, error) {
	return r.entries, nil
}

func TestRankingHandler_GetRankings(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := &rankingHandlerRepoStub{
		entries: []service.SiteRankingSnapshotEntry{
			{UserID: 5, Username: "topuser", Email: "top@example.com", ActualCost: 42.5, Requests: 120, Tokens: 80000},
			{UserID: 9, Username: "viewer", Email: "viewer@example.com", ActualCost: 12.0, Requests: 30, Tokens: 15000},
		},
	}
	svc := service.NewRankingService(repo, nil)
	h := NewRankingHandler(svc)

	router := gin.New()
	router.GET("/api/v1/admin/rankings", func(c *gin.Context) {
		if role := c.GetHeader("X-Test-Role"); role != "" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 9})
			c.Set(string(middleware.ContextKeyUserRole), role)
		}
		c.Next()
	}, h.GetRankings)

	// 1. Unauthenticated -> 401
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/rankings", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// 2. Non-admin regular user & observer -> 403 Forbidden
	for _, forbiddenRole := range []string{service.RoleUser, service.RoleObserver} {
		w = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/rankings", nil)
		req.Header.Set("X-Test-Role", forbiddenRole)
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusForbidden, w.Code, "role %s must not access overall rankings", forbiddenRole)
	}

	// 3. Invalid limit -> 400
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/rankings?limit=-1", nil)
	req.Header.Set("X-Test-Role", service.RoleAdmin)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)

	// 4. Invalid period -> 400
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/rankings?period=all", nil)
	req.Header.Set("X-Test-Role", service.RoleAdmin)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)

	// 5. Valid default period=month for admin -> 200 with full admin fields
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/rankings", nil)
	req.Header.Set("X-Test-Role", service.RoleAdmin)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Code int                          `json:"code"`
		Data service.SiteRankingsResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, "month", body.Data.Period)
	require.Equal(t, []string{"today", "yesterday", "week", "month"}, body.Data.AvailablePeriods)
	require.Equal(t, 2, body.Data.TotalParticipants)
	require.NotNil(t, body.Data.Me.Rank)
	require.Equal(t, 2, *body.Data.Me.Rank)
	require.Len(t, body.Data.Items, 2)
	require.Equal(t, int64(5), body.Data.Items[0].UserID)
	require.Equal(t, "topuser", body.Data.Items[0].Username)
	require.Equal(t, "top@example.com", body.Data.Items[0].Email)
	require.Equal(t, "topuser", body.Data.Items[0].DisplayName)
	require.True(t, body.Data.Items[1].IsMe)
}
