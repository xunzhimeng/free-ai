package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// getPerformanceStats 获取 RPM 和 TPM（近5分钟平均值，可选按用户过滤）
func (r *usageLogRepository) getPerformanceStats(ctx context.Context, userID int64) (rpm, tpm int64, err error) {
	fiveMinutesAgo := time.Now().Add(-5 * time.Minute)
	query := `
		SELECT
			COUNT(*) as request_count,
			COALESCE(SUM(input_tokens + output_tokens), 0) as token_count
		FROM usage_logs
		WHERE created_at >= $1`
	args := []any{fiveMinutesAgo}
	if userID > 0 {
		query += " AND user_id = $2"
		args = append(args, userID)
	} else {
		switch scope := service.AdminSubsiteScopeFromContext(ctx); scope.Kind {
		case service.AdminSubsiteScopeSubsite:
			if scope.SubsiteID > 0 {
				query += " AND EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.subsite_id = $2)"
				args = append(args, scope.SubsiteID)
			}
		case service.AdminSubsiteScopeMain:
			query += " AND EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.subsite_id IS NULL)"
		}
	}

	var requestCount int64
	var tokenCount int64
	if err := scanSingleRow(ctx, r.sql, query, args, &requestCount, &tokenCount); err != nil {
		return 0, 0, err
	}
	return requestCount / 5, tokenCount / 5, nil
}

// UserStats 用户使用统计
type UserStats struct {
	TotalRequests   int64   `json:"total_requests"`
	TotalTokens     int64   `json:"total_tokens"`
	TotalCost       float64 `json:"total_cost"`
	InputTokens     int64   `json:"input_tokens"`
	OutputTokens    int64   `json:"output_tokens"`
	CacheReadTokens int64   `json:"cache_read_tokens"`
}

func (r *usageLogRepository) GetUserStats(ctx context.Context, userID int64, startTime, endTime time.Time) (*UserStats, error) {
	query := `
		SELECT
			COUNT(*) as total_requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(actual_cost), 0) as total_cost,
			COALESCE(SUM(input_tokens), 0) as input_tokens,
			COALESCE(SUM(output_tokens), 0) as output_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as cache_read_tokens
		FROM usage_logs
		WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
	`

	stats := &UserStats{}
	if err := scanSingleRow(
		ctx,
		r.sql,
		query,
		[]any{userID, startTime, endTime},
		&stats.TotalRequests,
		&stats.TotalTokens,
		&stats.TotalCost,
		&stats.InputTokens,
		&stats.OutputTokens,
		&stats.CacheReadTokens,
	); err != nil {
		return nil, err
	}
	return stats, nil
}

// DashboardStats 仪表盘统计
type DashboardStats = usagestats.DashboardStats

func (r *usageLogRepository) GetDashboardStats(ctx context.Context) (*DashboardStats, error) {
	stats := &DashboardStats{}
	now := timezone.Now()
	todayStart := timezone.Today()

	if err := r.fillDashboardEntityStats(ctx, stats, todayStart, now); err != nil {
		return nil, err
	}
	switch scope := service.AdminSubsiteScopeFromContext(ctx); scope.Kind {
	case service.AdminSubsiteScopeSubsite:
		if scope.SubsiteID > 0 {
			if err := r.fillDashboardUsageStatsFromUsageLogs(ctx, stats, time.Time{}, now, todayStart, now); err != nil {
				return nil, err
			}
		} else {
			if err := r.fillDashboardUsageStatsAggregated(ctx, stats, todayStart, now); err != nil {
				return nil, err
			}
		}
	case service.AdminSubsiteScopeMain:
		if err := r.fillDashboardUsageStatsMainFromAggregated(ctx, stats, todayStart, now); err != nil {
			return nil, err
		}
	default:
		if err := r.fillDashboardUsageStatsAggregated(ctx, stats, todayStart, now); err != nil {
			return nil, err
		}
	}

	rpm, tpm, err := r.getPerformanceStats(ctx, 0)
	if err != nil {
		return nil, err
	}
	stats.Rpm = rpm
	stats.Tpm = tpm

	return stats, nil
}

