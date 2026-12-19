package service

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type ownedSlotTestCache struct {
	mu sync.Mutex

	accounts     map[string]struct{}
	users        map[string]struct{}
	apiKeys      map[string]struct{}
	releaseCalls []string
	onRelease    func(kind, id int64, requestID string)
	onRefresh    func(ctx context.Context, kind string, id int64, requestID string)
	releaseErr   error
	waitCounts   map[int64]int
}

func newOwnedSlotTestCache() *ownedSlotTestCache {
	return &ownedSlotTestCache{
		accounts:   make(map[string]struct{}),
		users:      make(map[string]struct{}),
		apiKeys:    make(map[string]struct{}),
		waitCounts: make(map[int64]int),
	}
}

func slotMemberKey(id int64, requestID string) string {
	return fmt.Sprintf("%d:%s", id, requestID)
}

func (c *ownedSlotTestCache) AcquireAccountSlot(ctx context.Context, accountID int64, _ int, requestID string) (bool, error) {
	c.mu.Lock()
	hook := c.onRefresh
	c.accounts[slotMemberKey(accountID, requestID)] = struct{}{}
	c.mu.Unlock()
	if hook != nil {
		hook(ctx, "account", accountID, requestID)
	}
	return true, nil
}

func (c *ownedSlotTestCache) ReleaseAccountSlot(_ context.Context, accountID int64, requestID string) error {
	c.mu.Lock()
	c.releaseCalls = append(c.releaseCalls, "account:"+slotMemberKey(accountID, requestID))
	hook := c.onRelease
	err := c.releaseErr
	if err == nil {
		delete(c.accounts, slotMemberKey(accountID, requestID))
	}
	c.mu.Unlock()
	if hook != nil {
		hook(int64(ownedSlotAccount), accountID, requestID)
	}
	return err
}

func (c *ownedSlotTestCache) GetAccountConcurrency(context.Context, int64) (int, error) {
	return 0, nil
}
func (c *ownedSlotTestCache) GetAccountConcurrencyBatch(context.Context, []int64) (map[int64]int, error) {
	return nil, nil
}
func (c *ownedSlotTestCache) IncrementAccountWaitCount(context.Context, int64, int) (bool, error) {
	return true, nil
}
func (c *ownedSlotTestCache) DecrementAccountWaitCount(context.Context, int64) error { return nil }
func (c *ownedSlotTestCache) GetAccountWaitingCount(_ context.Context, id int64) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.waitCounts[id], nil
}

func (c *ownedSlotTestCache) AcquireUserSlot(_ context.Context, userID int64, _ int, requestID string) (bool, error) {
	c.mu.Lock()
	c.users[slotMemberKey(userID, requestID)] = struct{}{}
	c.mu.Unlock()
	return true, nil
}

func (c *ownedSlotTestCache) ReleaseUserSlot(_ context.Context, userID int64, requestID string) error {
	c.mu.Lock()
	c.releaseCalls = append(c.releaseCalls, "user:"+slotMemberKey(userID, requestID))
	hook := c.onRelease
	err := c.releaseErr
	if err == nil {
		delete(c.users, slotMemberKey(userID, requestID))
	}
	c.mu.Unlock()
	if hook != nil {
		hook(int64(ownedSlotUser), userID, requestID)
	}
	return err
}

func (c *ownedSlotTestCache) TrackUserSlot(_ context.Context, userID int64, requestID string) error {
	c.mu.Lock()
	c.users[slotMemberKey(userID, requestID)] = struct{}{}
	c.mu.Unlock()
	return nil
}

func (c *ownedSlotTestCache) ReleaseTrackedUserSlot(_ context.Context, userID int64, requestID string) error {
	c.mu.Lock()
	c.releaseCalls = append(c.releaseCalls, "tracked_user:"+slotMemberKey(userID, requestID))
	hook := c.onRelease
	err := c.releaseErr
	if err == nil {
		delete(c.users, slotMemberKey(userID, requestID))
	}
	c.mu.Unlock()
	if hook != nil {
		hook(int64(ownedSlotTrackedUser), userID, requestID)
	}
	return err
}

