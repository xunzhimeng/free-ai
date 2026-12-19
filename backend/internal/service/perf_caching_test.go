package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

type stubDashboardQueryCache struct {
	mu   sync.Mutex
	data map[string]string
	gets int
	sets int
}

func (c *stubDashboardQueryCache) GetDashboardStats(context.Context) (string, error) {
	return "", ErrDashboardStatsCacheMiss
}
func (c *stubDashboardQueryCache) SetDashboardStats(context.Context, string, time.Duration) error {
	return nil
}
func (c *stubDashboardQueryCache) DeleteDashboardStats(context.Context) error {
	return nil
}
func (c *stubDashboardQueryCache) GetJSON(_ context.Context, key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gets++
	v, ok := c.data[key]
	if !ok {
		return "", ErrDashboardStatsCacheMiss
	}
	return v, nil
}
func (c *stubDashboardQueryCache) SetJSON(_ context.Context, key, data string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sets++
	if c.data == nil {
		c.data = make(map[string]string)
	}
	c.data[key] = data
	return nil
}

type countingUsageRepo struct {
	UsageLogRepository
	userTrendCalls atomic.Int32
	apiTrendCalls  atomic.Int32
	userDashCalls  atomic.Int32
	keyDashCalls   atomic.Int32
}

func (r *countingUsageRepo) GetUserUsageTrend(context.Context, time.Time, time.Time, string, int, string) ([]usagestats.UserUsageTrendPoint, error) {
	r.userTrendCalls.Add(1)
	return []usagestats.UserUsageTrendPoint{{Date: "2026-09-01", UserID: 1, Requests: 4}}, nil
}
func (r *countingUsageRepo) GetAPIKeyUsageTrend(context.Context, time.Time, time.Time, string, int) ([]usagestats.APIKeyUsageTrendPoint, error) {
	r.apiTrendCalls.Add(1)
	return []usagestats.APIKeyUsageTrendPoint{{Date: "2026-09-01", APIKeyID: 2, Requests: 3}}, nil
}
func (r *countingUsageRepo) GetUserDashboardStats(context.Context, int64) (*usagestats.UserDashboardStats, error) {
	r.userDashCalls.Add(1)
	return &usagestats.UserDashboardStats{
		TotalRequests: 10,
		ByPlatform:    []usagestats.PlatformDashboardStats{{Platform: "openai", TotalRequests: 10}},
	}, nil
}
func (r *countingUsageRepo) GetAPIKeyDashboardStats(context.Context, int64) (*usagestats.UserDashboardStats, error) {
	r.keyDashCalls.Add(1)
	return &usagestats.UserDashboardStats{TotalRequests: 7}, nil
}

func TestDashboardService_QueryCacheHit(t *testing.T) {
	repo := &countingUsageRepo{}
	cache := &stubDashboardQueryCache{}
	svc := NewDashboardService(repo, nil, cache, nil)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	first, err := svc.GetUserUsageTrend(context.Background(), start, end, "day", 10, "tokens")
	require.NoError(t, err)
	second, err := svc.GetUserUsageTrend(context.Background(), start, end, "day", 10, "tokens")
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.EqualValues(t, 1, repo.userTrendCalls.Load())

	_, err = svc.GetAPIKeyUsageTrend(context.Background(), start, end, "day", 10)
	require.NoError(t, err)
	_, err = svc.GetAPIKeyUsageTrend(context.Background(), start, end, "day", 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, repo.apiTrendCalls.Load())
}

func TestUsageService_DashboardStatsLocalCacheAndClone(t *testing.T) {
	repo := &countingUsageRepo{}
	svc := &UsageService{usageRepo: repo}

	s1, err := svc.GetUserDashboardStats(context.Background(), 42)
	require.NoError(t, err)
	s1.ByPlatform[0].Platform = "mutated"
	s2, err := svc.GetUserDashboardStats(context.Background(), 42)
	require.NoError(t, err)
	require.Equal(t, "openai", s2.ByPlatform[0].Platform)
	require.EqualValues(t, 1, repo.userDashCalls.Load())

	k1, err := svc.GetAPIKeyDashboardStats(context.Background(), 99)
	require.NoError(t, err)
	k2, err := svc.GetAPIKeyDashboardStats(context.Background(), 99)
	require.NoError(t, err)
	require.Equal(t, k1.TotalRequests, k2.TotalRequests)
	require.EqualValues(t, 1, repo.keyDashCalls.Load())
}

type countingSettingRepo struct {
	SettingRepository
	values map[string]string
	err    error
	calls  atomic.Int32
}

func (r *countingSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	r.calls.Add(1)
	if r.err != nil {
		return "", r.err
	}
	v, ok := r.values[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return v, nil
}

func TestSettingService_GrokSettingsCachedAndFailClosed(t *testing.T) {
	repo := &countingSettingRepo{
		values: map[string]string{
			SettingKeyGrokDefaultBaseURLMode:    GrokDefaultBaseURLModeAPI,
			SettingKeyGrokVideoSourceURLEnabled: "true",
		},
	}
	svc := &SettingService{settingRepo: repo}
	require.Equal(t, GrokDefaultBaseURLModeAPI, svc.GetGrokDefaultBaseURLMode(context.Background()))
	require.Equal(t, GrokDefaultBaseURLModeAPI, svc.GetGrokDefaultBaseURLMode(context.Background()))
	require.True(t, svc.IsGrokVideoSourceURLEnabled(context.Background()))
	require.True(t, svc.IsGrokVideoSourceURLEnabled(context.Background()))
	require.EqualValues(t, 2, repo.calls.Load())

	// Lookup errors must fail closed even after a previous cache entry expires.
	svc2 := &SettingService{settingRepo: &countingSettingRepo{err: errors.New("db down")}}
	require.False(t, svc2.IsGrokVideoSourceURLEnabled(context.Background()))
}

func TestDefaultSmartOpsHiddenMenuItems_CanonicalList(t *testing.T) {
	require.Equal(t, []string{
		"/admin/lottery",
		"/admin/qqbot/overview",
		"/admin/request-captures",
		"/admin/oauth-apps",
		"/admin/ai-ops",
		"/admin/usage-discount",
		"/admin/load-balancer",
		"/admin/token-guard-v2",
		"/admin/auto-config",
		"/admin/media-generation",
		"/admin/announcements",
		"/admin/redeem",
		"/admin/promo-codes",
	}, defaultSmartOpsHiddenMenuItems())
}
