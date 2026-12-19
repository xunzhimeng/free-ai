package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUsageService_LocalCacheCheckedBeforeRedisAndPopulatedOnRedisHit(t *testing.T) {
	repo := &countingUsageRepo{}
	redisCache := &stubDashboardQueryCache{
		data: map[string]string{
			"usage:dashboard:user:7": `{"total_requests":99,"by_platform":[{"platform":"openai","total_requests":99}]}`,
		},
	}
	svc := &UsageService{usageRepo: repo}
	svc.SetStatsCache(redisCache)

	// First call misses local cache, hits Redis, and populates local cache.
	first, err := svc.GetUserDashboardStats(context.Background(), 7)
	require.NoError(t, err)
	require.EqualValues(t, 99, first.TotalRequests)
	require.Equal(t, 1, redisCache.gets)
	require.EqualValues(t, 0, repo.userDashCalls.Load())

	// Second call must hit local cache without another Redis round-trip.
	first.ByPlatform[0].Platform = "mutated"
	second, err := svc.GetUserDashboardStats(context.Background(), 7)
	require.NoError(t, err)
	require.Equal(t, "openai", second.ByPlatform[0].Platform)
	require.Equal(t, 1, redisCache.gets)
	require.EqualValues(t, 0, repo.userDashCalls.Load())
}
