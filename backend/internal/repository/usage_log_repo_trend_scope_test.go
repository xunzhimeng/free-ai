//go:build unit

package repository

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageTrendDailyGaps(t *testing.T) {
	tz := useGroupUsageRepositoryTestTimezone(t, "UTC")
	today := time.Now().UTC().Truncate(24 * time.Hour)
	day := func(offset int) time.Time { return today.AddDate(0, 0, offset) }
	label := func(offset int) string { return day(offset).Format(time.DateOnly) }
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := &usageLogRepository{sql: db, configuredTimezone: tz}
	rows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"date", "requests", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens", "total_tokens", "cost", "actual_cost"})
	}
	mock.ExpectQuery("FROM usage_dashboard_daily").WithArgs(label(-4), label(1)).WillReturnRows(rows().
		AddRow(label(-4), 1, 0, 0, 0, 0, 0, 2, 1).
		AddRow(label(-1), 1, 0, 0, 0, 0, 0, 4, 2).
		AddRow(label(0), 1, 0, 0, 0, 0, 0, 6, 3))
	mock.ExpectQuery(`FROM usage_logs .* OR `).WithArgs(day(-3), day(1), day(-3), day(-1), day(0), day(1)).WillReturnRows(rows().
		AddRow(label(-2), 1, 0, 0, 0, 0, 0, 8, 4).
		AddRow(label(0), 2, 0, 0, 0, 0, 0, 10, 5))
	trend, err := repo.GetUsageTrendWithUsageFilters(context.Background(), day(-4), day(1), "day", UsageLogFilters{})
	require.NoError(t, err)
	require.Len(t, trend, 4)
	for i, spend := range []float64{1, 4, 2, 5} {
		require.Equal(t, spend, trend[i].ActualCost)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageTrendAdminScope(t *testing.T) {
	tz := useGroupUsageRepositoryTestTimezone(t, "UTC")
	start := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	main := service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeMain}
	sub := service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeSubsite, SubsiteID: 42}
	for _, tc := range []struct {
		name, granularity string
		scope             service.AdminSubsiteScope
		filters           UsageLogFilters
		predicate         string
		args              []driver.Value
	}{
		{"main", "day", main, UsageLogFilters{}, "IS NULL)", []driver.Value{start, end}},
		{"subsite", "day", sub, UsageLogFilters{}, "= $3)", []driver.Value{start, end, 42}},
		{"intersection", "day", sub, UsageLogFilters{Platform: "openai", UserID: 7}, "= $3) AND platform = $4 AND user_id = $5", []driver.Value{start, end, 42, "openai", 7}},
		{"hour", "hour", main, UsageLogFilters{}, "IS NULL)", []driver.Value{start, end}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Count probes too: an aggregate error otherwise silently falls back to raw logs.
			calls := 0
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(func(expected, actual string) error {
				calls++
				return sqlmock.QueryMatcherRegexp.Match(expected, actual)
			})))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			repo := &usageLogRepository{sql: db, configuredTimezone: tz}
			ctx := service.WithAdminSubsiteScope(context.Background(), tc.scope)
			where := "FROM usage_logs WHERE created_at >= $1 AND created_at < $2 AND " +
				"EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.subsite_id " + tc.predicate
			mock.ExpectQuery(regexp.QuoteMeta(where)).WithArgs(tc.args...).WillReturnRows(sqlmock.NewRows([]string{"date"}))
			_, err = repo.GetUsageTrendWithUsageFilters(ctx, start, end, tc.granularity, tc.filters)
			require.NoError(t, err)
			require.Equal(t, 1, calls)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestUsageTrendExcludeAdmin(t *testing.T) {
	tz := useGroupUsageRepositoryTestTimezone(t, "UTC")
	start := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	main := service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeMain}

	for _, tc := range []struct {
		name      string
		scope     service.AdminSubsiteScope
		filters   UsageLogFilters
		predicate string
		args      []driver.Value
	}{
		{
			name:      "global_exclude_admin",
			filters:   UsageLogFilters{ExcludeAdmin: true},
			predicate: "NOT EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.role = $3)",
			args:      []driver.Value{start, end, service.RoleAdmin},
		},
		{
			name:      "main_scope_and_platform_exclude_admin",
			scope:     main,
			filters:   UsageLogFilters{ExcludeAdmin: true, Platform: "openai"},
			predicate: "EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.subsite_id IS NULL) AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = usage_logs.user_id AND u.role = $3) AND platform = $4",
			args:      []driver.Value{start, end, service.RoleAdmin, "openai"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(func(expected, actual string) error {
				calls++
				return sqlmock.QueryMatcherRegexp.Match(expected, actual)
			})))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			repo := &usageLogRepository{sql: db, configuredTimezone: tz}
			ctx := context.Background()
			if tc.scope.Kind != "" {
				ctx = service.WithAdminSubsiteScope(ctx, tc.scope)
			}
			where := "FROM usage_logs WHERE created_at >= $1 AND created_at < $2 AND " + tc.predicate
			mock.ExpectQuery(regexp.QuoteMeta(where)).WithArgs(tc.args...).WillReturnRows(sqlmock.NewRows([]string{"date"}))
			_, err = repo.GetUsageTrendWithUsageFilters(ctx, start, end, "day", tc.filters)
			require.NoError(t, err)
			require.Equal(t, 1, calls)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