const analyticsStatementTimeoutSQL = "SET LOCAL statement_timeout='15000ms'"

func (r *usageLogRepository) withAnalyticsTimeout(ctx context.Context, fn func(exec sqlExecutor) error) error {
	if r == nil {
		return errors.New("nil usage log repository")
	}
	if r.db == nil {
		return fn(r.sql)
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, analyticsStatementTimeoutSQL); err != nil {
		return err
	}
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *usageLogRepository) GetDashboardStatsWithRange(ctx context.Context, start, end time.Time) (*DashboardStats, error) {
	startUTC := start.UTC()
	endUTC := end.UTC()
	if !endUTC.After(startUTC) {
		return nil, errors.New("统计时间范围无效")
	}

	stats := &DashboardStats{}
	now := timezone.Now()
	todayStart := timezone.Today()

	if err := r.withAnalyticsTimeout(ctx, func(exec sqlExecutor) error {
		txRepo := &usageLogRepository{
			configuredTimezone: r.configuredTimezone,
			client:             r.client,
			sql:                exec,
		}
		if err := txRepo.fillDashboardEntityStats(ctx, stats, todayStart, now); err != nil {
			return err
		}
		if err := txRepo.fillDashboardUsageStatsFromUsageLogs(ctx, stats, startUTC, endUTC, todayStart, now); err != nil {
			return err
		}
		rpm, tpm, err := txRepo.getPerformanceStats(ctx, 0)
		if err != nil {
			return err
		}
		stats.Rpm = rpm
		stats.Tpm = tpm
		return nil
	}); err != nil {
		return nil, err
	}

	return stats, nil
}

