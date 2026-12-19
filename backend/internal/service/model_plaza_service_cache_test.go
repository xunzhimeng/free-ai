//go:build unit

package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type stubVideoCatalogReader struct {
	fn func(context.Context) (*VideoPlazaCatalog, error)
}

func (s stubVideoCatalogReader) GetPublicVideoCatalog(ctx context.Context) (*VideoPlazaCatalog, error) {
	return s.fn(ctx)
}

func TestModelPlazaService_CacheAndSingleflight(t *testing.T) {
	var calls atomic.Int32
	var listErr atomic.Pointer[error]
	release := make(chan struct{})
	entered := make(chan struct{}, 1)

	channelRepo := &mockChannelRepository{
		listAllFn: func(ctx context.Context) ([]Channel, error) {
			n := calls.Add(1)
			if n == 1 {
				select {
				case entered <- struct{}{}:
				default:
				}
				<-release
			}
			if p := listErr.Load(); p != nil && *p != nil {
				return nil, *p
			}
			return []Channel{plazaPricedChannel(1, "ch", []int64{10}, PlatformAnthropic, "claude-sonnet")}, nil
		},
	}
	groupRepo := &stubGroupRepoForAvailable{
		activeGroups: []Group{{ID: 10, Name: "main", Platform: PlatformAnthropic, RateMultiplier: 1}},
	}

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex

	svc := NewModelPlazaService(channelRepo, groupRepo, nil, nil, nil, nil)
	svc.nowFn = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	svc.SetCacheTTL(60 * time.Second)

	// Concurrent cold requests coalesce via singleflight into one backend load.
	var wg sync.WaitGroup
	results := make([][]PlazaGroup, 4)
	errs := make([]error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = svc.ListGroups(context.Background())
		}(i)
	}
	<-entered
	close(release)
	wg.Wait()

	for i := 0; i < 4; i++ {
		require.NoError(t, errs[i])
		require.Len(t, results[i], 1)
		require.Equal(t, "claude-sonnet", results[i][0].Models[0].Name)
	}
	require.Equal(t, int32(1), calls.Load(), "concurrent callers must share one singleflight load")

	// Mutating a returned slice/pointer must not corrupt the cached entry.
	results[0][0].Name = "mutated"
	*results[0][0].Models[0].Pricing.InputPrice = 999

	cached, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Equal(t, int32(1), calls.Load(), "call within 60s TTL must hit cache")
	require.Equal(t, "main", cached[0].Name)
	require.InDelta(t, 3e-6, *cached[0].Models[0].Pricing.InputPrice, 1e-12)

	// Advancing past TTL triggers a refresh.
	nowMu.Lock()
	now = now.Add(61 * time.Second)
	nowMu.Unlock()

	refreshed, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, refreshed, 1)
	require.Equal(t, int32(2), calls.Load(), "expired cache must reload")

	// Errors are never cached.
	svc.InvalidateCache()
	boom := errors.New("db down")
	listErr.Store(&boom)
	_, err = svc.ListGroups(context.Background())
	require.ErrorIs(t, err, boom)
	require.Equal(t, int32(3), calls.Load())

	listErr.Store(nil)
	recovered, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, recovered, 1)
	require.Equal(t, int32(4), calls.Load(), "error must not populate cache")
}

func TestModelPlazaService_NewRemainsUncachedByDefault(t *testing.T) {
	var calls atomic.Int32
	channelRepo := &mockChannelRepository{
		listAllFn: func(ctx context.Context) ([]Channel, error) {
			calls.Add(1)
			return nil, nil
		},
	}
	svc := NewModelPlazaService(channelRepo, &stubGroupRepoForAvailable{}, nil, nil, nil, nil)
	_, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	_, err = svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Equal(t, int32(2), calls.Load())
}

func TestModelPlazaService_GetVideoCatalogNilAndDelegation(t *testing.T) {
	svc := NewModelPlazaService(nil, nil, nil, nil, nil, nil)
	cat, err := svc.GetVideoCatalog(context.Background())
	require.NoError(t, err)
	require.Nil(t, cat)

	want := &VideoPlazaCatalog{
		GroupID:   30,
		GroupName: "自由视频",
		Models: []VideoPlazaModel{{
			ID:            "seedance-2.5-hd-sec",
			Name:          "Seedance 2.5 · HD · 按秒",
			Family:        "Seedance 2.5",
			BillingUnit:   "second",
			StartingPrice: "0.45",
		}},
	}
	svc.SetVideoCatalogReader(stubVideoCatalogReader{
		fn: func(ctx context.Context) (*VideoPlazaCatalog, error) {
			return want, nil
		},
	})
	got, err := svc.GetVideoCatalog(context.Background())
	require.NoError(t, err)
	require.Equal(t, want, got)
}
