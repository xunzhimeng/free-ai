//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var _ OpsRepository = (*stubOpsRepo)(nil)

type stubOpsRepo struct {
	OpsRepository
	overview *OpsDashboardOverview
	err      error
}

func (s *stubOpsRepo) GetDashboardOverview(ctx context.Context, filter *OpsDashboardFilter) (*OpsDashboardOverview, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.overview != nil {
		return s.overview, nil
	}
	return &OpsDashboardOverview{}, nil
}

func TestComputeGroupAvailableRatio(t *testing.T) {
	t.Parallel()

	t.Run("正常情况: 10个账号, 8个可用 = 80%", func(t *testing.T) {
		t.Parallel()

		got := computeGroupAvailableRatio(&GroupAvailability{
			TotalAccounts:  10,
			AvailableCount: 8,
		})
		require.InDelta(t, 80.0, got, 0.0001)
	})

	t.Run("边界情况: TotalAccounts = 0 应返回 0", func(t *testing.T) {
		t.Parallel()

		got := computeGroupAvailableRatio(&GroupAvailability{
			TotalAccounts:  0,
			AvailableCount: 8,
		})
		require.Equal(t, 0.0, got)
	})

	t.Run("边界情况: AvailableCount = 0 应返回 0%", func(t *testing.T) {
		t.Parallel()

		got := computeGroupAvailableRatio(&GroupAvailability{
			TotalAccounts:  10,
			AvailableCount: 0,
		})
		require.Equal(t, 0.0, got)
	})
}

func TestCountAccountsByCondition(t *testing.T) {
	t.Parallel()

	t.Run("测试限流账号统计: acc.IsRateLimited", func(t *testing.T) {
		t.Parallel()

		accounts := map[int64]*AccountAvailability{
			1: {IsRateLimited: true},
			2: {IsRateLimited: false},
			3: {IsRateLimited: true},
		}

		got := countAccountsByCondition(accounts, func(acc *AccountAvailability) bool {
			return acc.IsRateLimited
		})
		require.Equal(t, int64(2), got)
	})

	t.Run("测试错误账号统计（排除临时不可调度）: acc.HasError && acc.TempUnschedulableUntil == nil", func(t *testing.T) {
		t.Parallel()

		until := time.Now().UTC().Add(5 * time.Minute)
		accounts := map[int64]*AccountAvailability{
			1: {HasError: true},
			2: {HasError: true, TempUnschedulableUntil: &until},
			3: {HasError: false},
		}

		got := countAccountsByCondition(accounts, func(acc *AccountAvailability) bool {
			return acc.HasError && acc.TempUnschedulableUntil == nil
		})
		require.Equal(t, int64(1), got)
	})

	t.Run("边界情况: 空 map 应返回 0", func(t *testing.T) {
		t.Parallel()

		got := countAccountsByCondition(map[int64]*AccountAvailability{}, func(acc *AccountAvailability) bool {
			return acc.IsRateLimited
		})
		require.Equal(t, int64(0), got)
	})
}

// TestComputeRuleMetric_AccountTempUnscheduledCount verifies the new
// account_temp_unscheduled_count metric counts accounts currently in the
// temp-unscheduled window and ignores those whose window has expired or
// were never temp-unscheduled.
func TestComputeRuleMetric_AccountTempUnscheduledCount(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	futureUntil := now.Add(5 * time.Minute)
	pastUntil := now.Add(-1 * time.Minute)

	availability := &OpsAccountAvailability{
		Accounts: map[int64]*AccountAvailability{
			// currently temp-unscheduled (window active)
			1: {TempUnschedulableUntil: &futureUntil},
			2: {TempUnschedulableUntil: &futureUntil},
			// temp-unsched window already expired → should NOT count
			3: {TempUnschedulableUntil: &pastUntil},
			// never temp-unscheduled
			4: {HasError: true},
			5: {IsRateLimited: true},
		},
	}

	opsService := &OpsService{
		getAccountAvailability: func(_ context.Context, _ string, _ *int64) (*OpsAccountAvailability, error) {
			return availability, nil
		},
	}
	svc := &OpsAlertEvaluatorService{
		opsService: opsService,
		opsRepo:    &stubOpsRepo{},
	}

	rule := &OpsAlertRule{MetricType: "account_temp_unscheduled_count"}
	val, ok := svc.computeRuleMetric(context.Background(), rule, nil,
		now.Add(-5*time.Minute), now, "", nil)

	require.True(t, ok)
	require.InDelta(t, 2.0, val, 0.0001, "only 2 accounts have an active temp-unsched window")
}

