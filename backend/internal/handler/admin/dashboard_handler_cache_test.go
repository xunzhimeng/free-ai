package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type dashboardUsageRepoCacheProbe struct {
	service.UsageLogRepository
	statsCalls      atomic.Int32
	trendCalls      atomic.Int32
	usersTrendCalls atomic.Int32
}

func (r *dashboardUsageRepoCacheProbe) GetDashboardStats(ctx context.Context) (*usagestats.DashboardStats, error) {
	r.statsCalls.Add(1)
	switch scope := service.AdminSubsiteScopeFromContext(ctx); scope.Kind {
	case service.AdminSubsiteScopeMain:
		return &usagestats.DashboardStats{TotalUsers: 80}, nil
	case service.AdminSubsiteScopeSubsite:
		return &usagestats.DashboardStats{TotalUsers: scope.SubsiteID}, nil
	default:
		return &usagestats.DashboardStats{TotalUsers: 100}, nil
	}
}

func (r *dashboardUsageRepoCacheProbe) GetUsageTrendWithFilters(
	ctx context.Context,
	startTime, endTime time.Time,
	granularity string,
	userID, apiKeyID, accountID, groupID int64,
	model string,
	requestType *int16,
	stream *bool,
	billingType *int8,
) ([]usagestats.TrendDataPoint, error) {
	r.trendCalls.Add(1)
	return []usagestats.TrendDataPoint{{
		Date:        "2026-03-11",
		Requests:    1,
		TotalTokens: 2,
		Cost:        3,
		ActualCost:  4,
	}}, nil
}

func (r *dashboardUsageRepoCacheProbe) GetUserUsageTrend(
	ctx context.Context,
	startTime, endTime time.Time,
	granularity string,
	limit int,
	metric string,
) ([]usagestats.UserUsageTrendPoint, error) {
	r.usersTrendCalls.Add(1)
	return []usagestats.UserUsageTrendPoint{{
		Date:       "2026-03-11",
		UserID:     1,
		Email:      "cache@test.dev",
		Requests:   2,
		Tokens:     20,
		Cost:       2,
		ActualCost: 1,
	}}, nil
}

func resetDashboardReadCachesForTest() {
	dashboardTrendCache = newSnapshotCache(30 * time.Second)
	dashboardUsersTrendCache = newSnapshotCache(30 * time.Second)
	dashboardAPIKeysTrendCache = newSnapshotCache(30 * time.Second)
	dashboardModelStatsCache = newSnapshotCache(30 * time.Second)
	dashboardGroupStatsCache = newSnapshotCache(30 * time.Second)
	dashboardSnapshotV2Cache = newSnapshotCache(30 * time.Second)
}

func TestDashboardHandler_GetUsageTrend_UsesCache(t *testing.T) {
	t.Cleanup(resetDashboardReadCachesForTest)
	resetDashboardReadCachesForTest()

	gin.SetMode(gin.TestMode)
	repo := &dashboardUsageRepoCacheProbe{}
	dashboardSvc := service.NewDashboardService(repo, nil, nil, nil)
	handler := NewDashboardHandler(dashboardSvc, nil)
	router := gin.New()
	router.GET("/admin/dashboard/trend", handler.GetUsageTrend)

	req1 := httptest.NewRequest(http.MethodGet, "/admin/dashboard/trend?start_date=2026-03-01&end_date=2026-03-07&granularity=day", nil)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusOK, rec1.Code)
	require.Equal(t, "miss", rec1.Header().Get("X-Snapshot-Cache"))

	req2 := httptest.NewRequest(http.MethodGet, "/admin/dashboard/trend?start_date=2026-03-01&end_date=2026-03-07&granularity=day", nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code)
	require.Equal(t, "hit", rec2.Header().Get("X-Snapshot-Cache"))
	require.Equal(t, int32(1), repo.trendCalls.Load())
}

