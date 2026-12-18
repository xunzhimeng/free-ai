package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyGroupsPersistenceMembershipAndAtomicRollback(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := context.Background()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "multi-group@test.invalid")
	first, err := client.Group.Create().SetName("first").Save(ctx)
	require.NoError(t, err)
	second, err := client.Group.Create().SetName("second").Save(ctx)
	require.NoError(t, err)
	key := &service.APIKey{UserID: user.ID, Key: "sk-multi-group-test", Name: "original", Status: service.StatusActive, GroupID: &first.ID, GroupIDs: []int64{first.ID, second.ID}}
	require.NoError(t, repo.Create(ctx, key))
	got, err := repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, []int64{first.ID, second.ID}, got.GroupIDs)
	page, _, err := repo.ListByUserID(ctx, user.ID, pagination.PaginationParams{Page: 1, PageSize: 10}, service.APIKeyListFilters{GroupID: &second.ID})
	require.NoError(t, err)
	require.Len(t, page, 1)
	keys, err := repo.ListKeysByGroupID(ctx, second.ID)
	require.NoError(t, err)
	require.Equal(t, []string{key.Key}, keys)

	// A failing FK must roll back the primary-key edit and its peer bindings.
	got.Name, got.GroupIDs = "must-rollback", []int64{first.ID, 999999999}
	err = repo.Update(ctx, got, service.APIKeyUpdateFields{Name: true, GroupID: true})
	require.Error(t, err)
	unchanged, err := repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, "original", unchanged.Name)
	require.Equal(t, []int64{first.ID, second.ID}, unchanged.GroupIDs)

	unchanged.GroupID, unchanged.GroupIDs = &second.ID, []int64{second.ID}
	require.NoError(t, repo.Update(ctx, unchanged, service.APIKeyUpdateFields{GroupID: true}))
	got, err = repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, []int64{second.ID}, got.GroupIDs)
}

func TestAPIKeyGroupsOmitLegacySoftDeletedAdditionalBinding(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := context.Background()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "deleted-group@test.invalid")
	primary, err := client.Group.Create().SetName("primary").Save(ctx)
	require.NoError(t, err)
	deleted, err := client.Group.Create().SetName("deleted-extra").Save(ctx)
	require.NoError(t, err)
	inactive, err := client.Group.Create().SetName("inactive-extra").SetStatus(service.StatusDisabled).Save(ctx)
	require.NoError(t, err)
	key := &service.APIKey{UserID: user.ID, Key: "sk-deleted-extra", Name: "original", Status: service.StatusActive, GroupID: &primary.ID, GroupIDs: []int64{primary.ID, deleted.ID, inactive.ID}}
	require.NoError(t, repo.Create(ctx, key))
	// Leave the old join row in place, as pre-fix group deletion did.
	require.NoError(t, client.Group.DeleteOneID(deleted.ID).Exec(ctx))
	got, err := repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, []int64{primary.ID, inactive.ID}, got.GroupIDs)
	page, _, err := repo.ListByUserID(ctx, user.ID, pagination.PaginationParams{Page: 1, PageSize: 10}, service.APIKeyListFilters{})
	require.NoError(t, err)
	require.Len(t, page, 1)
	require.Equal(t, got.GroupIDs, page[0].GroupIDs)
	got.Name = "saved-after-deletion"
	require.NoError(t, repo.Update(ctx, got, service.APIKeyUpdateFields{Name: true, GroupID: true}))
	got, err = repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, "saved-after-deletion", got.Name)
	require.Equal(t, []int64{primary.ID, inactive.ID}, got.GroupIDs)
}

func TestAPIKeyGroupsPreserveConfiguredFailoverOrder(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := context.Background()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "ordered-group@test.invalid")
	first, err := client.Group.Create().SetName("order-first").Save(ctx)
	require.NoError(t, err)
	second, err := client.Group.Create().SetName("order-second").Save(ctx)
	require.NoError(t, err)
	third, err := client.Group.Create().SetName("order-third").Save(ctx)
	require.NoError(t, err)
	require.Greater(t, third.ID, second.ID)

	// Explicitly place higher ID (third) ahead of lower ID (second).
	wantOrder := []int64{first.ID, third.ID, second.ID}
	key := &service.APIKey{
		UserID:   user.ID,
		Key:      "sk-ordered-group-test",
		Name:     "ordered",
		Status:   service.StatusActive,
		GroupID:  &first.ID,
		GroupIDs: wantOrder,
	}
	require.NoError(t, repo.Create(ctx, key))

	got, err := repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, wantOrder, got.GroupIDs)

	// Reordering extras must persist the updated order.
	reordered := []int64{first.ID, second.ID, third.ID}
	got.GroupIDs = reordered
	require.NoError(t, repo.Update(ctx, got, service.APIKeyUpdateFields{GroupID: true}))
	got, err = repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, reordered, got.GroupIDs)
}
