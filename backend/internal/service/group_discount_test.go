//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/singleflight"
)

func TestGroupTimedDiscount_RuntimeResolutionAndAutoRevert(t *testing.T) {
	t.Parallel()

	baseNow := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	startsAt := baseNow.Add(-1 * time.Hour)
	expiresAt := baseNow.Add(2 * time.Hour)
	discountRate := 0.6

	g := &Group{
		ID:                     7,
		RateMultiplier:         1.0,
		DiscountEnabled:        true,
		DiscountRateMultiplier: &discountRate,
		DiscountStartsAt:       &startsAt,
		DiscountExpiresAt:      &expiresAt,
	}

	// 1. Scheduled (before starts_at): inactive, returns original rate 1.0
	beforeStart := startsAt.Add(-time.Second)
	require.False(t, g.IsDiscountActiveAt(beforeStart))
	require.InDelta(t, 1.0, g.EffectiveRateMultiplierAt(beforeStart), 1e-9)

	// 2. Active window (starts_at <= now < expires_at): returns discount rate 0.6
	require.True(t, g.IsDiscountActiveAt(baseNow))
	require.InDelta(t, 0.6, g.EffectiveRateMultiplierAt(baseNow), 1e-9)

	// 3. Exact expiry boundary (now == expires_at): auto-reverts immediately to original rate 1.0
	require.False(t, g.IsDiscountActiveAt(expiresAt))
	require.InDelta(t, 1.0, g.EffectiveRateMultiplierAt(expiresAt), 1e-9)

	// 4. Interaction with user_group_rates: takes min(user_rate, discount_rate) when active
	userHigher := 0.8
	require.InDelta(t, 0.6, g.ResolveCustomerRateMultiplier(&userHigher, baseNow), 1e-9)
	require.InDelta(t, 0.8, g.ResolveCustomerRateMultiplier(&userHigher, expiresAt), 1e-9)

	userLower := 0.45
	require.InDelta(t, 0.45, g.ResolveCustomerRateMultiplier(&userLower, baseNow), 1e-9)
	require.InDelta(t, 0.45, g.ResolveCustomerRateMultiplier(&userLower, expiresAt), 1e-9)
}

type discountUserGroupRateRepoStub struct {
	UserGroupRateRepository
	override *float64
	calls    int
}

func (r *discountUserGroupRateRepoStub) GetByUserAndGroup(_ context.Context, _, _ int64) (*float64, error) {
	r.calls++
	return r.override, nil
}

func TestUserGroupRateResolver_DoesNotStickExpiredGroupDiscount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	repo := &discountUserGroupRateRepoStub{override: nil}
	cache := gocache.New(time.Minute, time.Minute)
	resolver := newUserGroupRateResolver(repo, cache, time.Minute, &singleflight.Group{}, "test")

	now := time.Now().UTC()
	futureExp := now.Add(time.Hour)
	pastExp := now.Add(-time.Second)
	disc := 0.5

	activeGroup := &Group{
		ID:                     9,
		RateMultiplier:         1.2,
		DiscountEnabled:        true,
		DiscountRateMultiplier: &disc,
		DiscountExpiresAt:      &futureExp,
	}

	// First call caches {override: nil} and resolves active discount 0.5
	gotActive := resolver.ResolveForGroup(ctx, 100, activeGroup, now)
	require.InDelta(t, 0.5, gotActive, 1e-9)
	require.Equal(t, 1, repo.calls)

	// Same user + group cached entry, after group discount expires -> immediately resolves original 1.2 without DB call!
	expiredGroup := *activeGroup
	expiredGroup.DiscountExpiresAt = &pastExp
	gotExpired := resolver.ResolveForGroup(ctx, 100, &expiredGroup, now)
	require.InDelta(t, 1.2, gotExpired, 1e-9)
	require.Equal(t, 1, repo.calls)
}

