//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

type rankingUsageRepoStub struct {
	UsageLogRepository
	calls       int
	globalCalls int
	lastSubsite *int64
	allEntries  []SiteRankingSnapshotEntry
	mainEntries []SiteRankingSnapshotEntry
	subEntries  map[int64][]SiteRankingSnapshotEntry
	dashStats   *usagestats.UserDashboardStats
}

func (r *rankingUsageRepoStub) QueryTenantUserRankingSnapshot(_ context.Context, subsiteID *int64, _, _ time.Time) ([]SiteRankingSnapshotEntry, error) {
	r.calls++
	r.lastSubsite = subsiteID
	if subsiteID != nil {
		return r.subEntries[*subsiteID], nil
	}
	return r.mainEntries, nil
}

func (r *rankingUsageRepoStub) QueryGlobalUserRankingSnapshot(_ context.Context, _, _ time.Time) ([]SiteRankingSnapshotEntry, error) {
	r.globalCalls++
	return r.allEntries, nil
}

func (r *rankingUsageRepoStub) GetUserDashboardStats(_ context.Context, _ int64) (*usagestats.UserDashboardStats, error) {
	if r.dashStats != nil {
		cp := *r.dashStats
		return &cp, nil
	}
	return &usagestats.UserDashboardStats{TotalRequests: 10}, nil
}

func TestMaskRankingDisplayName(t *testing.T) {
	t.Parallel()
	require.Equal(t, "a***e", MaskRankingDisplayName("alice", "alice@example.com"))
	require.Equal(t, "张***丰", MaskRankingDisplayName("张三丰", ""))
	require.Equal(t, "a***", MaskRankingDisplayName("ab", ""))
	require.Equal(t, "a***@g***.com", MaskRankingDisplayName("", "alice@gmail.com"))
	require.Equal(t, "b***@d***.org", MaskRankingDisplayName("bob@domain.org", ""))
	require.Equal(t, "u***", MaskRankingDisplayName("", ""))
}

func TestResolveRankingPeriodWindow(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("CST", 8*3600)
	// Sunday 2027-01-17 15:30:00 +08:00 -> Monday of week is 2027-01-11
	sunday := time.Date(2027, 1, 17, 15, 30, 0, 0, loc)

	wToday, err := resolveRankingPeriodWindow("today", sunday)
	require.NoError(t, err)
	require.Equal(t, "2027-01-17", wToday.startDate)
	require.Equal(t, "2027-01-17", wToday.endDate)

	wYesterday, err := resolveRankingPeriodWindow("yesterday", sunday)
	require.NoError(t, err)
	require.Equal(t, "2027-01-16", wYesterday.startDate)
	require.Equal(t, "2027-01-16", wYesterday.endDate)

	wWeek, err := resolveRankingPeriodWindow("week", sunday)
	require.NoError(t, err)
	require.Equal(t, "2027-01-11", wWeek.startDate)
	require.Equal(t, "2027-01-17", wWeek.endDate)

	wMonth, err := resolveRankingPeriodWindow("", sunday) // default = month
	require.NoError(t, err)
	require.Equal(t, "month", wMonth.period)
	require.Equal(t, "2027-01-01", wMonth.startDate)
	require.Equal(t, "2027-01-17", wMonth.endDate)

	_, err = resolveRankingPeriodWindow("all", sunday)
	require.ErrorIs(t, err, ErrInvalidRankingPeriod)
}

