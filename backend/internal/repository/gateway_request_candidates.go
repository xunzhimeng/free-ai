package repository

import (
	"context"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	dbaccount "github.com/Wei-Shaw/sub2api/ent/account"
	dbaccountgroup "github.com/Wei-Shaw/sub2api/ent/accountgroup"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.GatewayRequestCandidateReader = (*accountRepository)(nil)

// This request-only SELECT never expands the platform bucket queries. It reads
// policy, explicit membership, credentials and runtime state in one SQL snapshot.
func (r *accountRepository) ListGatewayRequestCandidates(ctx context.Context, groupID int64, target string) ([]service.Account, *service.Group, error) {
	if groupID <= 0 || !domain.IsConcretePlatform(target) {
		return nil, nil, nil
	}
	return withGatewayReadSnapshot(ctx, r, func(ctx context.Context, reader *accountRepository) ([]service.Account, *service.Group, error) {
		return reader.gatewayRequestCandidates(ctx, groupID, target)
	})
}

func (r *accountRepository) gatewayRequestCandidates(ctx context.Context, groupID int64, target string) ([]service.Account, *service.Group, error) {
	g, err := r.client.Group.Get(ctx, groupID)
	if err != nil {
		return nil, nil, translatePersistenceError(err, service.ErrGroupNotFound, nil)
	}
	group := groupEntityToService(g)
	if g.DeletedAt != nil || !group.IsActive() || (group.Platform != target && group.Platform != service.PlatformComposite) || group.RequireOAuthOnly {
		return nil, group, nil
	}
	ids, err := observerAccountQuery(ctx, r.client.Account.Query()).Where(
		dbaccount.PlatformEQ(service.PlatformGateway), dbaccount.TypeEQ(service.AccountTypeGateway),
		dbaccount.StatusEQ(service.StatusActive), dbaccount.SchedulableEQ(true),
		dbaccount.HasAccountGroupsWith(dbaccountgroup.GroupIDEQ(groupID)),
	).Order(dbent.Asc(dbaccount.FieldPriority), dbent.Asc(dbaccount.FieldID)).IDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	accounts := make([]service.Account, 0, len(ids))
	for _, id := range ids {
		account, _, err := r.gatewayRequestAccount(ctx, id, groupID)
		if err != nil {
			return nil, nil, err
		}
		accounts = append(accounts, *account)
	}
	return accounts, group, nil
}

// ListGatewayModelCatalogByGroupIDs loads all active, schedulable gateway
// accounts bound to any of the requested group IDs in one read-only
// repeatable-read snapshot, avoiding N+1 transactions when refreshing Model Plaza.
func (r *accountRepository) ListGatewayModelCatalogByGroupIDs(ctx context.Context, groupIDs []int64) (map[int64][]service.Account, error) {
	ids := uniquePositiveInt64s(groupIDs)
	result := make(map[int64][]service.Account, len(ids))
	for _, id := range ids {
		result[id] = nil
	}
	if len(ids) == 0 {
		return result, nil
	}
	loaded, _, err := withGatewayReadSnapshot(ctx, r, func(txCtx context.Context, reader *accountRepository) (map[int64][]service.Account, *service.Group, error) {
		out := make(map[int64][]service.Account, len(ids))
		for _, id := range ids {
			out[id] = nil
		}
		for start := 0; start < len(ids); start += 200 {
			end := min(start+200, len(ids))
			batch := ids[start:end]
			rows, err := observerAccountQuery(txCtx, reader.client.Account.Query()).Where(
				dbaccount.PlatformEQ(service.PlatformGateway),
				dbaccount.TypeEQ(service.AccountTypeGateway),
				dbaccount.StatusEQ(service.StatusActive),
				dbaccount.SchedulableEQ(true),
				dbaccount.HasAccountGroupsWith(dbaccountgroup.GroupIDIn(batch...)),
			).Order(dbent.Asc(dbaccount.FieldPriority), dbent.Asc(dbaccount.FieldID)).All(txCtx)
			if err != nil {
				return nil, nil, err
			}
			if len(rows) == 0 {
				continue
			}
			accounts, err := reader.accountsToService(txCtx, rows)
			if err != nil {
				return nil, nil, err
			}
			accountIDs := make([]int64, 0, len(accounts))
			for i := range accounts {
				accountIDs = append(accountIDs, accounts[i].ID)
			}
			paused, err := performancePaused(txCtx, clientFromContext(txCtx, reader.client), accountIDs)
			if err != nil {
				return nil, nil, err
			}
			selected := make(map[int64]bool, len(batch))
			for _, id := range batch {
				selected[id] = true
			}
			for i := range accounts {
				accounts[i].PerformancePaused = paused[accounts[i].ID]
				for _, gid := range accounts[i].GroupIDs {
					if selected[gid] {
						out[gid] = append(out[gid], accounts[i])
					}
				}
			}
		}
		return out, nil, nil
	})
	if err != nil {
		return nil, err
	}
	return loaded, nil
}
