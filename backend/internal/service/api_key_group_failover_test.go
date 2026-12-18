package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type countingGroupRouterStub struct {
	avail  map[int64]APIKeyGroupAvailability
	probed []int64
}

func (s *countingGroupRouterStub) ProbeAPIKeyGroup(_ context.Context, group *Group, _, _ string) (APIKeyGroupAvailability, error) {
	s.probed = append(s.probed, group.ID)
	return s.avail[group.ID], nil
}

func TestAPIKeyOrderedGroupFailoverCooldownAndAutoRecovery(t *testing.T) {
	now := time.Date(2026, 12, 18, 19, 30, 0, 0, time.UTC)
	health := NewAPIKeyGroupHealth()
	health.now = func() time.Time { return now }

	primary := int64(10)
	groups := map[int64]*Group{
		10: {ID: 10, Status: StatusActive, RateMultiplier: 0.075},
		20: {ID: 20, Status: StatusActive, RateMultiplier: 0.055},
		30: {ID: 30, Status: StatusActive, RateMultiplier: 0.040},
	}
	key := &APIKey{
		ID:       99,
		UserID:   7,
		GroupID:  &primary,
		GroupIDs: []int64{10, 20, 30},
		Group:    groups[10],
		User:     &User{ID: 7, Balance: 100},
	}
	router := &countingGroupRouterStub{
		avail: map[int64]APIKeyGroupAvailability{
			10: {Available: true},
			20: {Available: true},
			30: {Available: true},
		},
	}
	svc := &APIKeyService{
		groupRepo:   multiGroupRepoStub{groups: groups},
		groupRouter: router,
		groupHealth: health,
	}

	// 1. Always picks 1st group (10) even though 20 and 30 are cheaper, without probing 20/30.
	got, err := svc.SelectRequestGroup(context.Background(), key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(10), *got.GroupID)
	require.Equal(t, []int64{10}, router.probed)

	// 2. Recording failure on group 10 puts (10, gpt-5.4) into 60s cooldown -> immediately skips to group 20 without probing 10.
	svc.RecordAPIKeyGroupFailure(10, "gpt-5.4")
	require.True(t, health.IsCooling(10, "gpt-5.4"))
	require.False(t, health.IsCooling(10, "other-model"), "cooldown is model-scoped")

	router.probed = nil
	got, err = svc.SelectRequestGroup(context.Background(), key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(20), *got.GroupID)
	require.Equal(t, []int64{20}, router.probed)

	// 3. After 60s cooldown expires, exactly one caller probes group 10 while concurrent callers stay on group 20.
	now = now.Add(61 * time.Second)
	gotProbe, err := svc.SelectRequestGroup(context.Background(), key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(10), *gotProbe.GroupID)

	gotConcurrent, err := svc.SelectRequestGroup(context.Background(), key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(20), *gotConcurrent.GroupID, "concurrent requests must not stampede half-open group 10")

	// 4. Probe failure escalates cooldown to 120s.
	svc.RecordAPIKeyGroupFailure(10, "gpt-5.4")
	now = now.Add(90 * time.Second)
	gotStillCooling, err := svc.SelectRequestGroup(context.Background(), key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(20), *gotStillCooling.GroupID)

	// 5. After 120s expires and probe succeeds, cooldown clears and traffic returns to group 10.
	now = now.Add(35 * time.Second)
	gotProbe2, err := svc.SelectRequestGroup(context.Background(), key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(10), *gotProbe2.GroupID)
	svc.RecordAPIKeyGroupSuccess(10, "gpt-5.4")
	require.False(t, health.IsCooling(10, "gpt-5.4"))

	gotRecovered, err := svc.SelectRequestGroup(context.Background(), key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(10), *gotRecovered.GroupID)
}

func TestAPIKeyOrderedGroupFailoverNeverFailsClosedWhenAllCoolingAndRespectsExclusions(t *testing.T) {
	now := time.Date(2026, 12, 18, 19, 30, 0, 0, time.UTC)
	health := NewAPIKeyGroupHealth()
	health.now = func() time.Time { return now }

	primary := int64(1)
	groups := map[int64]*Group{
		1: {ID: 1, Status: StatusActive, RateMultiplier: 1},
		2: {ID: 2, Status: StatusActive, RateMultiplier: 2},
	}
	key := &APIKey{ID: 1, UserID: 7, GroupID: &primary, GroupIDs: []int64{1, 2}, Group: groups[1], User: &User{ID: 7, Balance: 100}}
	svc := &APIKeyService{
		groupRepo:   multiGroupRepoStub{groups: groups},
		groupRouter: multiGroupRouterStub{1: {Available: true}, 2: {Available: true}},
		groupHealth: health,
	}

	// Both groups cooling: must still fall back in configured order (group 1 first).
	svc.RecordAPIKeyGroupFailure(1, "gpt-5.4")
	svc.RecordAPIKeyGroupFailure(2, "gpt-5.4")
	got, err := svc.SelectRequestGroup(context.Background(), key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(1), *got.GroupID)

	// In-request exclusion of group 1 forces selection of group 2 and updates HasMoreGroups.
	state := &GroupFailoverState{}
	ctx := WithGroupFailoverState(context.Background(), state)
	got, err = svc.SelectRequestGroup(ctx, key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(1), *got.GroupID)
	require.True(t, state.HasMoreGroups)

	state.Exclude(1)
	got, err = svc.SelectRequestGroup(ctx, key, []string{"gpt-5.4"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.Equal(t, int64(2), *got.GroupID)
	require.False(t, state.HasMoreGroups)
}

func TestAPIKeyGroupHealth_ProbeLeaseTokenPreventsStaleRelease(t *testing.T) {
	now := time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)
	health := NewAPIKeyGroupHealth()
	health.now = func() time.Time { return now }

	health.RecordFailure(1, "gpt-5.4")
	now = now.Add(61 * time.Second)

	cooling1, token1 := health.TryUse(1, "gpt-5.4")
	require.False(t, cooling1)
	require.NotZero(t, token1)

	// Probe 1 times out (>15s); probe 2 takes over the half-open lease.
	now = now.Add(20 * time.Second)
	cooling2, token2 := health.TryUse(1, "gpt-5.4")
	require.False(t, cooling2)
	require.NotZero(t, token2)
	require.NotEqual(t, token1, token2)

	// Stale release with token1 must NOT clear token2's active lease.
	health.ReleaseProbe(1, "gpt-5.4", token1)
	require.True(t, health.IsCooling(1, "gpt-5.4"), "token2 lease must remain active")

	// Releasing with current token2 clears the lease cleanly.
	health.ReleaseProbe(1, "gpt-5.4", token2)
	require.False(t, health.IsCooling(1, "gpt-5.4"))
}
