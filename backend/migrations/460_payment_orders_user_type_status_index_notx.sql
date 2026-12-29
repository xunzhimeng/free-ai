-- 支付订单按用户/类型/状态查询复合索引（新人首充历史完成订单判定，非事务 CONCURRENTLY 建索引避免锁表）
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_payment_orders_user_type_status
    ON payment_orders (user_id, order_type, status);