func TestComputeRuleMetricNewIndicators(t *testing.T) {
	t.Parallel()

	groupID := int64(101)
	platform := "openai"

	availability := &OpsAccountAvailability{
		Group: &GroupAvailability{
			GroupID:        groupID,
			TotalAccounts:  10,
			AvailableCount: 8,
		},
		Accounts: map[int64]*AccountAvailability{
			1: {IsRateLimited: true},
			2: {IsRateLimited: true},
			3: {HasError: true},
			4: {HasError: true, TempUnschedulableUntil: timePtr(time.Now().UTC().Add(2 * time.Minute))},
			5: {HasError: false, IsRateLimited: false},
		},
	}

	opsService := &OpsService{
		getAccountAvailability: func(_ context.Context, _ string, _ *int64) (*OpsAccountAvailability, error) {
			return availability, nil
		},
	}

	svc := &OpsAlertEvaluatorService{
		opsService: opsService,
		opsRepo:    &stubOpsRepo{overview: &OpsDashboardOverview{}},
	}

	start := time.Now().UTC().Add(-5 * time.Minute)
	end := time.Now().UTC()
	ctx := context.Background()

	tests := []struct {
		name       string
		metricType string
		groupID    *int64
		wantValue  float64
		wantOK     bool
	}{
		{
			name:       "group_available_accounts",
			metricType: "group_available_accounts",
			groupID:    &groupID,
			wantValue:  8,
			wantOK:     true,
		},
		{
			name:       "group_available_ratio",
			metricType: "group_available_ratio",
			groupID:    &groupID,
			wantValue:  80.0,
			wantOK:     true,
		},
		{
			name:       "account_rate_limited_count",
			metricType: "account_rate_limited_count",
			groupID:    nil,
			wantValue:  2,
			wantOK:     true,
		},
		{
			name:       "account_error_count",
			metricType: "account_error_count",
			groupID:    nil,
			wantValue:  1,
			wantOK:     true,
		},
		{
			name:       "group_available_accounts without group_id returns false",
			metricType: "group_available_accounts",
			groupID:    nil,
			wantValue:  0,
			wantOK:     false,
		},
		{
			name:       "group_available_ratio without group_id returns false",
			metricType: "group_available_ratio",
			groupID:    nil,
			wantValue:  0,
			wantOK:     false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rule := &OpsAlertRule{
				MetricType: tt.metricType,
			}
			gotValue, gotOK := svc.computeRuleMetric(ctx, rule, nil, start, end, platform, tt.groupID)
			require.Equal(t, tt.wantOK, gotOK)
			if !tt.wantOK {
				return
			}
			require.InDelta(t, tt.wantValue, gotValue, 0.0001)
		})
	}
}

func TestParseOpsAlertRuleScopeMultiGroup(t *testing.T) {
	t.Parallel()

	platform, gid, gids, region := parseOpsAlertRuleScope(map[string]any{
		"platform":  "openai",
		"group_id":  float64(12),
		"group_ids": []any{float64(30), "12", int64(5), float64(-1), "invalid"},
		"region":    "us",
	})
	require.Equal(t, "openai", platform)
	require.Nil(t, gid)
	require.Equal(t, []int64{5, 12, 30}, gids)
	require.NotNil(t, region)
	require.Equal(t, "us", *region)

	_, singleGID, singleGIDs, _ := parseOpsAlertRuleScope(map[string]any{
		"group_ids": []any{float64(42)},
	})
	require.NotNil(t, singleGID)
	require.Equal(t, int64(42), *singleGID)
	require.Equal(t, []int64{42}, singleGIDs)
}