func (c *ownedSlotTestCache) GetUserConcurrency(context.Context, int64) (int, error) { return 0, nil }
func (c *ownedSlotTestCache) IncrementWaitCount(context.Context, int64, int) (bool, error) {
	return true, nil
}
func (c *ownedSlotTestCache) DecrementWaitCount(context.Context, int64) error { return nil }
func (c *ownedSlotTestCache) GetAccountsLoadBatch(context.Context, []AccountWithConcurrency) (map[int64]*AccountLoadInfo, error) {
	return nil, nil
}
func (c *ownedSlotTestCache) GetUsersLoadBatch(context.Context, []UserWithConcurrency) (map[int64]*UserLoadInfo, error) {
	return nil, nil
}
func (c *ownedSlotTestCache) CleanupExpiredAccountSlots(context.Context, int64) error { return nil }
func (c *ownedSlotTestCache) CleanupExpiredAccountSlotKeys(context.Context) error       { return nil }
func (c *ownedSlotTestCache) CleanupStaleProcessSlots(context.Context, string) error    { return nil }

func (c *ownedSlotTestCache) TrackAPIKeySlot(_ context.Context, apiKeyID int64, requestID string) error {
	c.mu.Lock()
	c.apiKeys[slotMemberKey(apiKeyID, requestID)] = struct{}{}
	c.mu.Unlock()
	return nil
}

func (c *ownedSlotTestCache) AcquireAPIKeySlot(_ context.Context, apiKeyID int64, _ int, requestID string) (bool, error) {
	c.mu.Lock()
	c.apiKeys[slotMemberKey(apiKeyID, requestID)] = struct{}{}
	c.mu.Unlock()
	return true, nil
}

func (c *ownedSlotTestCache) AcquireAPIKeySlotWithTime(ctx context.Context, apiKeyID int64, maxConcurrency int, requestID string) (bool, int64, error) {
	acquired, err := c.AcquireAPIKeySlot(ctx, apiKeyID, maxConcurrency, requestID)
	return acquired, time.Now().UnixMilli(), err
}

func (c *ownedSlotTestCache) AdvanceAPIKeyQueue(context.Context, int64, string, APIKeyQueueMode, int64, int, int) (APIKeyQueueOutcome, error) {
	return APIKeyQueueOutcomeAcquired, nil
}

func (c *ownedSlotTestCache) AbortAPIKeyQueueAttempt(context.Context, int64, string, int64, bool) error {
	return nil
}

func (c *ownedSlotTestCache) GetAPIKeyQueueStats(context.Context, int64) (int, int, error) {
	return 0, 0, nil
}

func (c *ownedSlotTestCache) GetAPIKeyQueueStatsBatch(context.Context, []int64) (map[int64]APIKeyQueueCounts, error) {
	return nil, nil
}

func (c *ownedSlotTestCache) ReleaseAPIKeySlot(_ context.Context, apiKeyID int64, requestID string) error {
	c.mu.Lock()
	c.releaseCalls = append(c.releaseCalls, "api_key:"+slotMemberKey(apiKeyID, requestID))
	hook := c.onRelease
	err := c.releaseErr
	if err == nil {
		delete(c.apiKeys, slotMemberKey(apiKeyID, requestID))
	}
	c.mu.Unlock()
	if hook != nil {
		hook(int64(ownedSlotAPIKey), apiKeyID, requestID)
	}
	return err
}

func (c *ownedSlotTestCache) RefreshAPIKeySlot(context.Context, int64, string) (bool, error) {
	return true, nil
}
func (c *ownedSlotTestCache) APIKeySlotTTL() time.Duration             { return 60 * time.Second }
func (c *ownedSlotTestCache) APIKeySlotRefreshInterval() time.Duration { return 20 * time.Second }
func (c *ownedSlotTestCache) GetAPIKeyConcurrencyBatch(context.Context, []int64) (map[int64]int, error) {
	return nil, nil
}

