package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestNewDashboardCacheKeyPrefix(t *testing.T) {
	cache := NewDashboardCache(nil, &config.Config{
		Dashboard: config.DashboardCacheConfig{
			KeyPrefix: "prod",
		},
	})
	impl, ok := cache.(*dashboardCache)
	require.True(t, ok)
	require.Equal(t, "prod:", impl.keyPrefix)

	cache = NewDashboardCache(nil, &config.Config{
		Dashboard: config.DashboardCacheConfig{
			KeyPrefix: "staging:",
		},
	})
	impl, ok = cache.(*dashboardCache)
	require.True(t, ok)
	require.Equal(t, "staging:", impl.keyPrefix)
}

func TestDashboardCacheBuildKeyByAdminSubsiteScope(t *testing.T) {
	cache := NewDashboardCache(nil, &config.Config{
		Dashboard: config.DashboardCacheConfig{KeyPrefix: "sub2api:"},
	}).(*dashboardCache)

	require.Equal(t, "sub2api:dashboard:stats:v1", cache.buildKey(context.Background()))
	require.Equal(t, "sub2api:dashboard:stats:v1", cache.buildKey(
		service.WithAdminSubsiteScope(context.Background(), service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeAll}),
	))
	require.Equal(t, "sub2api:dashboard:stats:v1:main", cache.buildKey(
		service.WithAdminSubsiteScope(context.Background(), service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeMain}),
	))
	require.Equal(t, "sub2api:dashboard:stats:v1:subsite:42", cache.buildKey(
		service.WithAdminSubsiteScope(context.Background(), service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeSubsite, SubsiteID: 42}),
	))
}
