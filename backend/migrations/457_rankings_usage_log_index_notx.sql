-- 站内排名与时间窗口按用户聚合复合索引（覆盖 created_at 范围 + user_id 分组，避免大表全月回表扫描）
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_created_at_user_id
    ON usage_logs (created_at, user_id);