func (r *usageLogRepository) fillDashboardEntityStats(ctx context.Context, stats *DashboardStats, todayUTC, now time.Time) error {
	scope := service.AdminSubsiteScopeFromContext(ctx)

	userFilter := ""
	userArgs := []any{todayUTC}
	apiKeyFilter := ""
	apiKeyArgs := []any{service.StatusActive}
	accountFilter := ""
	accountArgs := []any{service.StatusActive, service.StatusError, now, now}
	switch scope.Kind {
	case service.AdminSubsiteScopeSubsite:
		if scope.SubsiteID > 0 {
			userFilter = " AND subsite_id = $2"
			userArgs = append(userArgs, scope.SubsiteID)
			apiKeyFilter = " AND EXISTS (SELECT 1 FROM users u WHERE u.id = api_keys.user_id AND u.subsite_id = $2)"
			apiKeyArgs = append(apiKeyArgs, scope.SubsiteID)
			accountFilter = " AND EXISTS (SELECT 1 FROM account_groups ag JOIN subsite_groups sg ON sg.group_id = ag.group_id WHERE ag.account_id = accounts.id AND sg.subsite_id = $5)"
			accountArgs = append(accountArgs, scope.SubsiteID)
		}
	case service.AdminSubsiteScopeMain:
		userFilter = " AND subsite_id IS NULL"
		apiKeyFilter = " AND EXISTS (SELECT 1 FROM users u WHERE u.id = api_keys.user_id AND u.subsite_id IS NULL)"
		accountFilter = " AND (NOT EXISTS (SELECT 1 FROM account_groups ag JOIN subsite_groups sg ON sg.group_id = ag.group_id WHERE ag.account_id = accounts.id) OR EXISTS (SELECT 1 FROM account_groups ag WHERE ag.account_id = accounts.id AND NOT EXISTS (SELECT 1 FROM subsite_groups sg WHERE sg.group_id = ag.group_id)))"
	}

	userStatsQuery := `
		SELECT
			COUNT(*) as total_users,
			COUNT(CASE WHEN created_at >= $1 THEN 1 END) as today_new_users
		FROM users
		WHERE deleted_at IS NULL` + userFilter + `
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		userStatsQuery,
		userArgs,
		&stats.TotalUsers,
		&stats.TodayNewUsers,
	); err != nil {
		return err
	}

	apiKeyStatsQuery := `
		SELECT
			COUNT(*) as total_api_keys,
			COUNT(CASE WHEN status = $1 THEN 1 END) as active_api_keys
		FROM api_keys
		WHERE deleted_at IS NULL` + apiKeyFilter + `
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		apiKeyStatsQuery,
		apiKeyArgs,
		&stats.TotalAPIKeys,
		&stats.ActiveAPIKeys,
	); err != nil {
		return err
	}

	accountStatsQuery := `
		SELECT
			COUNT(*) as total_accounts,
			COUNT(CASE WHEN status = $1 AND schedulable = true THEN 1 END) as normal_accounts,
			COUNT(CASE WHEN status = $2 THEN 1 END) as error_accounts,
			COUNT(CASE WHEN rate_limited_at IS NOT NULL AND rate_limit_reset_at > $3 THEN 1 END) as ratelimit_accounts,
			COUNT(CASE WHEN overload_until IS NOT NULL AND overload_until > $4 THEN 1 END) as overload_accounts
		FROM accounts
		WHERE deleted_at IS NULL` + accountFilter + `
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		accountStatsQuery,
		accountArgs,
		&stats.TotalAccounts,
		&stats.NormalAccounts,
		&stats.ErrorAccounts,
		&stats.RateLimitAccounts,
		&stats.OverloadAccounts,
	); err != nil {
		return err
	}

	return nil
}

func (r *usageLogRepository) fillDashboardUsageStatsAggregated(ctx context.Context, stats *DashboardStats, todayUTC, now time.Time) error {
	_, err := r.fillDashboardUsageStatsAggregatedWithDuration(ctx, stats, todayUTC, now)
	return err
}

func (r *usageLogRepository) fillDashboardUsageStatsAggregatedWithDuration(ctx context.Context, stats *DashboardStats, todayUTC, now time.Time) (int64, error) {
	totalStatsQuery := `
		SELECT
			COALESCE(SUM(total_requests), 0) as total_requests,
			COALESCE(SUM(input_tokens), 0) as total_input_tokens,
			COALESCE(SUM(output_tokens), 0) as total_output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
			COALESCE(SUM(total_cost), 0) as total_cost,
			COALESCE(SUM(actual_cost), 0) as total_actual_cost,
			COALESCE(SUM(account_cost), 0) as total_account_cost,
			COALESCE(SUM(total_duration_ms), 0) as total_duration_ms
		FROM usage_dashboard_daily
	`
	var totalDurationMs int64
	if err := scanSingleRow(
		ctx,
		r.sql,
		totalStatsQuery,
		nil,
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.TotalAccountCost,
		&totalDurationMs,
	); err != nil {
		return 0, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens
	if stats.TotalRequests > 0 {
		stats.AverageDurationMs = float64(totalDurationMs) / float64(stats.TotalRequests)
	}

	todayStatsQuery := `
		SELECT
			total_requests as today_requests,
			input_tokens as today_input_tokens,
			output_tokens as today_output_tokens,
			cache_creation_tokens as today_cache_creation_tokens,
			cache_read_tokens as today_cache_read_tokens,
			total_cost as today_cost,
			actual_cost as today_actual_cost,
			account_cost as today_account_cost,
			active_users as active_users
		FROM usage_dashboard_daily
		WHERE bucket_date = $1::date
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		todayStatsQuery,
		[]any{todayUTC},
		&stats.TodayRequests,
		&stats.TodayInputTokens,
		&stats.TodayOutputTokens,
		&stats.TodayCacheCreationTokens,
		&stats.TodayCacheReadTokens,
		&stats.TodayCost,
		&stats.TodayActualCost,
		&stats.TodayAccountCost,
		&stats.ActiveUsers,
	); err != nil {
		if err != sql.ErrNoRows {
			return 0, err
		}
	}
	stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens

	hourlyActiveQuery := `
		SELECT active_users
		FROM usage_dashboard_hourly
		WHERE bucket_start = $1
	`
	hourStart := now.In(timezone.Location()).Truncate(time.Hour)
	if err := scanSingleRow(ctx, r.sql, hourlyActiveQuery, []any{hourStart}, &stats.HourlyActiveUsers); err != nil {
		if err != sql.ErrNoRows {
			return 0, err
		}
	}

	return totalDurationMs, nil
}