func (c *ownedSlotTestCache) snapshotReleaseCalls() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.releaseCalls...)
}

func TestReleaseOwnedSlots_NilAndEmptyNoOp(t *testing.T) {
	var nilSvc *ConcurrencyService
	require.NotPanics(t, func() {
		nilSvc.ReleaseOwnedSlots(context.Background())
		nilSvc.ReleaseOwnedSlots(nil)
	})

	nilCacheSvc := NewConcurrencyService(nil)
	require.NotPanics(t, func() {
		nilCacheSvc.ReleaseOwnedSlots(context.Background())
	})

	cache := newOwnedSlotTestCache()
	svc := NewConcurrencyService(cache)
	svc.ReleaseOwnedSlots(context.Background())
	require.Empty(t, cache.snapshotReleaseCalls())
}

func TestReleaseOwnedSlots_NormalReleaseUnregistersAllKinds(t *testing.T) {
	cache := newOwnedSlotTestCache()
	svc := NewConcurrencyService(cache)
	svc.SetAPIKeyQueuePolicy(APIKeyQueuePolicy{MaxWaiting: 5, Timeout: 5 * time.Second})

	acct, err := svc.AcquireAccountSlot(context.Background(), 10, 2)
	require.NoError(t, err)
	require.True(t, acct.Acquired)
	acct.ReleaseFunc()

	user, err := svc.AcquireUserSlot(context.Background(), 20, 2)
	require.NoError(t, err)
	require.True(t, user.Acquired)
	user.ReleaseFunc()

	trackedUser, err := svc.AcquireUserSlot(context.Background(), 21, 0)
	require.NoError(t, err)
	require.True(t, trackedUser.Acquired)
	trackedUser.ReleaseFunc()

	_, statsKeyRelease, _ := svc.TrackAPIKeySlotOwned(context.Background(), 30)
	statsKeyRelease()

	ownerCtx, cancelOwner := WithAPIKeyAdmissionOwner(context.Background())
	defer cancelOwner()

	enforcedKey, err := svc.AcquireAPIKeySlot(ownerCtx, 31, 2)
	require.NoError(t, err)
	require.True(t, enforcedKey.Acquired)
	enforcedKey.ReleaseFunc()

	reservation, err := svc.ReserveAPIKeySlotWithWait(ownerCtx, 32, 2)
	require.NoError(t, err)
	require.NotNil(t, reservation)
	reservation.Release()

	beforeShutdown := len(cache.snapshotReleaseCalls())
	require.Equal(t, 6, beforeShutdown)

	svc.ReleaseOwnedSlots(context.Background())
	require.Len(t, cache.snapshotReleaseCalls(), beforeShutdown, "normally released slots must not be released again on shutdown")
}

