package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestTrendRangeMatchesAggregateBuckets_Timezones(t *testing.T) {
	tests := []struct {
		name        string
		zone        string
		start       string
		end         string
		granularity string
		want        bool
	}{
		{"utc_day_negative_offset", "UTC", "2026-09-29T20:00:00-04:00", "2026-09-30T20:00:00-04:00", "day", true},
		{"shanghai_local_midnight_day", "Asia/Shanghai", "2026-09-30T00:00:00+08:00", "2026-10-01T00:00:00+08:00", "day", true},
		{"shanghai_local_hour", "Asia/Shanghai", "2026-09-30T01:00:00+08:00", "2026-09-30T05:00:00+08:00", "hour", true},
		{"shanghai_utc_midnight_misaligned", "Asia/Shanghai", "2026-09-30T00:00:00Z", "2026-10-01T00:00:00Z", "day", false},
		{"kolkata_half_hour_offset", "Asia/Kolkata", "2026-09-30T00:00:00+05:30", "2026-10-01T00:00:00+05:30", "hour", false},
		{"kathmandu_quarter_hour_offset", "Asia/Kathmandu", "2026-09-30T00:00:00+05:45", "2026-10-01T00:00:00+05:45", "hour", false},
		{"ny_dst_spring_day", "America/New_York", "2026-03-08T00:00:00-05:00", "2026-03-09T00:00:00-04:00", "day", false},
		{"ny_dst_fall_day", "America/New_York", "2026-11-01T00:00:00-04:00", "2026-11-02T00:00:00-05:00", "day", false},
		{"ny_dst_same_offset_crossing_summer", "America/New_York", "2026-01-10T00:00:00-05:00", "2026-11-20T00:00:00-05:00", "day", false},
		{"lord_howe_half_hour_dst", "Australia/Lord_Howe", "2026-10-03T00:00:00Z", "2026-10-05T00:00:00Z", "hour", false},
		{"range_over_400_days", "UTC", "2025-01-01T00:00:00Z", "2026-05-01T00:00:00Z", "day", false},
		{"unsupported_granularity", "UTC", "2026-09-30T00:00:00Z", "2026-10-01T00:00:00Z", "week", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			require.NoError(t, err)
			repo := &usageLogRepository{configuredTimezone: configuredTimezone{location: loc}}
			start, err := time.Parse(time.RFC3339Nano, tc.start)
			require.NoError(t, err)
			end, err := time.Parse(time.RFC3339Nano, tc.end)
			require.NoError(t, err)
			require.Equal(t, tc.want, repo.trendRangeMatchesAggregateBuckets(start, end, tc.granularity))
		})
	}
}

