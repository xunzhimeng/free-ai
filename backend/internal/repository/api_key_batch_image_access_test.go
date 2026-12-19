package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyRepository_HasActiveBatchImageAccess(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newAPIKeyRepositoryWithSQL(nil, db)

	mock.ExpectQuery(`(?s)SELECT EXISTS.*FROM api_keys k.*JOIN groups g ON g\.id = k\.group_id.*k\.user_id = \$1.*k\.status = \$2.*k\.team_id IS NULL.*g\.platform = \$3.*g\.allow_batch_image_generation = TRUE`).
		WithArgs(int64(42), service.StatusActive, service.PlatformGemini).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	got, err := repo.HasActiveBatchImageAccess(context.Background(), 42)
	require.NoError(t, err)
	require.True(t, got)
	require.NoError(t, mock.ExpectationsWereMet())
}