func TestResolveEffectiveOpsAlertGroupScope(t *testing.T) {
	t.Parallel()

	// Global self-hosted group filter applies to unscoped failure-rate rule.
	gid, gids, excluded := resolveEffectiveOpsAlertGroupScope("success_rate", nil, []int64{10, 20})
	require.False(t, excluded)
	require.Nil(t, gid)
	require.Equal(t, []int64{10, 20}, gids)

	// Rule targeting a non-self-hosted group (#32) is excluded.
	gid, gids, excluded = resolveEffectiveOpsAlertGroupScope("error_rate", []int64{32}, []int64{10, 20})
	require.True(t, excluded)
	require.Nil(t, gid)
	require.Empty(t, gids)

	// Rule targeting mixed groups intersects with global self-hosted groups.
	gid, gids, excluded = resolveEffectiveOpsAlertGroupScope("error_rate", []int64{20, 32}, []int64{10, 20})
	require.False(t, excluded)
	require.NotNil(t, gid)
	require.Equal(t, int64(20), *gid)
	require.Equal(t, []int64{20}, gids)

	// Instance-level metrics remain unaffected by group allowlist.
	gid, gids, excluded = resolveEffectiveOpsAlertGroupScope("memory_usage_percent", nil, []int64{10, 20})
	require.False(t, excluded)
	require.Nil(t, gid)
	require.Empty(t, gids)
}

type dedupEvalOpsRepo struct {
	OpsRepository
	rules         []*OpsAlertRule
	overviewCalls []*OpsDashboardFilter
	activeByRule  map[int64]*OpsAlertEvent
	latestByRule  map[int64]*OpsAlertEvent
	createdEvents []*OpsAlertEvent
	nextEventID   int64
}

func (r *dedupEvalOpsRepo) ListAlertRules(ctx context.Context) ([]*OpsAlertRule, error) {
	return r.rules, nil
}

func (r *dedupEvalOpsRepo) GetLatestSystemMetrics(ctx context.Context, limit int) (*OpsSystemMetricsSnapshot, error) {
	return nil, nil
}

func (r *dedupEvalOpsRepo) GetDashboardOverview(ctx context.Context, filter *OpsDashboardFilter) (*OpsDashboardOverview, error) {
	cp := *filter
	cp.GroupIDs = append([]int64(nil), filter.GroupIDs...)
	r.overviewCalls = append(r.overviewCalls, &cp)
	return &OpsDashboardOverview{
		RequestCountSLA: 100,
		SLA:             0.70, // 70% success rate (< 95%)
		ErrorRate:       0.30, // 30% error rate (> 5% and > 20%)
	}, nil
}

func (r *dedupEvalOpsRepo) GetActiveAlertEvent(ctx context.Context, ruleID int64) (*OpsAlertEvent, error) {
	return r.activeByRule[ruleID], nil
}

func (r *dedupEvalOpsRepo) GetLatestAlertEvent(ctx context.Context, ruleID int64) (*OpsAlertEvent, error) {
	return r.latestByRule[ruleID], nil
}

func (r *dedupEvalOpsRepo) CreateAlertEvent(ctx context.Context, event *OpsAlertEvent) (*OpsAlertEvent, error) {
	r.nextEventID++
	cp := *event
	cp.ID = r.nextEventID
	r.createdEvents = append(r.createdEvents, &cp)
	r.activeByRule[event.RuleID] = &cp
	r.latestByRule[event.RuleID] = &cp
	return &cp, nil
}

func (r *dedupEvalOpsRepo) UpdateAlertEventEmailSent(ctx context.Context, eventID int64, emailSent bool) error {
	for _, ev := range r.createdEvents {
		if ev.ID == eventID {
			ev.EmailSent = emailSent
		}
	}
	return nil
}

func (r *dedupEvalOpsRepo) UpdateAlertEventStatus(ctx context.Context, eventID int64, status string, resolvedAt *time.Time) error {
	return nil
}

func (r *dedupEvalOpsRepo) UpsertJobHeartbeat(ctx context.Context, input *OpsUpsertJobHeartbeatInput) error {
	return nil
}

func (r *dedupEvalOpsRepo) IsAlertSilenced(ctx context.Context, ruleID int64, platform string, groupID *int64, region *string, now time.Time) (bool, error) {
	return false, nil
}

func (r *dedupEvalOpsRepo) ListErrorLogs(ctx context.Context, filter *OpsErrorLogFilter) (*OpsErrorLogList, error) {
	return &OpsErrorLogList{Insights: &OpsErrorInsights{SiteName: "自由的AI"}}, nil
}

