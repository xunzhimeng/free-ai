-- Account-level Channel Monitor V2 passive rollups for multi-site status sharing.
-- Each monitor V3 card aggregates health across the upstream account(s) bound to
-- its group (via account_groups), so multiple subsites sharing the same upstream
-- account automatically share real health, latency, cache rate, and availability
-- without sharing group-level multipliers, visibility, or unrelated accounts.

CREATE TABLE IF NOT EXISTS channel_monitor_v2_account_metrics_1m (
    bucket_start TIMESTAMPTZ NOT NULL,
    account_id BIGINT NOT NULL,
    model TEXT NOT NULL,
    success_requests BIGINT NOT NULL DEFAULT 0,
    error_requests BIGINT NOT NULL DEFAULT 0,
    input_tokens BIGINT NOT NULL DEFAULT 0,
    output_tokens BIGINT NOT NULL DEFAULT 0,
    cache_creation_tokens BIGINT NOT NULL DEFAULT 0,
    cache_read_tokens BIGINT NOT NULL DEFAULT 0,
    ttft_sum_ms BIGINT NOT NULL DEFAULT 0,
    ttft_count BIGINT NOT NULL DEFAULT 0,
    duration_sum_ms BIGINT NOT NULL DEFAULT 0,
    duration_count BIGINT NOT NULL DEFAULT 0,
    computed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (bucket_start, account_id, model)
);

CREATE INDEX IF NOT EXISTS idx_channel_monitor_v2_acct_metrics_1m_account_time
    ON channel_monitor_v2_account_metrics_1m (account_id, bucket_start DESC);

CREATE TABLE IF NOT EXISTS channel_monitor_v2_account_error_metrics_1m (
    bucket_start TIMESTAMPTZ NOT NULL,
    account_id BIGINT NOT NULL,
    model TEXT NOT NULL,
    error_category TEXT NOT NULL,
    taxonomy_version SMALLINT NOT NULL,
    error_requests BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (bucket_start, account_id, model, error_category, taxonomy_version)
);

CREATE INDEX IF NOT EXISTS idx_channel_monitor_v2_acct_errors_1m_account_time
    ON channel_monitor_v2_account_error_metrics_1m (account_id, bucket_start DESC);

CREATE TABLE IF NOT EXISTS channel_monitor_v2_account_latency_histograms_1m (
    bucket_start TIMESTAMPTZ NOT NULL,
    account_id BIGINT NOT NULL,
    model TEXT NOT NULL,
    metric TEXT NOT NULL CHECK (metric IN ('ttft', 'duration')),
    upper_bound_ms INTEGER NOT NULL,
    sample_count BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (bucket_start, account_id, model, metric, upper_bound_ms)
);

CREATE INDEX IF NOT EXISTS idx_channel_monitor_v2_acct_hist_1m_account_time
    ON channel_monitor_v2_account_latency_histograms_1m (account_id, bucket_start DESC, metric);

CREATE TABLE IF NOT EXISTS channel_monitor_v2_account_metrics_rollup (
    bucket_start TIMESTAMPTZ NOT NULL,
    bucket_seconds INTEGER NOT NULL CHECK (bucket_seconds IN (3600)),
    account_id BIGINT NOT NULL,
    model TEXT NOT NULL,
    success_requests BIGINT NOT NULL DEFAULT 0,
    error_requests BIGINT NOT NULL DEFAULT 0,
    input_tokens BIGINT NOT NULL DEFAULT 0,
    output_tokens BIGINT NOT NULL DEFAULT 0,
    cache_creation_tokens BIGINT NOT NULL DEFAULT 0,
    cache_read_tokens BIGINT NOT NULL DEFAULT 0,
    ttft_sum_ms BIGINT NOT NULL DEFAULT 0,
    ttft_count BIGINT NOT NULL DEFAULT 0,
    duration_sum_ms BIGINT NOT NULL DEFAULT 0,
    duration_count BIGINT NOT NULL DEFAULT 0,
    computed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (bucket_seconds, bucket_start, account_id, model)
);

CREATE INDEX IF NOT EXISTS idx_channel_monitor_v2_acct_metrics_rollup_account_time
    ON channel_monitor_v2_account_metrics_rollup (bucket_seconds, account_id, bucket_start DESC);

CREATE TABLE IF NOT EXISTS channel_monitor_v2_account_error_metrics_rollup (
    bucket_start TIMESTAMPTZ NOT NULL,
    bucket_seconds INTEGER NOT NULL CHECK (bucket_seconds IN (3600)),
    account_id BIGINT NOT NULL,
    model TEXT NOT NULL,
    error_category TEXT NOT NULL,
    taxonomy_version SMALLINT NOT NULL,
    error_requests BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (bucket_seconds, bucket_start, account_id, model, error_category, taxonomy_version)
);

CREATE INDEX IF NOT EXISTS idx_channel_monitor_v2_acct_errors_rollup_account_time
    ON channel_monitor_v2_account_error_metrics_rollup (bucket_seconds, account_id, bucket_start DESC);

CREATE INDEX IF NOT EXISTS idx_channel_monitor_v3_probe_results_account_slot
    ON channel_monitor_v3_probe_results (account_id, slot_start)
    WHERE account_id IS NOT NULL;