func TestGetUsageTrends_SinglePassCTEAndAnalyticsTimeout(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	t.Run("api_key_trend", func(t *testing.T) {
		db, mock := newSQLMock(t)
		repo := newUsageLogRepositoryWithSQL(nil, db)

		mock.ExpectBegin()
		mock.ExpectExec(`SET LOCAL statement_timeout='15000ms'`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(`(?s)WITH bucketed AS.*FROM usage_logs u.*top_keys AS.*FROM bucketed`).
			WithArgs(start, end, 5).
			WillReturnRows(sqlmock.NewRows([]string{"date", "api_key_id", "key_name", "requests", "tokens"}).
				AddRow("2026-09-01", 7, "main", 3, 120))
		mock.ExpectCommit()

		got, err := repo.GetAPIKeyUsageTrend(context.Background(), start, end, "day", 5)
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, int64(7), got[0].APIKeyID)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user_trend_actual_cost", func(t *testing.T) {
		db, mock := newSQLMock(t)
		repo := newUsageLogRepositoryWithSQL(nil, db)

		mock.ExpectBegin()
		mock.ExpectExec(`SET LOCAL statement_timeout='15000ms'`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(`(?s)WITH bucketed AS.*FROM usage_logs u.*ORDER BY SUM\(actual_cost\) DESC, user_id ASC`).
			WithArgs(start, end, 3).
			WillReturnRows(sqlmock.NewRows([]string{"date", "user_id", "email", "username", "requests", "tokens", "cost", "actual_cost"}).
				AddRow("2026-09-01", 11, "u@example.com", "alice", 2, 80, 1.5, 1.2))
		mock.ExpectCommit()

		got, err := repo.GetUserUsageTrend(context.Background(), start, end, "day", 3, "actual_cost")
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, int64(11), got[0].UserID)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestDashboardStats_CollapsedQueries(t *testing.T) {
	t.Run("user_dashboard_3_queries", func(t *testing.T) {
		db, mock := newSQLMock(t)
		repo := newUsageLogRepositoryWithSQL(nil, db)

		mock.ExpectBegin()
		mock.ExpectExec(`SET LOCAL statement_timeout='15000ms'`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(`(?s)COUNT\(\*\).*FILTER \(WHERE status = \$2\).*FROM api_keys`).
			WithArgs(int64(42), service.StatusActive).
			WillReturnRows(sqlmock.NewRows([]string{"total_api_keys", "active_api_keys"}).AddRow(5, 3))
		mock.ExpectQuery(`(?s)FROM usage_logs\s+WHERE user_id = \$1`).
			WithArgs(int64(42), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"total_requests", "total_input_tokens", "total_output_tokens",
				"total_cache_creation_tokens", "total_cache_read_tokens",
				"total_cost", "total_actual_cost", "avg_duration_ms",
				"today_requests", "today_input_tokens", "today_output_tokens",
				"today_cache_creation_tokens", "today_cache_read_tokens",
				"today_cost", "today_actual_cost",
				"rpm_requests", "rpm_tokens",
			}).AddRow(10, 100, 50, 10, 20, 2.5, 2.0, 150.0, 4, 40, 20, 4, 8, 1.0, 0.8, 15, 250))
		mock.ExpectQuery(`(?s)FROM usage_logs ul.*LEFT JOIN groups g.*GROUP BY`).
			WithArgs(int64(42), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"platform", "total_requests", "total_tokens", "total_actual_cost",
				"today_requests", "today_tokens", "today_actual_cost",
			}).AddRow("openai", 10, 180, 2.0, 4, 72, 0.8))
		mock.ExpectCommit()

		stats, err := repo.GetUserDashboardStats(context.Background(), 42)
		require.NoError(t, err)
		require.Equal(t, int64(5), stats.TotalAPIKeys)
		require.Equal(t, int64(3), stats.ActiveAPIKeys)
		require.Equal(t, int64(180), stats.TotalTokens)
		require.Equal(t, int64(72), stats.TodayTokens)
		require.Equal(t, int64(3), stats.Rpm)
		require.Equal(t, int64(50), stats.Tpm)
		require.Len(t, stats.ByPlatform, 1)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("api_key_dashboard_1_query", func(t *testing.T) {
		db, mock := newSQLMock(t)
		repo := newUsageLogRepositoryWithSQL(nil, db)

		mock.ExpectBegin()
		mock.ExpectExec(`SET LOCAL statement_timeout='15000ms'`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(`(?s)FROM usage_logs\s+WHERE api_key_id = \$1`).
			WithArgs(int64(99), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"total_requests", "total_input_tokens", "total_output_tokens",
				"total_cache_creation_tokens", "total_cache_read_tokens",
				"total_cost", "total_actual_cost", "avg_duration_ms",
				"today_requests", "today_input_tokens", "today_output_tokens",
				"today_cache_creation_tokens", "today_cache_read_tokens",
				"today_cost", "today_actual_cost",
				"rpm_requests", "rpm_tokens",
			}).AddRow(8, 80, 40, 5, 15, 1.2, 1.0, 90.0, 2, 20, 10, 0, 5, 0.3, 0.25, 10, 500))
		mock.ExpectCommit()

		stats, err := repo.GetAPIKeyDashboardStats(context.Background(), 99)
		require.NoError(t, err)
		require.Equal(t, int64(140), stats.TotalTokens)
		require.Equal(t, int64(35), stats.TodayTokens)
		require.Equal(t, int64(2), stats.Rpm)
		require.Equal(t, int64(100), stats.Tpm)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestOpsRepositoryListRequestDetails_BranchPushdown(t *testing.T) {
	start := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	userID := int64(7)
	model := "gpt-5"

	t.Run("success_only_skips_error_branch", func(t *testing.T) {
		db, mock := newSQLMock(t)
		repo := &opsRepository{db: db}

		mock.ExpectQuery(`(?s)FROM usage_logs ul.*WHERE ul\.created_at >= \$1 AND ul\.created_at < \$2 AND ul\.user_id = \$3 AND ul\.model = \$4 AND ul\.request_id = \$5`).
			WithArgs(start, end, userID, model, "req-1").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery(`(?s)FROM usage_logs ul`).
			WithArgs(start, end, userID, model, "req-1", 20, 0).
			WillReturnRows(sqlmock.NewRows([]string{
				"kind", "created_at", "request_id", "platform", "model", "duration_ms", "first_token_ms",
				"status_code", "error_id", "phase", "severity", "message", "user_id", "api_key_id", "account_id", "group_id", "stream",
			}))

		items, total, err := repo.ListRequestDetails(context.Background(), &service.OpsRequestDetailFilter{
			StartTime: &start,
			EndTime:   &end,
			Kind:      "success",
			UserID:    &userID,
			Model:     model,
			RequestID: "req-1",
			Page:      1,
			PageSize:  20,
		})
		require.NoError(t, err)
		require.EqualValues(t, 0, total)
		require.Empty(t, items)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("error_only_pushes_into_error_branch", func(t *testing.T) {
		db, mock := newSQLMock(t)
		repo := &opsRepository{db: db}

		mock.ExpectQuery(`(?s)FROM ops_error_logs o.*o\.user_id = \$3.*o\.model = \$4.*o\.request_id = \$5`).
			WithArgs(start, end, userID, model, "req-e").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery(`(?s)FROM ops_error_logs o`).
			WithArgs(start, end, userID, model, "req-e", 20, 0).
			WillReturnRows(sqlmock.NewRows([]string{
				"kind", "created_at", "request_id", "platform", "model", "duration_ms", "first_token_ms",
				"status_code", "error_id", "phase", "severity", "message", "user_id", "api_key_id", "account_id", "group_id", "stream",
			}))

		_, _, err := repo.ListRequestDetails(context.Background(), &service.OpsRequestDetailFilter{
			StartTime: &start,
			EndTime:   &end,
			Kind:      "error",
			UserID:    &userID,
			Model:     model,
			RequestID: "req-e",
			Page:      1,
			PageSize:  20,
		})
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestGetUsageTrendFromAggregates_TimezoneFormatting(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	start, err := time.Parse(time.RFC3339, "2026-09-30T00:00:00+08:00")
	require.NoError(t, err)
	end, err := time.Parse(time.RFC3339, "2026-10-01T00:00:00+08:00")
	require.NoError(t, err)

	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	repo.configuredTimezone = configuredTimezone{location: loc}

	mock.ExpectBegin()
	mock.ExpectExec(`SET LOCAL statement_timeout='15000ms'`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`(?s)FROM usage_dashboard_daily.*bucket_date >= \$1::date AND bucket_date < \$2::date`).
		WithArgs("2026-09-30", "2026-10-01").
		WillReturnRows(sqlmock.NewRows([]string{
			"date", "requests", "input_tokens", "output_tokens", "cache_creation_tokens",
			"cache_read_tokens", "total_tokens", "cost", "actual_cost",
		}).AddRow("2026-09-30", 5, 10, 20, 0, 0, 30, 1.0, 0.9))
	mock.ExpectCommit()

	rows, err := repo.getUsageTrendFromAggregates(context.Background(), start, end, "day")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "2026-09-30", rows[0].Date)
	require.NoError(t, mock.ExpectationsWereMet())

	// Also verify hourly passes AT TIME ZONE $3.
	mock.ExpectBegin()
	mock.ExpectExec(`SET LOCAL statement_timeout='15000ms'`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`(?s)TO_CHAR\(bucket_start AT TIME ZONE \$3.*FROM usage_dashboard_hourly`).
		WithArgs(start.UTC(), end.UTC(), "Asia/Shanghai").
		WillReturnRows(sqlmock.NewRows([]string{
			"date", "requests", "input_tokens", "output_tokens", "cache_creation_tokens",
			"cache_read_tokens", "total_tokens", "cost", "actual_cost",
		}).AddRow("2026-09-30 00:00", 1, 2, 3, 0, 0, 5, 0.1, 0.1))
	mock.ExpectCommit()

	hourly, err := repo.getUsageTrendFromAggregates(context.Background(), start, end, "hour")
	require.NoError(t, err)
	require.Len(t, hourly, 1)
	require.True(t, strings.HasPrefix(hourly[0].Date, "2026-09-30"))
	require.NoError(t, mock.ExpectationsWereMet())
}
