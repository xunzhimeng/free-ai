package repository

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/Wei-Shaw/sub2api/migrations"
	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestApplyMigrationsFS_NonTransactionalMigration_PerfHotReadIndexesDropsInvalidIndexesBeforeRetry(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	prepareMigrationsBootstrapExpectations(mock)
	mock.ExpectQuery("SELECT checksum FROM schema_migrations WHERE filename = \\$1").
		WithArgs(perfHotReadIndexesMigration).
		WillReturnError(sql.ErrNoRows)

	for _, indexName := range perfHotReadIndexes {
		mock.ExpectQuery("SELECT EXISTS \\(").
			WithArgs(indexName).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
		mock.ExpectExec("DROP INDEX CONCURRENTLY IF EXISTS " + indexName).
			WillReturnResult(sqlmock.NewResult(0, 0))
	}

	mock.ExpectExec("CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_user_id_desc").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations \\(filename, checksum\\) VALUES \\(\\$1, \\$2\\)").
		WithArgs(perfHotReadIndexesMigration, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("SELECT pg_advisory_unlock\\(\\$1\\)").
		WithArgs(migrationsAdvisoryLockID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	fsys := fstest.MapFS{
		perfHotReadIndexesMigration: &fstest.MapFile{
			Data: []byte("CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_user_id_desc ON usage_logs (user_id, id DESC);\n"),
		},
	}

	err = applyMigrationsFS(context.Background(), db, fsys)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestValidateMigrationExecutionMode_DropIndexNamedCreatedAt(t *testing.T) {
	nonTx, err := validateMigrationExecutionMode(
		"435_drop_redundant_usage_logs_indexes_notx.sql",
		"DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_api_key_created_at;\n",
	)
	require.NoError(t, err)
	require.True(t, nonTx)
}

func TestApplyMigrationsFS_NonTransactionalMigration_RankingsAndPaymentOrdersDropInvalidIndex(t *testing.T) {
	tests := []struct {
		name      string
		migration string
		indexName string
		sql       string
	}{
		{
			name:      "457 rankings usage_logs index",
			migration: rankingsUsageLogIndexMigration,
			indexName: rankingsUsageLogIndex,
			sql:       "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_created_at_user_id ON usage_logs (created_at, user_id);\n",
		},
		{
			name:      "460 payment_orders user_type_status index",
			migration: paymentOrdersUserTypeStatusIndexMigration,
			indexName: paymentOrdersUserTypeStatusIndex,
			sql:       "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_payment_orders_user_type_status ON payment_orders (user_id, order_type, status);\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()

			prepareMigrationsBootstrapExpectations(mock)
			mock.ExpectQuery("SELECT checksum FROM schema_migrations WHERE filename = \\$1").
				WithArgs(tc.migration).
				WillReturnError(sql.ErrNoRows)

			mock.ExpectQuery("SELECT EXISTS \\(").
				WithArgs(tc.indexName).
				WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
			mock.ExpectExec("DROP INDEX CONCURRENTLY IF EXISTS " + tc.indexName).
				WillReturnResult(sqlmock.NewResult(0, 0))

			mock.ExpectExec("CREATE INDEX CONCURRENTLY IF NOT EXISTS " + tc.indexName).
				WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectExec("INSERT INTO schema_migrations \\(filename, checksum\\) VALUES \\(\\$1, \\$2\\)").
				WithArgs(tc.migration, sqlmock.AnyArg()).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectExec("SELECT pg_advisory_unlock\\(\\$1\\)").
				WithArgs(migrationsAdvisoryLockID).
				WillReturnResult(sqlmock.NewResult(0, 1))

			fsys := fstest.MapFS{
				tc.migration: &fstest.MapFile{Data: []byte(tc.sql)},
			}
			require.NoError(t, applyMigrationsFS(context.Background(), db, fsys))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestMigrationsFS_456_457_460_ConcurrentIndexLayout(t *testing.T) {
	_, err := fs.ReadFile(migrations.FS, "457_rankings_usage_log_index.sql")
	require.Error(t, err, "legacy transactional 457 migration must be removed")

	m456, err := fs.ReadFile(migrations.FS, "456_first_recharge_promo.sql")
	require.NoError(t, err)
	require.NotContains(t, string(m456), "idx_payment_orders_user_type_status")
	nonTx456, err := validateMigrationExecutionMode("456_first_recharge_promo.sql", string(m456))
	require.NoError(t, err)
	require.False(t, nonTx456)

	m457, err := fs.ReadFile(migrations.FS, rankingsUsageLogIndexMigration)
	require.NoError(t, err)
	require.Contains(t, string(m457), "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_created_at_user_id")
	nonTx457, err := validateMigrationExecutionMode(rankingsUsageLogIndexMigration, string(m457))
	require.NoError(t, err)
	require.True(t, nonTx457)

	m460, err := fs.ReadFile(migrations.FS, paymentOrdersUserTypeStatusIndexMigration)
	require.NoError(t, err)
	require.Contains(t, string(m460), "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_payment_orders_user_type_status")
	nonTx460, err := validateMigrationExecutionMode(paymentOrdersUserTypeStatusIndexMigration, string(m460))
	require.NoError(t, err)
	require.True(t, nonTx460)
}