func TestReleaseOwnedSlots_ReleasesOnlyOwnedAndPreservesPeerSlots(t *testing.T) {
	cache := newOwnedSlotTestCache()
	// Seed peer slots and wait counter that this process does NOT own.
	cache.accounts[slotMemberKey(10, "peer-acct-1")] = struct{}{}
	cache.users[slotMemberKey(20, "peer-user-1")] = struct{}{}
	cache.users[slotMemberKey(21, "peer-tracked-1")] = struct{}{}
	cache.apiKeys[slotMemberKey(30, "peer-key-1")] = struct{}{}
	cache.waitCounts[10] = 3

	svc := NewConcurrencyService(cache)
	svc.SetAPIKeyQueuePolicy(APIKeyQueuePolicy{MaxWaiting: 5, Timeout: 5 * time.Second})

	acct, err := svc.AcquireAccountSlot(context.Background(), 10, 5)
	require.NoError(t, err)
	require.True(t, acct.Acquired)

	user, err := svc.AcquireUserSlot(context.Background(), 20, 5)
	require.NoError(t, err)
	require.True(t, user.Acquired)

	trackedUser, err := svc.AcquireUserSlot(context.Background(), 21, 0)
	require.NoError(t, err)
	require.True(t, trackedUser.Acquired)

	statsReqID, _, _ := svc.TrackAPIKeySlotOwned(context.Background(), 30)
	require.NotEmpty(t, statsReqID)

	ownerCtx, cancelOwner := WithAPIKeyAdmissionOwner(context.Background())
	defer cancelOwner()

	enforcedKey, err := svc.AcquireAPIKeySlot(ownerCtx, 31, 2)
	require.NoError(t, err)
	require.True(t, enforcedKey.Acquired)

	reservation, err := svc.ReserveAPIKeySlotWithWait(ownerCtx, 32, 2)
	require.NoError(t, err)
	require.NotNil(t, reservation)

	// Nil context fallback + shutdown release.
	svc.ReleaseOwnedSlots(nil)

	cache.mu.Lock()
	defer cache.mu.Unlock()
	require.Equal(t, map[string]struct{}{slotMemberKey(10, "peer-acct-1"): {}}, cache.accounts)
	require.Equal(t, map[string]struct{}{
		slotMemberKey(20, "peer-user-1"):    {},
		slotMemberKey(21, "peer-tracked-1"): {},
	}, cache.users)
	require.Equal(t, map[string]struct{}{slotMemberKey(30, "peer-key-1"): {}}, cache.apiKeys)
	require.Equal(t, 3, cache.waitCounts[10], "wait counters must never be touched")
	require.Len(t, cache.releaseCalls, 6)
}

func TestReleaseOwnedSlots_IdempotentAndDoubleReleaseSafe(t *testing.T) {
	cache := newOwnedSlotTestCache()
	svc := NewConcurrencyService(cache)

	acct, err := svc.AcquireAccountSlot(context.Background(), 10, 2)
	require.NoError(t, err)

	ownerCtx, cancelOwner := WithAPIKeyAdmissionOwner(context.Background())
	defer cancelOwner()
	enforcedKey, err := svc.AcquireAPIKeySlot(ownerCtx, 31, 2)
	require.NoError(t, err)

	svc.ReleaseOwnedSlots(context.Background())
	require.Len(t, cache.snapshotReleaseCalls(), 2)

	// Second shutdown release is a pure no-op.
	svc.ReleaseOwnedSlots(context.Background())
	require.Len(t, cache.snapshotReleaseCalls(), 2)

	// Calling original ReleaseFunc afterwards must remain safe and not panic.
	require.NotPanics(t, func() {
		acct.ReleaseFunc()
		enforcedKey.ReleaseFunc()
	})
}

func TestReleaseOwnedSlots_PausedAndConsumedAPIKeySlotsUnregistered(t *testing.T) {
	cache := newOwnedSlotTestCache()
	svc := NewConcurrencyService(cache)
	svc.SetAPIKeyQueuePolicy(APIKeyQueuePolicy{MaxWaiting: 5, Timeout: 5 * time.Second})

	statsID, _, statsPause := svc.TrackAPIKeySlotOwned(context.Background(), 40)
	require.NotEmpty(t, statsID)
	statsPause()

	ownerCtx, cancelOwner := WithAPIKeyAdmissionOwner(context.Background())
	defer cancelOwner()

	pausedRes, err := svc.ReserveAPIKeySlotWithWait(ownerCtx, 41, 2)
	require.NoError(t, err)
	pausedRes.PauseRenewal()

	consumedRes, err := svc.ReserveAPIKeySlotWithWait(ownerCtx, 42, 2)
	require.NoError(t, err)
	consumedRes.Consume()

	svc.ReleaseOwnedSlots(context.Background())
	require.Empty(t, cache.snapshotReleaseCalls(), "paused/transferred members must not be deleted on shutdown")

	// The paused members remain untouched in the cache stub (simulating Live transfer ownership).
	cache.mu.Lock()
	_, statsPresent := cache.apiKeys[slotMemberKey(40, statsID)]
	_, pausedPresent := cache.apiKeys[slotMemberKey(41, pausedRes.RequestID())]
	cache.mu.Unlock()
	require.True(t, statsPresent)
	require.True(t, pausedPresent)
}