func TestRankingService_TenantIsolationPrivacyAndCaching(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2027, 1, 20, 10, 0, 0, 0, time.UTC)
	repo := &rankingUsageRepoStub{
		allEntries: []SiteRankingSnapshotEntry{
			{UserID: 1, Username: "leader", Email: "leader@example.com", ActualCost: 100.0, Requests: 500, Tokens: 200000},
			{UserID: 99, Username: "subking", Email: "subking@sub.com", ActualCost: 88.0, Requests: 120, Tokens: 60000},
			{UserID: 2, Username: "", Email: "alice@example.com", ActualCost: 40.0, Requests: 200, Tokens: 90000},
			{UserID: 3, Username: "charlie", Email: "charlie@example.com", ActualCost: 10.0, Requests: 50, Tokens: 25000},
			{UserID: 4, Username: "david", Email: "david@example.com", ActualCost: 5.0, Requests: 20, Tokens: 10000},
		},
		mainEntries: []SiteRankingSnapshotEntry{
			{UserID: 1, Username: "leader", Email: "leader@example.com", ActualCost: 100.0, Requests: 500, Tokens: 200000},
			{UserID: 2, Username: "", Email: "alice@example.com", ActualCost: 40.0, Requests: 200, Tokens: 90000},
			{UserID: 3, Username: "charlie", Email: "charlie@example.com", ActualCost: 10.0, Requests: 50, Tokens: 25000},
			{UserID: 4, Username: "david", Email: "david@example.com", ActualCost: 5.0, Requests: 20, Tokens: 10000},
		},
		subEntries: map[int64][]SiteRankingSnapshotEntry{
			77: {
				{UserID: 99, Username: "subking", Email: "subking@sub.com", ActualCost: 88.0, Requests: 120, Tokens: 60000},
			},
		},
	}

	settingMap := tierTestSettingRepo{
		SettingKeyRankingsEnabled:    "true",
		SettingKeyRankingsShowAmount: "true",
	}
	settings := NewSettingService(settingMap, &config.Config{})
	svc := NewRankingService(repo, settings)
	svc.nowFn = func() time.Time { return fixedNow }

	// 1. Main site query for viewer #2 (top 2 limit): hits DB once, caches snapshot, returns full admin identity
	res, err := svc.GetRankings(context.Background(), 2, "month", 2)
	require.NoError(t, err)
	require.Equal(t, 1, repo.calls)
	require.Equal(t, 4, res.TotalParticipants)
	require.Len(t, res.Items, 2)
	require.Equal(t, int64(1), res.Items[0].UserID)
	require.Equal(t, "leader", res.Items[0].DisplayName)
	require.Equal(t, "leader@example.com", res.Items[0].Email)
	require.False(t, res.Items[0].IsMe)
	require.NotNil(t, res.Items[0].Value)
	require.InDelta(t, 100.0, *res.Items[0].Value, 1e-9)
	require.Equal(t, "alice@example.com", res.Items[1].DisplayName)
	require.True(t, res.Items[1].IsMe)

	require.NotNil(t, res.Me.Rank)
	require.Equal(t, 2, *res.Me.Rank)
	require.NotNil(t, res.Me.Percentile)
	require.InDelta(t, 50.0, *res.Me.Percentile, 1e-9) // (4-2)/4 * 100 = 50%
	require.NotNil(t, res.Me.GapToPrev)
	require.InDelta(t, 60.0, *res.Me.GapToPrev, 1e-9) // 100 - 40 = 60

	// 2. Admin "all" site scope queries global snapshot across main + subsites and caches separately
	allCtx := WithAdminSubsiteScope(context.Background(), AdminSubsiteScope{Kind: AdminSubsiteScopeAll})
	resAll, err := svc.GetRankings(allCtx, 2, "month", 10)
	require.NoError(t, err)
	require.Equal(t, 1, repo.globalCalls)
	require.Equal(t, 5, resAll.TotalParticipants)
	require.Equal(t, int64(99), resAll.Items[1].UserID)
	require.Equal(t, "subking", resAll.Items[1].DisplayName)
	require.NotNil(t, resAll.Me.Rank)
	require.Equal(t, 3, *resAll.Me.Rank)

	// 3. Second main site query for unranked viewer #999 hits snapshot cache (repo.calls stays 1)
	resUnranked, err := svc.GetRankings(context.Background(), 999, "month", 20)
	require.NoError(t, err)
	require.Equal(t, 1, repo.calls)
	require.Nil(t, resUnranked.Me.Rank)
	require.Nil(t, resUnranked.Me.Percentile)
	require.Nil(t, resUnranked.Me.GapToPrev)

	// 4. rankings_show_amount = false hides peer values AND me.gap_to_prev, while keeping viewer's own value
	settingMap[SettingKeyRankingsShowAmount] = "false"
	settings.InvalidateRankingsSettingsCache()
	resHidden, err := svc.GetRankings(context.Background(), 2, "month", 4)
	require.NoError(t, err)
	require.False(t, resHidden.ShowAmount)
	require.Nil(t, resHidden.Items[0].Value, "peer amount must be redacted")
	require.NotNil(t, resHidden.Items[1].Value, "viewer's own amount remains visible")
	require.InDelta(t, 40.0, *resHidden.Items[1].Value, 1e-9)
	require.Nil(t, resHidden.Me.GapToPrev, "gap_to_prev must be redacted to prevent inferring rank R-1 amount")

	// 5. Admin subsite scope & subsite tenant context strictly isolate from main site snapshot
	adminSubCtx := WithAdminSubsiteScope(context.Background(), AdminSubsiteScope{Kind: AdminSubsiteScopeSubsite, SubsiteID: 77})
	resSub, err := svc.GetRankings(adminSubCtx, 99, "month", 20)
	require.NoError(t, err)
	require.Equal(t, 2, repo.calls)
	require.Equal(t, 1, resSub.TotalParticipants)
	require.NotNil(t, resSub.Me.Rank)
	require.Equal(t, 1, *resSub.Me.Rank)
	require.NotNil(t, resSub.Me.Percentile)
	require.InDelta(t, 100.0, *resSub.Me.Percentile, 1e-9)

	// 6. UsageService.GetUserDashboardStats attaches site_rank_summary (tenant-isolated, ignoring AdminSubsiteScopeAll)
	usageSvc := NewUsageService(repo, nil, nil, nil)
	usageSvc.SetRankingService(svc)
	dash, err := usageSvc.GetUserDashboardStats(allCtx, 2)
	require.NoError(t, err)
	require.NotNil(t, dash.SiteRankSummary)
	require.Equal(t, 2, *dash.SiteRankSummary.Rank, "user dashboard rank summary must stay main-tenant isolated even if AdminSubsiteScopeAll is in ctx")
	subUserCtx := context.WithValue(context.Background(), subsiteContextKey{}, &Subsite{ID: 77, Status: StatusActive})
	dashSub, err := usageSvc.GetUserDashboardStats(subUserCtx, 99)
	require.NoError(t, err)
	require.NotNil(t, dashSub.SiteRankSummary)
	require.Equal(t, 1, *dashSub.SiteRankSummary.Rank)

	settingMap[SettingKeyRankingsEnabled] = "false"
	settings.InvalidateRankingsSettingsCache()
	_, err = svc.GetRankings(context.Background(), 2, "month", 20)
	require.ErrorIs(t, err, ErrRankingsDisabled)

	dashDisabled, err := usageSvc.GetUserDashboardStats(context.Background(), 2)
	require.NoError(t, err)
	require.Nil(t, dashDisabled.SiteRankSummary)
}
