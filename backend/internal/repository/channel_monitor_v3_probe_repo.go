package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *channelMonitorV3Repository) UpdateIdleProbe(ctx context.Context, probe service.ChannelMonitorV3IdleProbe) error {
	if probe.Groups == nil {
		probe.Groups = []service.ChannelMonitorV3IdleProbeGroup{}
	}
	value, err := json.Marshal(probe)
	if err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `UPDATE channel_monitor_v3_config SET idle_probe = $1::jsonb WHERE id = 1`, value); err != nil {
		return fmt.Errorf("update channel monitor v3 idle probe: %w", err)
	}
	return nil
}

// SuccessCounts mirrors V2's success count: distinct requests with a charge,
// leaving out the request types V2 leaves out. Groups with bound accounts count
// requests handled by those accounts so idle prober shares real traffic awareness.
func (r *channelMonitorV3Repository) SuccessCounts(ctx context.Context, groupIDs []int64, from, to time.Time) ([]service.ChannelMonitorV3Fact, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	bindings, err := r.loadGroupAccountBindings(ctx, groupIDs)
	if err != nil {
		return nil, err
	}
	out := []service.ChannelMonitorV3Fact{}
	if len(bindings.boundGroups) > 0 {
		rows, err := r.db.QueryContext(ctx, `
			WITH ga AS (
				SELECT ag.group_id, ag.account_id
				FROM account_groups ag
				JOIN accounts a ON a.id = ag.account_id
				WHERE ag.group_id = ANY($1) AND a.deleted_at IS NULL
			)
			SELECT ga.group_id, `+channelMonitorV2ModelSQL+`,
			       COUNT(DISTINCT COALESCE(NULLIF(ul.request_id, ''), 'usage:' || ul.id::text))
			FROM ga
			JOIN usage_logs ul ON ul.account_id = ga.account_id
			WHERE ul.created_at >= $2 AND ul.created_at < $3
			  AND COALESCE(ul.request_type, 0) NOT IN (4, 6) AND `+usageLogSuccessFilterUL+`
			GROUP BY 1, 2`, pq.Array(bindings.boundGroups), from, to)
		if err != nil {
			return nil, fmt.Errorf("count channel monitor v3 account idle traffic: %w", err)
		}
		if err := scanChannelMonitorV3Rows(rows, func(rows *sql.Rows) error {
			var f service.ChannelMonitorV3Fact
			if err := rows.Scan(&f.GroupID, &f.Model, &f.Success); err != nil {
				return err
			}
			out = append(out, f)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if len(bindings.unboundGroups) > 0 {
		rows, err := r.db.QueryContext(ctx, `
			SELECT ul.group_id, `+channelMonitorV2ModelSQL+`,
			       COUNT(DISTINCT COALESCE(NULLIF(ul.request_id, ''), 'usage:' || ul.id::text))
			FROM usage_logs ul
			WHERE ul.group_id = ANY($1) AND ul.created_at >= $2 AND ul.created_at < $3
			  AND COALESCE(ul.request_type, 0) NOT IN (4, 6) AND `+usageLogSuccessFilterUL+`
			GROUP BY 1, 2`, pq.Array(bindings.unboundGroups), from, to)
		if err != nil {
			return nil, fmt.Errorf("count channel monitor v3 idle traffic: %w", err)
		}
		if err := scanChannelMonitorV3Rows(rows, func(rows *sql.Rows) error {
			var f service.ChannelMonitorV3Fact
			if err := rows.Scan(&f.GroupID, &f.Model, &f.Success); err != nil {
				return err
			}
			out = append(out, f)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SharedProbedGroups expands the list of visible groups that should read idle
// probes to include groups sharing at least one non-deleted account with any
// configured probed group.
func (r *channelMonitorV3Repository) SharedProbedGroups(ctx context.Context, groupIDs, configuredGroupIDs []int64) ([]int64, error) {
	if len(groupIDs) == 0 || len(configuredGroupIDs) == 0 {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT candidate.group_id
		FROM unnest($1::bigint[]) AS candidate(group_id)
		WHERE candidate.group_id = ANY($2)
		   OR EXISTS (
			SELECT 1
			FROM account_groups ag1
			JOIN accounts a ON a.id = ag1.account_id
			JOIN account_groups ag2 ON ag2.account_id = ag1.account_id
			WHERE ag1.group_id = candidate.group_id
			  AND ag2.group_id = ANY($2)
			  AND a.deleted_at IS NULL
		   )`, pq.Array(groupIDs), pq.Array(configuredGroupIDs))
	if err != nil {
		return nil, fmt.Errorf("resolve shared probed groups: %w", err)
	}
	var out []int64
	err = scanChannelMonitorV3Rows(rows, func(rows *sql.Rows) error {
		var gid int64
		if err := rows.Scan(&gid); err != nil {
			return err
		}
		out = append(out, gid)
		return nil
	})
	return out, err
}

func (r *channelMonitorV3Repository) ClaimProbe(ctx context.Context, groupID int64, model string, slot time.Time, slotMinutes int) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO channel_monitor_v3_probe_results (group_id, model, slot_start, slot_minutes)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (group_id, model, slot_start) DO NOTHING
		RETURNING id`, groupID, model, slot, slotMinutes).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("claim channel monitor v3 probe: %w", err)
	}
	return id, nil
}

func (r *channelMonitorV3Repository) FinishProbe(ctx context.Context, result service.ChannelMonitorV3ProbeResult) error {
	var accountID any
	if result.AccountID > 0 {
		accountID = result.AccountID
	}
	if _, err := r.db.ExecContext(ctx, `
		UPDATE channel_monitor_v3_probe_results
		SET outcome = $2, latency_ms = $3, error_category = $4, error_message = $5, account_id = $6,
		    cost_usd = $7, finished_at = NOW()
		WHERE id = $1`,
		result.ID, result.Outcome, result.LatencyMs, result.Category, result.ErrorMessage, accountID, result.CostUSD); err != nil {
		return fmt.Errorf("finish channel monitor v3 probe: %w", err)
	}
	return nil
}

// channelMonitorV3ProbeAtSQL is when a probe was meant to run: 30 seconds
// before the end of the slot it was taken for. Binning by it places old probes
// in the right slot even after the slot length changes.
const channelMonitorV3ProbeAtSQL = `(p.slot_start + make_interval(mins => p.slot_minutes) - INTERVAL '30 seconds')`

func (r *channelMonitorV3Repository) ProbeFacts(ctx context.Context, groupIDs []int64, from, to time.Time, interval time.Duration) ([]service.ChannelMonitorV3ProbeFact, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	bindings, err := r.loadGroupAccountBindings(ctx, groupIDs)
	if err != nil {
		return nil, err
	}
	slot := `NULL::timestamptz`
	intervalArg := ""
	if interval > 0 {
		slot = `date_bin($4::interval, ` + channelMonitorV3ProbeAtSQL + `, ` + channelMonitorV2DateBinOrigin + `)`
		intervalArg = fmt.Sprintf("%d seconds", int(interval.Seconds()))
	}
	out := []service.ChannelMonitorV3ProbeFact{}
	scanProbe := func(rows *sql.Rows) error {
		var f service.ChannelMonitorV3ProbeFact
		var at sql.NullTime
		if err := rows.Scan(&f.GroupID, &f.Model, &at, &f.Category, &f.Count, &f.LatencyP50Ms); err != nil {
			return err
		}
		if at.Valid {
			f.Slot = at.Time.UTC()
		}
		out = append(out, f)
		return nil
	}

	if len(bindings.boundGroups) > 0 {
		args := []any{pq.Array(bindings.boundGroups), from, to}
		if interval > 0 {
			args = append(args, intervalArg)
		}
		rows, err := r.db.QueryContext(ctx, `
			WITH ga AS (
				SELECT ag.group_id, ag.account_id
				FROM account_groups ag
				JOIN accounts a ON a.id = ag.account_id
				WHERE ag.group_id = ANY($1) AND a.deleted_at IS NULL
			),
			matched AS (
				SELECT DISTINCT ga.group_id, p.id, p.model, p.slot_start, p.slot_minutes, p.error_category, p.latency_ms
				FROM ga
				JOIN channel_monitor_v3_probe_results p ON p.account_id = ga.account_id
				WHERE p.outcome <> 'running'
				  AND p.slot_start >= $2::timestamptz - INTERVAL '1 hour' AND p.slot_start < $3
				  AND `+channelMonitorV3ProbeAtSQL+` >= $2 AND `+channelMonitorV3ProbeAtSQL+` < $3
				UNION
				SELECT p.group_id, p.id, p.model, p.slot_start, p.slot_minutes, p.error_category, p.latency_ms
				FROM channel_monitor_v3_probe_results p
				WHERE p.account_id IS NULL AND p.group_id = ANY($1) AND p.outcome <> 'running'
				  AND p.slot_start >= $2::timestamptz - INTERVAL '1 hour' AND p.slot_start < $3
				  AND `+channelMonitorV3ProbeAtSQL+` >= $2 AND `+channelMonitorV3ProbeAtSQL+` < $3
			)
			SELECT p.group_id, p.model, `+slot+`, p.error_category, COUNT(*),
			       COALESCE(percentile_disc(0.5) WITHIN GROUP (ORDER BY p.latency_ms), 0)
			FROM matched p
			GROUP BY 1, 2, 3, 4`, args...)
		if err != nil {
			return nil, fmt.Errorf("load channel monitor v3 account probes: %w", err)
		}
		if err := scanChannelMonitorV3Rows(rows, scanProbe); err != nil {
			return nil, err
		}
	}

	if len(bindings.unboundGroups) > 0 {
		args := []any{pq.Array(bindings.unboundGroups), from, to}
		if interval > 0 {
			args = append(args, intervalArg)
		}
		// Slots are at most an hour long, so the slot_start bound keeps the index usable.
		rows, err := r.db.QueryContext(ctx, `
			SELECT p.group_id, p.model, `+slot+`, p.error_category, COUNT(*),
			       COALESCE(percentile_disc(0.5) WITHIN GROUP (ORDER BY p.latency_ms), 0)
			FROM channel_monitor_v3_probe_results p
			WHERE p.group_id = ANY($1) AND p.outcome <> 'running'
			  AND p.slot_start >= $2::timestamptz - INTERVAL '1 hour' AND p.slot_start < $3
			  AND `+channelMonitorV3ProbeAtSQL+` >= $2 AND `+channelMonitorV3ProbeAtSQL+` < $3
			GROUP BY 1, 2, 3, 4`, args...)
		if err != nil {
			return nil, fmt.Errorf("load channel monitor v3 probes: %w", err)
		}
		if err := scanChannelMonitorV3Rows(rows, scanProbe); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *channelMonitorV3Repository) ProbeStats(ctx context.Context, since time.Time) ([]service.ChannelMonitorV3IdleProbeStat, error) {
	rows, err := r.db.QueryContext(ctx, `
		WITH latest AS (
			SELECT DISTINCT ON (group_id) group_id, started_at, model, outcome, latency_ms, error_category, error_message
			FROM channel_monitor_v3_probe_results
			WHERE outcome <> 'running'
			ORDER BY group_id, slot_start DESC, id DESC
		), recent AS (
			SELECT group_id, COUNT(*) AS probes, COUNT(*) FILTER (WHERE outcome = 'failure') AS failures,
			       COALESCE(SUM(cost_usd), 0)::float8 AS cost
			FROM channel_monitor_v3_probe_results
			WHERE outcome <> 'running' AND started_at >= $1
			GROUP BY group_id
		)
		SELECT l.group_id, COALESCE(r.probes, 0), COALESCE(r.failures, 0), COALESCE(r.cost, 0),
		       l.started_at, l.model, l.outcome, l.latency_ms, l.error_category, l.error_message
		FROM latest l LEFT JOIN recent r ON r.group_id = l.group_id
		ORDER BY l.group_id`, since)
	if err != nil {
		return nil, fmt.Errorf("load channel monitor v3 probe stats: %w", err)
	}
	out := []service.ChannelMonitorV3IdleProbeStat{}
	err = scanChannelMonitorV3Rows(rows, func(rows *sql.Rows) error {
		var stat service.ChannelMonitorV3IdleProbeStat
		var at time.Time
		var latency sql.NullInt64
		if err := rows.Scan(&stat.GroupID, &stat.Probes, &stat.Failures, &stat.CostUSD, &at, &stat.LastModel,
			&stat.LastOutcome, &latency, &stat.LastCategory, &stat.LastError); err != nil {
			return err
		}
		at = at.UTC()
		stat.LastAt = &at
		if latency.Valid {
			stat.LastLatencyMs = &latency.Int64
		}
		out = append(out, stat)
		return nil
	})
	return out, err
}

func (r *channelMonitorV3Repository) PruneProbes(ctx context.Context, before time.Time) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM channel_monitor_v3_probe_results WHERE slot_start < $1`, before); err != nil {
		return fmt.Errorf("prune channel monitor v3 probes: %w", err)
	}
	return nil
}