func TestReleaseOwnedSlots_StopsDrainingRenewalBeforeDelete(t *testing.T) {
	cache := newOwnedSlotTestCache()
	var refreshed atomic.Int64
	cache.onRefresh = func(_ context.Context, _ string, _ int64, _ string) {
		refreshed.Add(1)
	}
	svc := NewConcurrencyService(cache)
	ctx := WithDrainingSlotTTL(context.Background(), 60*time.Millisecond)

	acct, err := svc.AcquireAccountSlot(ctx, 50, 2)
	require.NoError(t, err)
	require.True(t, acct.Acquired)

	require.Eventually(t, func() bool {
		return refreshed.Load() >= 1
	}, time.Second, 5*time.Millisecond)

	svc.ReleaseOwnedSlots(context.Background())

	// Give any leaked ticker a chance to fire; none should recreate the slot.
	time.Sleep(80 * time.Millisecond)

	cache.mu.Lock()
	_, stillPresent := cache.accounts[slotMemberKey(50, acct.RequestID)]
	cache.mu.Unlock()
	require.False(t, stillPresent, "draining renewal must be stopped before deleting the slot")
}

func TestReleaseOwnedSlots_DoesNotHoldMutexAcrossIO(t *testing.T) {
	cache := newOwnedSlotTestCache()
	entered := make(chan struct{}, 1)
	proceed := make(chan struct{})
	cache.onRelease = func(_, _ int64, _ string) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-proceed
	}

	svc := NewConcurrencyService(cache)
	acct, err := svc.AcquireAccountSlot(context.Background(), 60, 2)
	require.NoError(t, err)

	releaseDone := make(chan struct{})
	go func() {
		defer close(releaseDone)
		svc.ReleaseOwnedSlots(context.Background())
	}()

	<-entered

	// While Redis release I/O is blocked, registering/unregistering another slot must not block.
	otherDone := make(chan struct{})
	go func() {
		defer close(otherDone)
		other, otherErr := svc.AcquireAccountSlot(context.Background(), 61, 2)
		require.NoError(t, otherErr)
		require.NotEmpty(t, other.RequestID)
		svc.unregisterOwnedSlot(ownedSlotKey{kind: ownedSlotAccount, id: 61, requestID: other.RequestID})
	}()

	select {
	case <-otherDone:
	case <-time.After(time.Second):
		close(proceed)
		t.Fatal("ownedSlotsMu was held across Redis release I/O")
	}

	close(proceed)
	<-releaseDone
	require.NotEmpty(t, acct.RequestID)
}

func TestReleaseOwnedSlots_ZeroValueServiceAndCanceledContext(t *testing.T) {
	cache := newOwnedSlotTestCache()
	svc := &ConcurrencyService{cache: cache}

	acct, err := svc.AcquireAccountSlot(context.Background(), 70, 2)
	require.NoError(t, err)
	require.True(t, acct.Acquired)

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	svc.ReleaseOwnedSlots(canceledCtx)
	require.Empty(t, cache.snapshotReleaseCalls(), "already-canceled context should abort before issuing Redis releases")
}

func TestReleaseOwnedSlots_ConcurrentAcquireReleaseShutdown(t *testing.T) {
	cache := newOwnedSlotTestCache()
	svc := NewConcurrencyService(cache)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				res, err := svc.AcquireAccountSlot(context.Background(), int64(100+worker), 10)
				require.NoError(t, err)
				if j%2 == 0 {
					res.ReleaseFunc()
				}
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 5; i++ {
			svc.ReleaseOwnedSlots(context.Background())
			time.Sleep(time.Millisecond)
		}
	}()
	wg.Wait()
	svc.ReleaseOwnedSlots(context.Background())

	cache.mu.Lock()
	remaining := len(cache.accounts)
	cache.mu.Unlock()
	require.Zero(t, remaining)
}