func TestDashboardHandler_GetUserUsageTrend_UsesCache(t *testing.T) {
	t.Cleanup(resetDashboardReadCachesForTest)
	resetDashboardReadCachesForTest()

	gin.SetMode(gin.TestMode)
	repo := &dashboardUsageRepoCacheProbe{}
	dashboardSvc := service.NewDashboardService(repo, nil, nil, nil)
	handler := NewDashboardHandler(dashboardSvc, nil)
	router := gin.New()
	router.GET("/admin/dashboard/users-trend", handler.GetUserUsageTrend)

	req1 := httptest.NewRequest(http.MethodGet, "/admin/dashboard/users-trend?start_date=2026-03-01&end_date=2026-03-07&granularity=day&limit=8", nil)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusOK, rec1.Code)
	require.Equal(t, "miss", rec1.Header().Get("X-Snapshot-Cache"))

	req2 := httptest.NewRequest(http.MethodGet, "/admin/dashboard/users-trend?start_date=2026-03-01&end_date=2026-03-07&granularity=day&limit=8", nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code)
	require.Equal(t, "hit", rec2.Header().Get("X-Snapshot-Cache"))
	require.Equal(t, int32(1), repo.usersTrendCalls.Load())

	for _, tc := range []struct {
		metric, cache string
		calls         int32
	}{
		{"actual_cost", "miss", 2},
		{"actual_cost", "hit", 2},
		{"tokens", "hit", 2},
	} {
		req := httptest.NewRequest(http.MethodGet, "/admin/dashboard/users-trend?start_date=2026-03-01&end_date=2026-03-07&granularity=day&limit=8&metric="+tc.metric, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, tc.cache, rec.Header().Get("X-Snapshot-Cache"))
		require.Equal(t, tc.calls, repo.usersTrendCalls.Load())
	}
}

func TestDashboardHandler_GetSnapshotV2_AdminSubsiteScopeCacheAndVary(t *testing.T) {
	t.Cleanup(resetDashboardReadCachesForTest)
	resetDashboardReadCachesForTest()

	gin.SetMode(gin.TestMode)
	repo := &dashboardUsageRepoCacheProbe{}
	dashboardSvc := service.NewDashboardService(repo, nil, nil, nil)
	handler := NewDashboardHandler(dashboardSvc, nil)
	router := gin.New()
	router.GET("/admin/dashboard/snapshot-v2", func(c *gin.Context) {
		scope := service.ParseAdminSubsiteScope(c.GetHeader(service.AdminSubsiteScopeHeader), nil)
		c.Request = c.Request.WithContext(service.WithAdminSubsiteScope(c.Request.Context(), scope))
		handler.GetSnapshotV2(c)
	})

	call := func(scopeHeader, ifNoneMatch string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/admin/dashboard/snapshot-v2?include_stats=true&include_trend=false&include_model_stats=false", nil)
		if scopeHeader != "" {
			req.Header.Set(service.AdminSubsiteScopeHeader, scopeHeader)
		}
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	parseUsers := func(t *testing.T, body []byte) int64 {
		t.Helper()
		var env struct {
			Data struct {
				Stats struct {
					TotalUsers int64 `json:"total_users"`
				} `json:"stats"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(body, &env))
		return env.Data.Stats.TotalUsers
	}

	recAll := call("all", "")
	require.Equal(t, http.StatusOK, recAll.Code)
	require.Equal(t, "miss", recAll.Header().Get("X-Snapshot-Cache"))
	require.Contains(t, recAll.Header().Get("Vary"), service.AdminSubsiteScopeHeader)
	require.Equal(t, int64(100), parseUsers(t, recAll.Body.Bytes()))
	etagAll := recAll.Header().Get("ETag")
	require.NotEmpty(t, etagAll)

	recMain := call("main", "")
	require.Equal(t, http.StatusOK, recMain.Code)
	require.Equal(t, "miss", recMain.Header().Get("X-Snapshot-Cache"))
	require.Contains(t, recMain.Header().Get("Vary"), service.AdminSubsiteScopeHeader)
	require.Equal(t, int64(80), parseUsers(t, recMain.Body.Bytes()))
	etagMain := recMain.Header().Get("ETag")
	require.NotEqual(t, etagAll, etagMain)

	recSub7 := call("7", "")
	require.Equal(t, http.StatusOK, recSub7.Code)
	require.Equal(t, "miss", recSub7.Header().Get("X-Snapshot-Cache"))
	require.Equal(t, int64(7), parseUsers(t, recSub7.Body.Bytes()))
	etagSub7 := recSub7.Header().Get("ETag")
	require.NotEqual(t, etagMain, etagSub7)

	// Passing "all" ETag with "main" scope must NOT 304; passing "main" ETag with "main" scope DOES 304.
	recMismatch := call("main", etagAll)
	require.Equal(t, http.StatusOK, recMismatch.Code)
	require.Equal(t, "hit", recMismatch.Header().Get("X-Snapshot-Cache"))
	require.Equal(t, int64(80), parseUsers(t, recMismatch.Body.Bytes()))

	recNotModified := call("main", etagMain)
	require.Equal(t, http.StatusNotModified, recNotModified.Code)
	require.Equal(t, int32(3), repo.statsCalls.Load())
}
