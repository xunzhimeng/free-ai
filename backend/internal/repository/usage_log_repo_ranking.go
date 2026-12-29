package repository

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// QueryTenantUserRankingSnapshot 按租户（主站 subsite_id IS NULL / 子站 subsite_id = $3）聚合周期内真实扣费消费排行。
func (r *usageLogRepository) QueryTenantUserRankingSnapshot(
	ctx context.Context,
	subsiteID *int64,
	startTime, endTime time.Time,
) ([]service.SiteRankingSnapshotEntry, error) {
	if subsiteID != nil && *subsiteID > 0 {
		return r.queryUserRankingSnapshot(ctx, "AND subsite_id = $3", []any{*subsiteID}, startTime, endTime)
	}
	return r.queryUserRankingSnapshot(ctx, "AND subsite_id IS NULL", nil, startTime, endTime)
}

// QueryGlobalUserRankingSnapshot 聚合全部站点（主站 + 所有子站未删除用户）的周期消费排行，仅用于管理员全局视角。
func (r *usageLogRepository) QueryGlobalUserRankingSnapshot(
	ctx context.Context,
	startTime, endTime time.Time,
) ([]service.SiteRankingSnapshotEntry, error) {
	return r.queryUserRankingSnapshot(ctx, "", nil, startTime, endTime)
}

func (r *usageLogRepository) queryUserRankingSnapshot(
	ctx context.Context,
	subsiteFilterSQL string,
	extraArgs []any,
	startTime, endTime time.Time,
) ([]service.SiteRankingSnapshotEntry, error) {
	startUTC := startTime.UTC()
	endUTC := endTime.UTC()
	if !endUTC.After(startUTC) {
		return []service.SiteRankingSnapshotEntry{}, nil
	}

	var entries []service.SiteRankingSnapshotEntry
	err := r.withAnalyticsTimeout(ctx, func(exec sqlExecutor) error {
		query := `
			WITH agg AS (
				SELECT u.user_id,
				       COALESCE(SUM(u.actual_cost), 0)::double precision AS actual_cost,
				       COUNT(*)::bigint AS requests,
				       COALESCE(SUM(
				           COALESCE(u.input_tokens, 0)::bigint +
				           COALESCE(u.output_tokens, 0)::bigint +
				           COALESCE(u.cache_creation_tokens, 0)::bigint +
				           COALESCE(u.cache_read_tokens, 0)::bigint
				       ), 0)::bigint AS tokens
				FROM usage_logs u
				WHERE u.created_at >= $1
				  AND u.created_at < $2
				  AND u.user_id IN (
				      SELECT id FROM users WHERE deleted_at IS NULL ` + subsiteFilterSQL + `
				  )
				GROUP BY u.user_id
				HAVING COALESCE(SUM(u.actual_cost), 0) > 0
			)
			SELECT agg.user_id,
			       COALESCE(us.username, ''),
			       COALESCE(us.email, ''),
			       agg.actual_cost,
			       agg.requests,
			       agg.tokens
			FROM agg
			JOIN users us ON us.id = agg.user_id
			ORDER BY agg.actual_cost DESC, agg.tokens DESC, agg.requests DESC, agg.user_id ASC
		`
		args := make([]any, 0, 2+len(extraArgs))
		args = append(args, startUTC, endUTC)
		args = append(args, extraArgs...)

		rows, err := exec.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()

		entries = make([]service.SiteRankingSnapshotEntry, 0, 64)
		for rows.Next() {
			var item service.SiteRankingSnapshotEntry
			if err := rows.Scan(
				&item.UserID,
				&item.Username,
				&item.Email,
				&item.ActualCost,
				&item.Requests,
				&item.Tokens,
			); err != nil {
				return err
			}
			entries = append(entries, item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}
