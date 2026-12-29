//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type tierTestSettingRepo map[string]string

func (s tierTestSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	v, ok := s[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return v, nil
}
func (s tierTestSettingRepo) Get(_ context.Context, key string) (*Setting, error) {
	v, ok := s[key]
	if !ok {
		return nil, ErrSettingNotFound
	}
	return &Setting{Key: key, Value: v}, nil
}
func (s tierTestSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := s[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}
func (s tierTestSettingRepo) Set(_ context.Context, key, value string) error {
	s[key] = value
	return nil
}
func (s tierTestSettingRepo) SetMultiple(_ context.Context, settings map[string]string) error {
	for k, v := range settings {
		s[k] = v
	}
	return nil
}
func (s tierTestSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	out := make(map[string]string, len(s))
	for k, v := range s {
		out[k] = v
	}
	return out, nil
}
func (s tierTestSettingRepo) Delete(_ context.Context, key string) error {
	delete(s, key)
	return nil
}

func TestValidateAndNormalizeAffiliateRebateTiers(t *testing.T) {
	t.Parallel()

	normalized, err := ValidateAndNormalizeAffiliateRebateTiers(DefaultAffiliateRebateTiers())
	require.NoError(t, err)
	require.Len(t, normalized, 3)
	require.Equal(t, 1, normalized[0].MinInvites)
	require.Equal(t, 5, *normalized[0].MaxInvites)
	require.Equal(t, 3.0, normalized[0].RatePercent)
	require.Equal(t, 6, normalized[1].MinInvites)
	require.Equal(t, 20, *normalized[1].MaxInvites)
	require.Equal(t, 5.0, normalized[1].RatePercent)
	require.Equal(t, 21, normalized[2].MinInvites)
	require.Nil(t, normalized[2].MaxInvites)
	require.Equal(t, 7.0, normalized[2].RatePercent)

	// Empty rejected
	_, err = ValidateAndNormalizeAffiliateRebateTiers(nil)
	require.Error(t, err)

	// Final tier with non-null max_invites rejected
	_, err = ValidateAndNormalizeAffiliateRebateTiers([]AffiliateRebateTier{
		{MinInvites: 1, MaxInvites: intPtr(10), RatePercent: 5},
	})
	require.Error(t, err)

	// Non-contiguous min_invites rejected
	_, err = ValidateAndNormalizeAffiliateRebateTiers([]AffiliateRebateTier{
		{MinInvites: 1, MaxInvites: intPtr(5), RatePercent: 3},
		{MinInvites: 8, MaxInvites: nil, RatePercent: 5},
	})
	require.Error(t, err)

	// Out-of-range rate rejected
	_, err = ValidateAndNormalizeAffiliateRebateTiers([]AffiliateRebateTier{
		{MinInvites: 1, MaxInvites: nil, RatePercent: 120},
	})
	require.Error(t, err)
}

func TestEvaluateAffiliateRebateTier_Boundaries(t *testing.T) {
	t.Parallel()
	tiers := DefaultAffiliateRebateTiers()

	cases := []struct {
		count         int
		wantRate      float64
		wantNextNil   bool
		wantNextRate  float64
		wantRemaining int
	}{
		{count: 0, wantRate: 3, wantNextRate: 5, wantRemaining: 6},
		{count: 1, wantRate: 3, wantNextRate: 5, wantRemaining: 5},
		{count: 5, wantRate: 3, wantNextRate: 5, wantRemaining: 1},
		{count: 6, wantRate: 5, wantNextRate: 7, wantRemaining: 15},
		{count: 20, wantRate: 5, wantNextRate: 7, wantRemaining: 1},
		{count: 21, wantRate: 7, wantNextNil: true},
		{count: 100, wantRate: 7, wantNextNil: true},
	}

	for _, tc := range cases {
		rate, next := EvaluateAffiliateRebateTier(tiers, tc.count)
		require.InDelta(t, tc.wantRate, rate, 1e-9, "count=%d", tc.count)
		if tc.wantNextNil {
			require.Nil(t, next, "count=%d", tc.count)
		} else {
			require.NotNil(t, next, "count=%d", tc.count)
			require.InDelta(t, tc.wantNextRate, next.RatePercent, 1e-9, "count=%d", tc.count)
			require.Equal(t, tc.wantRemaining, next.RemainingInvites, "count=%d", tc.count)
		}
	}
}

type affiliateGrantServiceRepoStub struct {
	AffiliateRepository
	summaries      map[int64]*AffiliateSummary
	qualifiedCount int
	qualifiedMap   map[int64]bool
	wallet         *AffiliateRebateWalletSummary
	batches        []AffiliateRebateBatch
	invitees       []AffiliateInvitee
	accruedParams  []AffiliateGrantAccrualParams
	expiredUsers   []int64
	expiredCount   int
}

func (r *affiliateGrantServiceRepoStub) EnsureUserAffiliate(_ context.Context, userID int64) (*AffiliateSummary, error) {
	if s, ok := r.summaries[userID]; ok {
		return s, nil
	}
	return &AffiliateSummary{UserID: userID, AffCode: "CODE1234"}, nil
}
func (r *affiliateGrantServiceRepoStub) ListInvitees(_ context.Context, _ int64, _ int) ([]AffiliateInvitee, error) {
	cp := make([]AffiliateInvitee, len(r.invitees))
	copy(cp, r.invitees)
	return cp, nil
}
func (r *affiliateGrantServiceRepoStub) AccrueRebateGrant(_ context.Context, params AffiliateGrantAccrualParams) (bool, error) {
	r.accruedParams = append(r.accruedParams, params)
	return true, nil
}
func (r *affiliateGrantServiceRepoStub) CountQualifiedInvitees(_ context.Context, _ int64, _ string, _ int64) (int, error) {
	return r.qualifiedCount, nil
}
func (r *affiliateGrantServiceRepoStub) FilterQualifiedInviteeIDs(_ context.Context, _ int64, _ string) (map[int64]bool, error) {
	return r.qualifiedMap, nil
}
func (r *affiliateGrantServiceRepoStub) GetUserRebateWalletSummary(_ context.Context, _ int64) (*AffiliateRebateWalletSummary, error) {
	return r.wallet, nil
}
func (r *affiliateGrantServiceRepoStub) GetSpendableRebateSummary(_ context.Context, _ int64) (float64, *time.Time, error) {
	if r.wallet == nil {
		return 0, nil, nil
	}
	return r.wallet.RebateBalance, r.wallet.RebateNextExpireAt, nil
}
func (r *affiliateGrantServiceRepoStub) ListUserRebateBatches(_ context.Context, _ int64, _ int) ([]AffiliateRebateBatch, error) {
	cp := make([]AffiliateRebateBatch, len(r.batches))
	copy(cp, r.batches)
	return cp, nil
}
func (r *affiliateGrantServiceRepoStub) ExpireDueRebateGrants(_ context.Context, _ time.Time, _ int) ([]int64, int, error) {
	return r.expiredUsers, r.expiredCount, nil
}

func TestAffiliateService_TieredAccrualSeparateWalletAndTransferForbidden(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	inviterID := int64(10)
	inviteeID := int64(20)
	nextExp := time.Date(2027, 1, 28, 12, 0, 0, 0, time.UTC)

	repo := &affiliateGrantServiceRepoStub{
		summaries: map[int64]*AffiliateSummary{
			inviterID: {UserID: inviterID, AffCode: "INVITER10", AffCount: 12},
			inviteeID: {UserID: inviteeID, AffCode: "INVITEE20", InviterID: &inviterID, CreatedAt: time.Now()},
		},
		qualifiedCount: 6, // 6th qualified invitee -> hits 5% tier
		qualifiedMap:   map[int64]bool{inviteeID: true},
		wallet: &AffiliateRebateWalletSummary{
			CashBalance:            50.0,
			RebateBalance:          8.5,
			RebateFrozenBalance:    1.5,
			RebateDebtAmount:       0.25,
			RebateUsedTotal:        3.0,
			RebateExpiredTotal:     0.5,
			RebateHistoryTotal:     13.5,
			RebateNextExpireAmount: 3.5,
			RebateNextExpireAt:     &nextExp,
		},
		batches: []AffiliateRebateBatch{
			{
				ID:              101,
				SourceType:      "recharge",
				InviteeLabel:    "bob@example.com",
				BaseAmount:      100,
				RatePercent:     5,
				InitialAmount:   5,
				RemainingAmount: 3.5,
				UsedAmount:      1.5,
				CreatedAt:       nextExp.AddDate(0, 0, -30),
				ExpiresAt:       nextExp,
				Status:          "active",
			},
		},
		invitees: []AffiliateInvitee{
			{UserID: inviteeID, Email: "bob@example.com", Username: "bob", TotalRebate: 5},
		},
	}

	settings := NewSettingService(tierTestSettingRepo{
		SettingKeyAffiliateEnabled:            "true",
		SettingKeyAffiliateRebateTiers:        defaultAffiliateRebateTiersJSON,
		SettingKeyAffiliateRebateValidityDays: "30",
		SettingKeyAffiliateTierQualification:  "paid",
	}, &config.Config{})

	svc := NewAffiliateService(repo, settings, nil, nil)

	// 1. Accrual with 6 qualified invitees applies 5% tier and passes sourceType="redeem"
	orderAmount := 200.0
	rebate, err := svc.AccrueInviteRebate(WithAffiliateAccrualSource(ctx, "redeem"), inviteeID, orderAmount)
	require.NoError(t, err)
	require.InDelta(t, 10.0, rebate, 1e-9)
	require.Len(t, repo.accruedParams, 1)
	require.Equal(t, "redeem", repo.accruedParams[0].SourceType)
	require.Equal(t, 30, repo.accruedParams[0].ValidityDays)
	require.InDelta(t, 5.0, repo.accruedParams[0].RatePercent, 1e-9)

	// 2. Cap tier (>20 qualified invitees -> 7%)
	repo.qualifiedCount = 21
	rebateCap, err := svc.AccrueInviteRebate(ctx, inviteeID, 100.0)
	require.NoError(t, err)
	require.InDelta(t, 7.0, rebateCap, 1e-9)

	// 3. Transfer to cash balance is strictly forbidden (403 AFFILIATE_REBATE_SEPARATE_WALLET)
	_, _, err = svc.TransferAffiliateQuota(ctx, inviterID)
	require.Error(t, err)
	require.ErrorContains(t, err, "AFFILIATE_REBATE_SEPARATE_WALLET")

	// 4. GetAffiliateDetail exposes cash balance, separate rebate balance, expiry, non-withdrawable/non-refundable flags, and masked batch labels
	repo.qualifiedCount = 6
	detail, err := svc.GetAffiliateDetail(ctx, inviterID)
	require.NoError(t, err)
	require.InDelta(t, 50.0, detail.Balance, 1e-9)
	require.InDelta(t, 8.5, detail.RebateBalance, 1e-9)
	require.InDelta(t, 1.5, detail.RebateFrozenBalance, 1e-9)
	require.InDelta(t, 0.25, detail.RebateDebtAmount, 1e-9)
	require.InDelta(t, 3.5, detail.RebateNextExpireAmount, 1e-9)
	require.NotNil(t, detail.RebateNextExpireAt)
	require.Equal(t, 30, detail.RebateValidityDays)
	require.False(t, detail.RebateWithdrawable)
	require.False(t, detail.RebateRefundable)
	require.True(t, detail.RebateUnlimited)
	require.Equal(t, 12, detail.AffCount)
	require.Equal(t, 6, detail.QualifiedInviteCount)
	require.InDelta(t, 5.0, detail.EffectiveRebateRatePercent, 1e-9)
	require.NotNil(t, detail.NextTier)
	require.Equal(t, 15, detail.NextTier.RemainingInvites)
	require.Len(t, detail.Batches, 1)
	require.Equal(t, "b***@e***.com", detail.Batches[0].InviteeLabel)
	require.Len(t, detail.Invitees, 1)
	require.True(t, detail.Invitees[0].Qualified)
}

type expiringBillingCacheStub struct {
	BillingCache
	hasEntry     bool
	cachedBal    float64
	lastSetTTL   time.Duration
	invalidated  []int64
}

func (c *expiringBillingCacheStub) GetUserBalance(_ context.Context, _ int64) (float64, error) {
	if !c.hasEntry {
		return 0, errBillingCacheUnavailable
	}
	return c.cachedBal, nil
}
func (c *expiringBillingCacheStub) SetUserBalance(_ context.Context, _ int64, bal float64) error {
	c.hasEntry = true
	c.cachedBal = bal
	c.lastSetTTL = 5 * time.Minute
	return nil
}
func (c *expiringBillingCacheStub) SetUserBalanceWithTTL(_ context.Context, _ int64, bal float64, maxTTL time.Duration) error {
	c.hasEntry = true
	c.cachedBal = bal
	c.lastSetTTL = maxTTL
	return nil
}
func (c *expiringBillingCacheStub) InvalidateUserBalance(_ context.Context, userID int64) error {
	c.hasEntry = false
	c.invalidated = append(c.invalidated, userID)
	return nil
}

type rebateUserRepoStub struct {
	UserRepository
	users map[int64]*User
}

func (r *rebateUserRepoStub) GetByID(_ context.Context, id int64) (*User, error) {
	u, ok := r.users[id]
	if !ok {
		return nil, ErrUserNotFound
	}
	return u, nil
}

func TestBillingCacheService_IncludesRebateBalanceAndCapsTTL(t *testing.T) {
	ctx := context.Background()
	cacheStub := &expiringBillingCacheStub{}
	userRepo := &rebateUserRepoStub{
		users: map[int64]*User{
			42: {ID: 42, Balance: 0, Status: StatusActive},
		},
	}
	svc := NewBillingCacheService(cacheStub, userRepo, nil, nil, nil, nil, &config.Config{}, nil)
	defer svc.Stop()

	nearExpiry := time.Now().Add(18 * time.Second)
	grantRepo := &affiliateGrantServiceRepoStub{
		wallet: &AffiliateRebateWalletSummary{
			RebateBalance:      6.25,
			RebateNextExpireAt: &nearExpiry,
		},
	}
	affSvc := NewAffiliateService(grantRepo, nil, nil, svc)
	svc.SetAffiliateRebateReader(affSvc)

	// User has 0 cash balance, 6.25 spendable rebate expiring in ~18s
	bal, err := svc.GetUserBalance(ctx, 42)
	require.NoError(t, err)
	require.InDelta(t, 6.25, bal, 1e-9)

	// Wait briefly for async cache write worker and verify dynamic TTL <= 20s
	require.Eventually(t, func() bool {
		return cacheStub.hasEntry
	}, time.Second, 5*time.Millisecond)
	require.InDelta(t, 6.25, cacheStub.cachedBal, 1e-9)
	require.Greater(t, cacheStub.lastSetTTL, time.Duration(0))
	require.LessOrEqual(t, cacheStub.lastSetTTL, 20*time.Second)

	// AffiliateRebateExpiryService sweeps expired grants and invalidates user 42's cache
	grantRepo.expiredUsers = []int64{42}
	grantRepo.expiredCount = 1
	expirySvc := NewAffiliateRebateExpiryService(grantRepo, svc, time.Minute)
	expirySvc.runOnce()
	require.Contains(t, cacheStub.invalidated, int64(42))
}
