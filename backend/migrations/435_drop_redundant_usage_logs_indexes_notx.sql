-- Drop strictly redundant usage_logs indexes whose leftmost key columns are
-- already covered by non-partial composite indexes (including 433_).
-- Keep idx_usage_logs_group_id (covers group_id IS NULL), idx_usage_logs_created_at
-- (narrow time index), unique constraints, partial indexes, and all 433_ indexes.
DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_user_id;
DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_api_key_id;
DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_account_id;
DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_model;
DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_subscription_id;
DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_api_key_created_at;