func TestValidateGroupDiscountConfig(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	future := now.Add(2 * time.Hour)
	past := now.Add(-time.Minute)

	// Untouched already-expired discount auto-normalizes to disabled so unrelated edits are not blocked
	validDisc := 0.7
	normEnabled, _, _, _ := NormalizeGroupDiscountConfig(true, &validDisc, nil, &past, now, false)
	require.False(t, normEnabled)
	require.NoError(t, ValidateGroupDiscountConfig(1.0, normEnabled, &validDisc, nil, &past, now, false))

	// Missing discount_rate_multiplier or >= rate_multiplier rejected
	sameAsOrig := 1.0
	require.Error(t, ValidateGroupDiscountConfig(1.0, true, &sameAsOrig, nil, &future, now, true))

	// Past expiry on newly enabled discount rejected
	require.Error(t, ValidateGroupDiscountConfig(1.0, true, &validDisc, nil, &past, now, true))

	// starts_at >= expires_at rejected
	lateStart := future.Add(time.Minute)
	require.Error(t, ValidateGroupDiscountConfig(1.0, true, &validDisc, &lateStart, &future, now, true))

	// Valid timed discount accepted (including free 0.0 promo rate)
	zeroRate := 0.0
	require.NoError(t, ValidateGroupDiscountConfig(1.0, true, &zeroRate, nil, &future, now, true))

	// Disabled discount does not block unrelated updates on fixtures/groups without baseRate > 0,
	// while enabling discount on baseRate <= 0 is still rejected.
	require.NoError(t, ValidateGroupDiscountConfig(0, false, nil, nil, nil, now, false))
	require.Error(t, ValidateGroupDiscountConfig(0, true, &zeroRate, nil, &future, now, true))
}

type groupDiscountExpiryRepoStub struct {
	expiredIDs []int64
}

func (s *groupDiscountExpiryRepoStub) ExpireEndedDiscounts(_ context.Context, _ time.Time) ([]int64, error) {
	return s.expiredIDs, nil
}

type authCacheInvalidatorRecorder struct {
	APIKeyAuthCacheInvalidator
	groupIDs []int64
}

func (r *authCacheInvalidatorRecorder) InvalidateAuthCacheByGroupID(_ context.Context, groupID int64) {
	r.groupIDs = append(r.groupIDs, groupID)
}

func TestGroupDiscountExpiryService_RunOnceInvalidatesCaches(t *testing.T) {
	t.Parallel()
	repo := &groupDiscountExpiryRepoStub{expiredIDs: []int64{3, 8}}
	inv := &authCacheInvalidatorRecorder{}
	svc := NewGroupDiscountExpiryService(repo, inv, nil, nil, time.Minute)

	svc.runOnce()
	require.Equal(t, []int64{3, 8}, inv.groupIDs)
}

type discountBatchImageGroupRepoStub struct {
	GroupRepository
	groups map[int64]*Group
}

func (r *discountBatchImageGroupRepoStub) GetByIDLite(_ context.Context, id int64) (*Group, error) {
	g, ok := r.groups[id]
	if !ok {
		return nil, ErrGroupNotFound
	}
	return g, nil
}
func (r *discountBatchImageGroupRepoStub) GetByID(_ context.Context, id int64) (*Group, error) {
	return r.GetByIDLite(context.Background(), id)
}

func TestBatchImagePublicService_ResolvePricingSnapshot_AppliesTimedDiscount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	now := time.Now().UTC()
	futureExp := now.Add(2 * time.Hour)
	pastExp := now.Add(-time.Minute)
	disc := 0.5
	unitPrice := 0.04
	gid := int64(33)

	groupRepo := &discountBatchImageGroupRepoStub{
		groups: map[int64]*Group{
			gid: {
				ID:                        gid,
				Platform:                  PlatformGemini,
				Status:                    StatusActive,
				AllowBatchImageGeneration: true,
				RateMultiplier:            1.2,
				DiscountEnabled:           true,
				DiscountRateMultiplier:    &disc,
				DiscountExpiresAt:         &futureExp,
				ImagePrice1K:              &unitPrice,
			},
		},
	}
	userRate := 0.8
	rateRepo := &discountUserGroupRateRepoStub{override: &userRate}

	svc := &BatchImagePublicService{
		GroupRepo:         groupRepo,
		UserGroupRateRepo: rateRepo,
	}

	// Active timed discount 0.5 < user_rate 0.8 -> resolves min(0.8, 0.5) = 0.5
	snap, err := svc.resolvePricingSnapshot(ctx, BatchImageOwner{UserID: 7, GroupID: &gid}, BatchImageSubmitRequest{Model: "gemini-2.5-flash-image", ImageSize: "1K"}, BatchImageProviderGeminiAPI, nil)
	require.NoError(t, err)
	require.InDelta(t, 0.5, snap.GroupRateMultiplier, 1e-9)

	// Expired timed discount -> falls back to user_rate 0.8
	groupRepo.groups[gid].DiscountExpiresAt = &pastExp
	snapExpired, err := svc.resolvePricingSnapshot(ctx, BatchImageOwner{UserID: 7, GroupID: &gid}, BatchImageSubmitRequest{Model: "gemini-2.5-flash-image", ImageSize: "1K"}, BatchImageProviderGeminiAPI, nil)
	require.NoError(t, err)
	require.InDelta(t, 0.8, snapExpired.GroupRateMultiplier, 1e-9)
}