// fillDashboardUsageStatsMainFromAggregated 通过「全站预聚合 - 全部子站明细」计算主站统计，
// 利用 users.subsite_id 部分索引 (idx_users_subsite) 仅扫描体量极小的子站用户用量行，
// 避免主站视图绕过 usage_dashboard_daily 触发 usage_logs 全历史全表扫描。
func (r *usageLogRepository) fillDashboardUsageStatsMainFromAggregated(ctx context.Context, stats *DashboardStats, todayUTC, now time.Time) error {
	allDurationMs, err := r.fillDashboardUsageStatsAggregatedWithDuration(ctx, stats, todayUTC, now)
	if err != nil {
		return err
	}
	subsiteStats := &DashboardStats{}
	subDurationMs, err := r.fillDashboardUsageStatsFromUsageLogsWithMode(ctx, subsiteStats, time.Time{}, now, todayUTC, now, dashboardUsageScopeAllSubsites)
	if err != nil {
		return err
	}

	stats.TotalRequests = clampNonNegativeInt64(stats.TotalRequests - subsiteStats.TotalRequests)
	stats.TotalInputTokens = clampNonNegativeInt64(stats.TotalInputTokens - subsiteStats.TotalInputTokens)
	stats.TotalOutputTokens = clampNonNegativeInt64(stats.TotalOutputTokens - subsiteStats.TotalOutputTokens)
	stats.TotalCacheCreationTokens = clampNonNegativeInt64(stats.TotalCacheCreationTokens - subsiteStats.TotalCacheCreationTokens)
	stats.TotalCacheReadTokens = clampNonNegativeInt64(stats.TotalCacheReadTokens - subsiteStats.TotalCacheReadTokens)
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens
	stats.TotalCost = clampNonNegativeFloat64(stats.TotalCost - subsiteStats.TotalCost)
	stats.TotalActualCost = clampNonNegativeFloat64(stats.TotalActualCost - subsiteStats.TotalActualCost)
	stats.TotalAccountCost = clampNonNegativeFloat64(stats.TotalAccountCost - subsiteStats.TotalAccountCost)

	mainDurationMs := clampNonNegativeInt64(allDurationMs - subDurationMs)
	if stats.TotalRequests > 0 {
		stats.AverageDurationMs = float64(mainDurationMs) / float64(stats.TotalRequests)
	} else {
		stats.AverageDurationMs = 0
	}

	stats.TodayRequests = clampNonNegativeInt64(stats.TodayRequests - subsiteStats.TodayRequests)
	stats.TodayInputTokens = clampNonNegativeInt64(stats.TodayInputTokens - subsiteStats.TodayInputTokens)
	stats.TodayOutputTokens = clampNonNegativeInt64(stats.TodayOutputTokens - subsiteStats.TodayOutputTokens)
	stats.TodayCacheCreationTokens = clampNonNegativeInt64(stats.TodayCacheCreationTokens - subsiteStats.TodayCacheCreationTokens)
	stats.TodayCacheReadTokens = clampNonNegativeInt64(stats.TodayCacheReadTokens - subsiteStats.TodayCacheReadTokens)
	stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens
	stats.TodayCost = clampNonNegativeFloat64(stats.TodayCost - subsiteStats.TodayCost)
	stats.TodayActualCost = clampNonNegativeFloat64(stats.TodayActualCost - subsiteStats.TodayActualCost)
	stats.TodayAccountCost = clampNonNegativeFloat64(stats.TodayAccountCost - subsiteStats.TodayAccountCost)

	stats.ActiveUsers = clampNonNegativeInt64(stats.ActiveUsers - subsiteStats.ActiveUsers)
	stats.HourlyActiveUsers = clampNonNegativeInt64(stats.HourlyActiveUsers - subsiteStats.HourlyActiveUsers)
	return nil
}

