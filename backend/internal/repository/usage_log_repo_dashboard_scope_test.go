//go:build unit

package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestUsageLogRepository_GetDashboardStats_MainUsesAggregatedMinusSubsites(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	repo := &usageLogRepository{sql: db}
	ctx := service.WithAdminSubsiteScope(context.Background(), service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeMain})

	// 1. Entity stats (main scope)
	mock.ExpectQuery(`FROM users\s+WHERE deleted_at IS NULL AND subsite_id IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"total_users", "today_new_users"}).AddRow(int64(100), int64(5)))
	mock.ExpectQuery(`FROM api_keys\s+WHERE deleted_at IS NULL AND EXISTS \(SELECT 1 FROM users u WHERE u\.id = api_keys\.user_id AND u\.subsite_id IS NULL\)`).
		WillReturnRows(sqlmock.NewRows([]string{"total_api_keys", "active_api_keys"}).AddRow(int64(40), int64(35)))
	mock.ExpectQuery(`FROM accounts\s+WHERE deleted_at IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"total_accounts", "normal_accounts", "error_accounts", "ratelimit_accounts", "overload_accounts"}).
			AddRow(int64(10), int64(9), int64(1), int64(0), int64(0)))

	// 2. Aggregated ALL totals from usage_dashboard_daily + usage_dashboard_hourly (no full scan of main usage_logs!)
	mock.ExpectQuery(`(?s)FROM usage_dashboard_daily\s*$`).
		WillReturnRows(sqlmock.NewRows([]string{
			"total_requests", "total_input_tokens", "total_output_tokens",
			"total_cache_creation_tokens", "total_cache_read_tokens",
			"total_cost", "total_actual_cost", "total_account_cost", "total_duration_ms",
		}).AddRow(int64(1000), int64(5000), int64(2000), int64(300), int64(700), 120.5, 100.0, 80.0, int64(200000)))
	mock.ExpectQuery(`(?s)FROM usage_dashboard_daily\s+WHERE bucket_date = \$1::date`).
		WillReturnRows(sqlmock.NewRows([]string{
			"today_requests", "today_input_tokens", "today_output_tokens",
			"today_cache_creation_tokens", "today_cache_read_tokens",
			"today_cost", "today_actual_cost", "today_account_cost", "active_users",
		}).AddRow(int64(100), int64(500), int64(200), int64(30), int64(70), 12.5, 10.0, 8.0, int64(25)))
	mock.ExpectQuery(`(?s)FROM usage_dashboard_hourly\s+WHERE bucket_start = \$1`).
		WillReturnRows(sqlmock.NewRows([]string{"active_users"}).AddRow(int64(8)))

	// 3. Subsites subtraction query ONLY touches u.subsite_id IS NOT NULL (partial index idx_users_subsite)
	mock.ExpectQuery(`(?s)FROM usage_logs\s+WHERE created_at < GREATEST\(\$2::timestamptz, \$4::timestamptz\) AND EXISTS \(SELECT 1 FROM users u WHERE u\.id = usage_logs\.user_id AND u\.subsite_id IS NOT NULL\)`).
		WillReturnRows(sqlmock.NewRows([]string{
			"total_requests", "total_input_tokens", "total_output_tokens",
			"total_cache_creation_tokens", "total_cache_read_tokens",
			"total_cost", "total_actual_cost", "total_account_cost", "total_duration_ms",
			"today_requests", "today_input_tokens", "today_output_tokens",
			"today_cache_creation_tokens", "today_cache_read_tokens",
			"today_cost", "today_actual_cost", "today_account_cost",
		}).AddRow(
			int64(200), int64(1000), int64(400), int64(50), int64(150), 20.5, 18.0, 15.0, int64(40000),
			int64(20), int64(100), int64(40), int64(5), int64(15), 2.5, 2.0, 1.5,
		))
	mock.ExpectQuery(`(?s)FROM usage_logs\s+WHERE created_at >= LEAST\(\$1::timestamptz, \$3::timestamptz\).*u\.subsite_id IS NOT NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"active_users", "hourly_active_users"}).AddRow(int64(5), int64(10))) // hourly subsite > aggregated hourly tests non-negative clamp

	// 4. Performance stats (recent 5m main scope)
	mock.ExpectQuery(`(?s)FROM usage_logs\s+WHERE created_at >= \$1 AND EXISTS \(SELECT 1 FROM users u WHERE u\.id = usage_logs\.user_id AND u\.subsite_id IS NULL\)`).
		WillReturnRows(sqlmock.NewRows([]string{"request_count", "token_count"}).AddRow(int64(50), int64(5000)))

	stats, err := repo.GetDashboardStats(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(800), stats.TotalRequests)
	require.Equal(t, int64(4000), stats.TotalInputTokens)
	require.Equal(t, int64(1600), stats.TotalOutputTokens)
	require.Equal(t, int64(250), stats.TotalCacheCreationTokens)
	require.Equal(t, int64(550), stats.TotalCacheReadTokens)
	require.Equal(t, int64(6400), stats.TotalTokens)
	require.InDelta(t, 100.0, stats.TotalCost, 1e-9)
	require.InDelta(t, 82.0, stats.TotalActualCost, 1e-9)
	require.InDelta(t, 65.0, stats.TotalAccountCost, 1e-9)
	require.InDelta(t, 200.0, stats.AverageDurationMs, 1e-9) // (200000 - 40000) / 800

	require.Equal(t, int64(80), stats.TodayRequests)
	require.Equal(t, int64(640), stats.TodayTokens)
	require.InDelta(t, 10.0, stats.TodayCost, 1e-9)
	require.InDelta(t, 8.0, stats.TodayActualCost, 1e-9)
	require.InDelta(t, 6.5, stats.TodayAccountCost, 1e-9)
	require.Equal(t, int64(20), stats.ActiveUsers)
	require.Equal(t, int64(0), stats.HourlyActiveUsers) // clamped at 0 instead of -2
	require.Equal(t, int64(10), stats.Rpm)
	require.Equal(t, int64(1000), stats.Tpm)
	require.NoError(t, mock.ExpectationsWereMet())
}