type stubQualityGroupPolicy struct{}

func (stubQualityGroupPolicy) APIKeyMultiGroupEnabled(context.Context) (bool, error) {
	return true, nil
}
func (stubQualityGroupPolicy) APIKeyGroupQualityRoutingEnabled(context.Context) bool {
	return true
}

type stubGroupRouterAlwaysAvailable struct{}

func (stubGroupRouterAlwaysAvailable) ProbeAPIKeyGroup(context.Context, *Group, string, string) (APIKeyGroupAvailability, error) {
	return APIKeyGroupAvailability{Available: true}, nil
}

func TestAPIKeyService_SelectRequestGroup_PrefersTimedDiscountCheapestGroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	futureExp := time.Now().UTC().Add(2 * time.Hour)
	pastExp := time.Now().UTC().Add(-time.Minute)
	disc := 0.2
	groupRepo := &discountBatchImageGroupRepoStub{
		groups: map[int64]*Group{
			1: {
				ID:             1,
				Name:           "base-1.0",
				Platform:       PlatformOpenAI,
				Status:         StatusActive,
				RateMultiplier: 1.0,
			},
			2: {
				ID:                     2,
				Name:                   "discounted-0.2",
				Platform:               PlatformOpenAI,
				Status:                 StatusActive,
				RateMultiplier:         1.5,
				DiscountEnabled:        true,
				DiscountRateMultiplier: &disc,
				DiscountExpiresAt:      &futureExp,
			},
			3: {
				ID:             3,
				Name:           "backup-2.0",
				Platform:       PlatformOpenAI,
				Status:         StatusActive,
				RateMultiplier: 2.0,
			},
		},
	}

	svc := NewAPIKeyService(nil, nil, groupRepo, nil, nil, nil, nil)
	svc.SetGroupRouter(stubGroupRouterAlwaysAvailable{})
	svc.SetGroupPolicy(stubQualityGroupPolicy{})

	primaryID := int64(1)
	key := &APIKey{
		ID:       50,
		UserID:   7,
		GroupID:  &primaryID,
		GroupIDs: []int64{1, 2, 3},
		Status:   StatusAPIKeyActive,
		User:     &User{ID: 7, Status: StatusActive, Balance: 20},
	}

	// 1. Active timed discount (0.2) outweighs primary priority -> selects Group 2
	selected, err := svc.SelectRequestGroup(ctx, key, []string{"gpt-5"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.NotNil(t, selected)
	require.NotNil(t, selected.GroupID)
	require.Equal(t, int64(2), *selected.GroupID)

	// 2. Once Group 2's timed discount expires, reverts to base rate 1.5 -> selects Group 1 (1.0)
	groupRepo.groups[2].DiscountExpiresAt = &pastExp
	selectedAfterExpiry, err := svc.SelectRequestGroup(ctx, key, []string{"gpt-5"}, "token", nil, nil, true)
	require.NoError(t, err)
	require.NotNil(t, selectedAfterExpiry)
	require.NotNil(t, selectedAfterExpiry.GroupID)
	require.Equal(t, int64(1), *selectedAfterExpiry.GroupID)
}

type catalogCacheInvalidatorCounter struct {
	count int
}

func (c *catalogCacheInvalidatorCounter) InvalidateCache() {
	c.count++
}

type adminGroupUpdateRepoStub struct {
	AdminGroupRepository
	group *Group
}

func (r *adminGroupUpdateRepoStub) GetByID(_ context.Context, _ int64) (*Group, error) {
	cp := *r.group
	return &cp, nil
}
func (r *adminGroupUpdateRepoStub) Update(_ context.Context, g *Group) error {
	cp := *g
	r.group = &cp
	return nil
}
func (r *adminGroupUpdateRepoStub) Create(_ context.Context, g *Group) error {
	g.ID = 99
	cp := *g
	r.group = &cp
	return nil
}

func TestAdminService_GroupMutationsInvalidatePlazaAndSubsiteCaches(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	repo := &adminGroupUpdateRepoStub{
		group: &Group{
			ID:             12,
			Name:           "g12",
			Platform:       PlatformOpenAI,
			Status:         StatusActive,
			RateMultiplier: 1.0,
		},
	}
	plaza := &catalogCacheInvalidatorCounter{}
	subsite := &catalogCacheInvalidatorCounter{}

	svc := &adminServiceImpl{groupRepo: repo}
	svc.SetGroupCatalogCacheInvalidators(plaza, subsite)

	// 1. CreateGroup invalidates both
	_, err := svc.CreateGroup(ctx, &CreateGroupInput{
		Name:           "new-group",
		Platform:       PlatformOpenAI,
		RateMultiplier: 1.0,
	})
	require.NoError(t, err)
	require.Equal(t, 1, plaza.count)
	require.Equal(t, 1, subsite.count)

	// 2. UpdateGroup (enabling timed discount) invalidates both
	enabled := true
	discRate := 0.6
	exp := time.Now().UTC().Add(time.Hour)
	_, err = svc.UpdateGroup(ctx, 12, &UpdateGroupInput{
		DiscountEnabled:        &enabled,
		DiscountRateMultiplier: &discRate,
		DiscountExpiresAt:      &exp,
	})
	require.NoError(t, err)
	require.Equal(t, 2, plaza.count)
	require.Equal(t, 2, subsite.count)

	// 3. CancelDiscount via UpdateGroup invalidates both
	disabled := false
	_, err = svc.UpdateGroup(ctx, 12, &UpdateGroupInput{
		DiscountEnabled:             &disabled,
		ClearDiscountRateMultiplier: true,
		ClearDiscountStartsAt:       true,
		ClearDiscountExpiresAt:      true,
	})
	require.NoError(t, err)
	require.Equal(t, 3, plaza.count)
	require.Equal(t, 3, subsite.count)
}

type captureRebateBillingRepoStub struct {
	UsageBillingRepository
	rebateDeducted float64
}

func (r *captureRebateBillingRepoStub) CaptureBatchImageBalance(_ context.Context, _ *BatchImageBalanceHoldCommand) (*BatchImageBalanceHoldResult, error) {
	return &BatchImageBalanceHoldResult{
		Applied:        true,
		RebateDeducted: r.rebateDeducted,
	}, nil
}

type captureUsageLogRecorderStub struct {
	UsageLogRepository
	lastLog *UsageLog
}

func (r *captureUsageLogRecorderStub) CreateBestEffort(_ context.Context, log *UsageLog) error {
	cp := *log
	r.lastLog = &cp
	return nil
}
func (r *captureUsageLogRecorderStub) Create(_ context.Context, log *UsageLog) (bool, error) {
	cp := *log
	r.lastLog = &cp
	return true, nil
}

type settleBatchImageRepoStub struct {
	BatchImageRepository
	job *BatchImageJob
}

func (s *settleBatchImageRepoStub) GetBatchImageJobByBatchID(_ context.Context, _ string) (*BatchImageJob, error) {
	cp := *s.job
	return &cp, nil
}
func (s *settleBatchImageRepoStub) MarkBatchImageJobSettled(_ context.Context, _ MarkBatchImageJobSettledParams) error {
	return nil
}

func TestBatchImageSettlement_PropagatesRebateDeductedToUsageLogRebateCost(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	keyID := int64(11)
	accID := int64(22)
	holdAmt := 0.20
	job := &BatchImageJob{
		BatchID:                 "batch-rebate-1",
		UserID:                  42,
		APIKeyID:                &keyID,
		AccountID:               &accID,
		Provider:                BatchImageProviderGeminiAPI,
		Model:                   "gemini-2.5-flash-image",
		Status:                  BatchImageJobStatusSettling,
		ItemCount:               4,
		SuccessCount:            4,
		PricingSnapshotVersion:  2,
		BillableUnitPrice:       0.04,
		GroupRateMultiplier:     1.0,
		BatchDiscountMultiplier: 1.0,
		HoldAmount:              &holdAmt,
	}

	logRepo := &captureUsageLogRecorderStub{}
	settlementSvc := &BatchImageSettlementService{
		Repo:         &settleBatchImageRepoStub{job: job},
		BillingRepo:  &captureRebateBillingRepoStub{rebateDeducted: 0.12},
		UsageLogRepo: logRepo,
		Pricing:      &BatchImageModelPricingResolver{},
	}

	res, err := settlementSvc.Settle(ctx, job.BatchID)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.InDelta(t, 0.16, res.ActualCost, 1e-9)
	require.NotNil(t, logRepo.lastLog)
	require.InDelta(t, 0.12, logRepo.lastLog.RebateCost, 1e-9)
}