func clampNonNegativeInt64(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func clampNonNegativeFloat64(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v
}

type dashboardUsageScopeMode int

const (
	dashboardUsageScopeFromContext dashboardUsageScopeMode = iota
	dashboardUsageScopeAllSubsites
)

func (r *usageLogRepository) fillDashboardUsageStatsFromUsageLogs(ctx context.Context, stats *DashboardStats, startUTC, endUTC, todayUTC, now time.Time) error {
	_, err := r.fillDashboardUsageStatsFromUsageLogsWithMode(ctx, stats, startUTC, endUTC, todayUTC, now, dashboardUsageScopeFromContext)
	return err
}

func (r *usageLogRepository) fillDashboardUsageStatsFromUsageLogsWithMode(ctx context.Context, stats *DashboardStats, startUTC, endUTC, todayUTC, now time.Time, mode dashboardUsageScopeMode) (int64, error) {
	todayEnd := todayUTC.Add(24 * time.Hour)
	allTime := startUTC.IsZero()
	if allTime {
		startUTC = time.Unix(0, 0).UTC()
	}
	hourStart := now.In(timezone.Location()).Truncate(time.Hour)
	hourEnd := hourStart.Add(time.Hour)
	scopeFilter := ""
	combinedArgs := []any{startUTC, endUTC, todayUTC, todayEnd}
	activeArgs := []any{todayUTC, todayEnd, hourStart, hourEnd}
	if mode == dashboardUsageScopeAllSubsites {
		scopeFilter = " AND EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.subsite_id IS NOT NULL)"
	} else {
		switch scope := service.AdminSubsiteScopeFromContext(ctx); scope.Kind {
		case service.AdminSubsiteScopeSubsite:
			if scope.SubsiteID > 0 {
				scopeFilter = " AND EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.subsite_id = $5)"
				combinedArgs = append(combinedArgs, scope.SubsiteID)
				activeArgs = append(activeArgs, scope.SubsiteID)
			}
		case service.AdminSubsiteScopeMain:
			scopeFilter = " AND EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.subsite_id IS NULL)"
		}
	}
	timePredicate := "created_at >= LEAST($1::timestamptz, $3::timestamptz) AND created_at < GREATEST($2::timestamptz, $4::timestamptz)"
	if allTime {
		timePredicate = "created_at < GREATEST($2::timestamptz, $4::timestamptz)"
	}
	combinedStatsQuery := `
		WITH scoped AS (
			SELECT
				created_at,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				total_cost,
				actual_cost,
				COALESCE(account_stats_cost, usage_free_tier_quote(customer_cost_details, rate_multiplier), total_cost) * COALESCE(account_rate_multiplier, 1) AS account_cost,
				COALESCE(duration_ms, 0) AS duration_ms
			FROM usage_logs
			WHERE ` + timePredicate + scopeFilter + `
		)
		SELECT
			COUNT(*) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz) AS total_requests,
			COALESCE(SUM(input_tokens) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_input_tokens,
			COALESCE(SUM(output_tokens) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_output_tokens,
			COALESCE(SUM(cache_creation_tokens) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_cache_read_tokens,
			COALESCE(SUM(total_cost) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_cost,
			COALESCE(SUM(actual_cost) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_actual_cost,
			COALESCE(SUM(account_cost) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_account_cost,
			COALESCE(SUM(duration_ms) FILTER (WHERE created_at >= $1::timestamptz AND created_at < $2::timestamptz), 0) AS total_duration_ms,
			COUNT(*) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz) AS today_requests,
			COALESCE(SUM(input_tokens) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_input_tokens,
			COALESCE(SUM(output_tokens) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_output_tokens,
			COALESCE(SUM(cache_creation_tokens) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_cache_read_tokens,
			COALESCE(SUM(total_cost) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_cost,
			COALESCE(SUM(actual_cost) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_actual_cost,
			COALESCE(SUM(account_cost) FILTER (WHERE created_at >= $3::timestamptz AND created_at < $4::timestamptz), 0) AS today_account_cost
		FROM scoped
	`
	var totalDurationMs int64
	if err := scanSingleRow(
		ctx,
		r.sql,
		combinedStatsQuery,
		combinedArgs,
		&stats.TotalRequests,
		&stats.TotalInputTokens,
		&stats.TotalOutputTokens,
		&stats.TotalCacheCreationTokens,
		&stats.TotalCacheReadTokens,
		&stats.TotalCost,
		&stats.TotalActualCost,
		&stats.TotalAccountCost,
		&totalDurationMs,
		&stats.TodayRequests,
		&stats.TodayInputTokens,
		&stats.TodayOutputTokens,
		&stats.TodayCacheCreationTokens,
		&stats.TodayCacheReadTokens,
		&stats.TodayCost,
		&stats.TodayActualCost,
		&stats.TodayAccountCost,
	); err != nil {
		return 0, err
	}
	stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens
	if stats.TotalRequests > 0 {
		stats.AverageDurationMs = float64(totalDurationMs) / float64(stats.TotalRequests)
	}

	stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens

	activeUsersQuery := `
		WITH scoped AS (
			SELECT user_id, created_at
			FROM usage_logs
			WHERE created_at >= LEAST($1::timestamptz, $3::timestamptz)
				AND created_at < GREATEST($2::timestamptz, $4::timestamptz)` + scopeFilter + `
		)
		SELECT
			COUNT(DISTINCT CASE WHEN created_at >= $1::timestamptz AND created_at < $2::timestamptz THEN user_id END) AS active_users,
			COUNT(DISTINCT CASE WHEN created_at >= $3::timestamptz AND created_at < $4::timestamptz THEN user_id END) AS hourly_active_users
		FROM scoped
	`
	if err := scanSingleRow(ctx, r.sql, activeUsersQuery, activeArgs, &stats.ActiveUsers, &stats.HourlyActiveUsers); err != nil {
		return 0, err
	}

	return totalDurationMs, nil
}

// UserDashboardStats 用户仪表盘统计
type UserDashboardStats = usagestats.UserDashboardStats

// PlatformDashboardStats 单平台用量明细
type PlatformDashboardStats = usagestats.PlatformDashboardStats

// GetUserDashboardStats 获取用户专属的仪表盘统计
func (r *usageLogRepository) GetUserDashboardStats(ctx context.Context, userID int64) (*UserDashboardStats, error) {
	stats := &UserDashboardStats{}
	today := timezone.Today()
	fiveMinutesAgo := time.Now().Add(-5 * time.Minute)

	err := r.withAnalyticsTimeout(ctx, func(exec sqlExecutor) error {
		// 1) API Key 统计（单次扫描同时统计总数与活跃数）
		if err := scanSingleRow(
			ctx,
			exec,
			`SELECT
				COUNT(*) as total_api_keys,
				COUNT(*) FILTER (WHERE status = $2) as active_api_keys
			FROM api_keys
			WHERE user_id = $1 AND deleted_at IS NULL`,
			[]any{userID, service.StatusActive},
			&stats.TotalAPIKeys,
			&stats.ActiveAPIKeys,
		); err != nil {
			return err
		}

		// 2) 累计 + 今日 + 近5分钟 RPM/TPM 合并为单次 usage_logs 扫描
		var rpmRequests, rpmTokens int64
		combinedQuery := `
			SELECT
				COUNT(*) as total_requests,
				COALESCE(SUM(input_tokens), 0) as total_input_tokens,
				COALESCE(SUM(output_tokens), 0) as total_output_tokens,
				COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
				COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
				COALESCE(SUM(total_cost), 0) as total_cost,
				COALESCE(SUM(actual_cost), 0) as total_actual_cost,
				COALESCE(AVG(duration_ms), 0) as avg_duration_ms,
				COUNT(*) FILTER (WHERE created_at >= $2) as today_requests,
				COALESCE(SUM(input_tokens) FILTER (WHERE created_at >= $2), 0) as today_input_tokens,
				COALESCE(SUM(output_tokens) FILTER (WHERE created_at >= $2), 0) as today_output_tokens,
				COALESCE(SUM(cache_creation_tokens) FILTER (WHERE created_at >= $2), 0) as today_cache_creation_tokens,
				COALESCE(SUM(cache_read_tokens) FILTER (WHERE created_at >= $2), 0) as today_cache_read_tokens,
				COALESCE(SUM(total_cost) FILTER (WHERE created_at >= $2), 0) as today_cost,
				COALESCE(SUM(actual_cost) FILTER (WHERE created_at >= $2), 0) as today_actual_cost,
				COUNT(*) FILTER (WHERE created_at >= $3) as rpm_requests,
				COALESCE(SUM(input_tokens + output_tokens) FILTER (WHERE created_at >= $3), 0) as rpm_tokens
			FROM usage_logs
			WHERE user_id = $1
		`
		if err := scanSingleRow(
			ctx,
			exec,
			combinedQuery,
			[]any{userID, today, fiveMinutesAgo},
			&stats.TotalRequests,
			&stats.TotalInputTokens,
			&stats.TotalOutputTokens,
			&stats.TotalCacheCreationTokens,
			&stats.TotalCacheReadTokens,
			&stats.TotalCost,
			&stats.TotalActualCost,
			&stats.AverageDurationMs,
			&stats.TodayRequests,
			&stats.TodayInputTokens,
			&stats.TodayOutputTokens,
			&stats.TodayCacheCreationTokens,
			&stats.TodayCacheReadTokens,
			&stats.TodayCost,
			&stats.TodayActualCost,
			&rpmRequests,
			&rpmTokens,
		); err != nil {
			return err
		}
		stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens
		stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens
		stats.Rpm = rpmRequests / 5
		stats.Tpm = rpmTokens / 5

		// 3) 按"有效平台"维度拆分（group.platform 优先，否则 account.platform）。
		platformQuery := `
			SELECT
				` + usageLogEffectivePlatformExpr + ` as platform,
				COUNT(*) as total_requests,
				COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) as total_tokens,
				COALESCE(SUM(ul.actual_cost), 0) as total_actual_cost,
				COUNT(*) FILTER (WHERE ul.created_at >= $2) as today_requests,
				COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens) FILTER (WHERE ul.created_at >= $2), 0) as today_tokens,
				COALESCE(SUM(ul.actual_cost) FILTER (WHERE ul.created_at >= $2), 0) as today_actual_cost
			FROM usage_logs ul
			LEFT JOIN groups g ON g.id = ul.group_id
			LEFT JOIN accounts a ON a.id = ul.account_id
			WHERE ul.user_id = $1
			  AND ` + usageLogSuccessFilterUL + `
			GROUP BY ` + usageLogEffectivePlatformExpr + `
			HAVING ` + usageLogEffectivePlatformExpr + ` IS NOT NULL AND ` + usageLogEffectivePlatformExpr + ` <> ''
			ORDER BY total_actual_cost DESC
		`
		rows, err := exec.QueryContext(ctx, platformQuery, userID, today)
		if err != nil {
			return err
		}
		for rows.Next() {
			var p PlatformDashboardStats
			if err := rows.Scan(
				&p.Platform,
				&p.TotalRequests,
				&p.TotalTokens,
				&p.TotalActualCost,
				&p.TodayRequests,
				&p.TodayTokens,
				&p.TodayActualCost,
			); err != nil {
				_ = rows.Close()
				return err
			}
			stats.ByPlatform = append(stats.ByPlatform, p)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}

	return stats, nil
}

// GetAPIKeyDashboardStats 获取指定 API Key 的仪表盘统计（按 api_key_id 过滤）
func (r *usageLogRepository) GetAPIKeyDashboardStats(ctx context.Context, apiKeyID int64) (*UserDashboardStats, error) {
	stats := &UserDashboardStats{}
	today := timezone.Today()
	fiveMinutesAgo := time.Now().Add(-5 * time.Minute)

	// API Key 维度不需要统计 key 数量，设为 1
	stats.TotalAPIKeys = 1
	stats.ActiveAPIKeys = 1

	err := r.withAnalyticsTimeout(ctx, func(exec sqlExecutor) error {
		var rpmRequests, rpmTokens int64
		combinedQuery := `
			SELECT
				COUNT(*) as total_requests,
				COALESCE(SUM(input_tokens), 0) as total_input_tokens,
				COALESCE(SUM(output_tokens), 0) as total_output_tokens,
				COALESCE(SUM(cache_creation_tokens), 0) as total_cache_creation_tokens,
				COALESCE(SUM(cache_read_tokens), 0) as total_cache_read_tokens,
				COALESCE(SUM(total_cost), 0) as total_cost,
				COALESCE(SUM(actual_cost), 0) as total_actual_cost,
				COALESCE(AVG(duration_ms), 0) as avg_duration_ms,
				COUNT(*) FILTER (WHERE created_at >= $2) as today_requests,
				COALESCE(SUM(input_tokens) FILTER (WHERE created_at >= $2), 0) as today_input_tokens,
				COALESCE(SUM(output_tokens) FILTER (WHERE created_at >= $2), 0) as today_output_tokens,
				COALESCE(SUM(cache_creation_tokens) FILTER (WHERE created_at >= $2), 0) as today_cache_creation_tokens,
				COALESCE(SUM(cache_read_tokens) FILTER (WHERE created_at >= $2), 0) as today_cache_read_tokens,
				COALESCE(SUM(total_cost) FILTER (WHERE created_at >= $2), 0) as today_cost,
				COALESCE(SUM(actual_cost) FILTER (WHERE created_at >= $2), 0) as today_actual_cost,
				COUNT(*) FILTER (WHERE created_at >= $3) as rpm_requests,
				COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) FILTER (WHERE created_at >= $3), 0) as rpm_tokens
			FROM usage_logs
			WHERE api_key_id = $1
		`
		if err := scanSingleRow(
			ctx,
			exec,
			combinedQuery,
			[]any{apiKeyID, today, fiveMinutesAgo},
			&stats.TotalRequests,
			&stats.TotalInputTokens,
			&stats.TotalOutputTokens,
			&stats.TotalCacheCreationTokens,
			&stats.TotalCacheReadTokens,
			&stats.TotalCost,
			&stats.TotalActualCost,
			&stats.AverageDurationMs,
			&stats.TodayRequests,
			&stats.TodayInputTokens,
			&stats.TodayOutputTokens,
			&stats.TodayCacheCreationTokens,
			&stats.TodayCacheReadTokens,
			&stats.TodayCost,
			&stats.TodayActualCost,
			&rpmRequests,
			&rpmTokens,
		); err != nil {
			return err
		}
		stats.TotalTokens = stats.TotalInputTokens + stats.TotalOutputTokens + stats.TotalCacheCreationTokens + stats.TotalCacheReadTokens
		stats.TodayTokens = stats.TodayInputTokens + stats.TodayOutputTokens + stats.TodayCacheCreationTokens + stats.TodayCacheReadTokens
		stats.Rpm = rpmRequests / 5
		stats.Tpm = rpmTokens / 5
		return nil
	})
	if err != nil {
		return nil, err
	}

	return stats, nil
}
