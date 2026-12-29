//go:build unit

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestBillingCache_ExpiringTTLPreservedAcrossDeductScript(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	ctx := context.Background()
	cache := NewBillingCache(rdb)
	expCache, ok := cache.(service.ExpiringBalanceBillingCache)
	require.True(t, ok)

	// Set balance = 12.00 with short maxTTL = 15s (shorter than 5-minute default)
	require.NoError(t, expCache.SetUserBalanceWithTTL(ctx, 88, 12.0, 15*time.Second))

	ttlBefore := mr.TTL(billingBalanceKey(88))
	require.Greater(t, ttlBefore, time.Duration(0))
	require.LessOrEqual(t, ttlBefore, 15*time.Second)

	// DeductUserBalance must preserve the shorter ~15s TTL instead of stretching it to ~5m!
	require.NoError(t, cache.DeductUserBalance(ctx, 88, 2.5))

	got, err := cache.GetUserBalance(ctx, 88)
	require.NoError(t, err)
	require.InDelta(t, 9.5, got, 1e-9)

	ttlAfter := mr.TTL(billingBalanceKey(88))
	require.Greater(t, ttlAfter, time.Duration(0))
	require.LessOrEqual(t, ttlAfter, 15*time.Second)
}
