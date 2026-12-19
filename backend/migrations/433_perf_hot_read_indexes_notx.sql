-- Non-blocking composite indexes for hot usage/filter reads and API key status counts.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_user_id_desc
    ON usage_logs (user_id, id DESC);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_api_key_id_desc
    ON usage_logs (api_key_id, id DESC);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_account_id_desc
    ON usage_logs (account_id, id DESC);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_user_group
    ON usage_logs (user_id, group_id);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_user_account
    ON usage_logs (user_id, account_id);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_user_group
    ON ops_error_logs (user_id, group_id);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_user_account
    ON ops_error_logs (user_id, account_id);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_api_keys_user_status_active
    ON api_keys (user_id, status)
    WHERE deleted_at IS NULL;