func TestEvaluateOnceDeduplicatesOverlappingFailureRateEmailsAndScopesGroups(t *testing.T) {
	smtpServer := startNotificationEmailTestSMTPServer(t)
	settingsRepo := newNotificationEmailMemorySettingRepo()
	require.NoError(t, settingsRepo.SetMultiple(t.Context(), smtpServer.settings()))
	emailCfgRaw, err := json.Marshal(&OpsEmailNotificationConfig{
		Alert: OpsEmailAlertConfig{
			Enabled:     true,
			Recipients:  []string{"ops@example.invalid"},
			MinSeverity: "",
			GroupIDs:    []int64{10, 11},
		},
	})
	require.NoError(t, err)
	require.NoError(t, settingsRepo.Set(t.Context(), SettingKeyOpsEmailNotificationConfig, string(emailCfgRaw)))
	runtimeCfgRaw, err := json.Marshal(&OpsAlertRuntimeSettings{
		EvaluationIntervalSeconds: 60,
		DistributedLock:           OpsDistributedLockSettings{Enabled: false},
	})
	require.NoError(t, err)
	require.NoError(t, settingsRepo.Set(t.Context(), SettingKeyOpsAlertRuntimeSettings, string(runtimeCfgRaw)))

	repo := &dedupEvalOpsRepo{
		rules: []*OpsAlertRule{
			{ID: 1, Name: "错误率过高", Enabled: true, Severity: "P1", MetricType: "error_rate", Operator: ">", Threshold: 5, WindowMinutes: 10, SustainedMinutes: 1, NotifyEmail: true},
			{ID: 2, Name: "成功率过低", Enabled: true, Severity: "P0", MetricType: "success_rate", Operator: "<", Threshold: 95, WindowMinutes: 10, SustainedMinutes: 1, NotifyEmail: true},
			{ID: 3, Name: "错误率极高", Enabled: true, Severity: "P0", MetricType: "error_rate", Operator: ">", Threshold: 20, WindowMinutes: 10, SustainedMinutes: 1, NotifyEmail: true},
			{ID: 4, Name: "非自研分组规则", Enabled: true, Severity: "P0", MetricType: "error_rate", Operator: ">", Threshold: 5, WindowMinutes: 10, SustainedMinutes: 1, NotifyEmail: true, Filters: map[string]any{"group_id": float64(32)}},
		},
		activeByRule: map[int64]*OpsAlertEvent{},
		latestByRule: map[int64]*OpsAlertEvent{},
	}

	opsSvc := &OpsService{
		opsRepo:     repo,
		settingRepo: settingsRepo,
	}
	emailSvc := NewEmailService(settingsRepo, nil)
	eval := &OpsAlertEvaluatorService{
		opsService:   opsSvc,
		opsRepo:      repo,
		emailService: emailSvc,
		ruleStates:   map[int64]*opsAlertRuleState{},
		emailLimiter: newSlidingWindowLimiter(0, time.Hour),
	}

	eval.evaluateOnce(time.Minute)

	// Rule #4 (non-self-hosted group 32) must never be queried or fire.
	require.Len(t, repo.overviewCalls, 3)
	for _, call := range repo.overviewCalls {
		require.Equal(t, []int64{10, 11}, call.GroupIDs)
	}
	for _, ev := range repo.createdEvents {
		require.NotEqual(t, int64(4), ev.RuleID)
	}

	// Only ONE email should be sent (P0 rule #2), suppressing duplicate P0 #3 and P1 #1.
	require.EqualValues(t, 1, smtpServer.messageCount())
	msg, err := mail.ReadMessage(strings.NewReader(smtpServer.lastMessage()))
	require.NoError(t, err)
	require.Contains(t, msg.Header.Get("Subject"), "P0")
}

func TestEmailNotificationConfigGroupIDsNormalizationAndValidation(t *testing.T) {
	t.Parallel()

	settingsRepo := newNotificationEmailMemorySettingRepo()
	opsSvc := &OpsService{settingRepo: settingsRepo}

	updated, err := opsSvc.UpdateEmailNotificationConfig(t.Context(), &OpsEmailNotificationConfigUpdateRequest{
		Alert: &OpsEmailAlertConfig{
			Enabled:     true,
			Recipients:  []string{"admin@example.invalid"},
			MinSeverity: "critical",
			GroupIDs:    []int64{20, 10, 20},
		},
	})
	require.NoError(t, err)
	require.Equal(t, []int64{10, 20}, updated.Alert.GroupIDs)

	_, err = opsSvc.UpdateEmailNotificationConfig(t.Context(), &OpsEmailNotificationConfigUpdateRequest{
		Alert: &OpsEmailAlertConfig{
			Enabled:  true,
			GroupIDs: []int64{0, -1},
		},
	})
	require.Error(t, err)
}
