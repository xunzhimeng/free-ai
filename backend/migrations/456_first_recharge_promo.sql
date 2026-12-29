-- 新人限时首充阶梯加赠促销 + 邀请返现默认有效期升级至 60 天
-- 1. 幂等将仍处于旧默认 30 天的邀请返现有效期升级为 60 天
UPDATE settings
SET value = '60',
    updated_at = NOW()
WHERE key = 'affiliate_rebate_validity_days'
  AND value = '30';

INSERT INTO settings (key, value, updated_at)
VALUES ('affiliate_rebate_validity_days', '60', NOW())
ON CONFLICT (key) DO NOTHING;

-- 2. 扩展 user_affiliate_rebate_grants 独立有效期钱包，支持平台非邀请类促销赠金（ledger_id 可空 + source_type='first_recharge_bonus'）
ALTER TABLE user_affiliate_rebate_grants
    ALTER COLUMN ledger_id DROP NOT NULL;

DO $$
DECLARE
    c RECORD;
BEGIN
    FOR c IN
        SELECT con.conname
        FROM pg_constraint con
        JOIN pg_class rel ON rel.oid = con.conrelid
        JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
        WHERE rel.relname = 'user_affiliate_rebate_grants'
          AND nsp.nspname = current_schema()
          AND con.contype = 'c'
          AND pg_get_constraintdef(con.oid) ILIKE '%source_type%'
    LOOP
        EXECUTE format('ALTER TABLE user_affiliate_rebate_grants DROP CONSTRAINT IF EXISTS %I', c.conname);
    END LOOP;
END $$;

ALTER TABLE user_affiliate_rebate_grants
    ADD CONSTRAINT chk_aff_rebate_grants_source_type
    CHECK (source_type IN ('recharge', 'redeem', 'admin', 'legacy_migration', 'first_recharge_bonus'));

CREATE UNIQUE INDEX IF NOT EXISTS idx_aff_rebate_grants_first_recharge_order
    ON user_affiliate_rebate_grants (source_order_id, source_type)
    WHERE source_order_id IS NOT NULL AND source_type = 'first_recharge_bonus';

-- 3. 新人首充唯一认领表（履约期 ON CONFLICT (user_id) DO NOTHING 原子防双刷，同单重试幂等恢复）
CREATE TABLE IF NOT EXISTS user_first_recharge_claims (
    user_id       BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    order_id      BIGINT NOT NULL UNIQUE REFERENCES payment_orders(id) ON DELETE CASCADE,
    grant_id      BIGINT NULL REFERENCES user_affiliate_rebate_grants(id) ON DELETE SET NULL,
    bonus_amount  DECIMAL(20,8) NOT NULL CHECK (bonus_amount > 0),
    validity_days INTEGER NOT NULL DEFAULT 30 CHECK (validity_days >= 1),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE user_first_recharge_claims IS '新人首充赠金唯一认领记录（每用户最多一次，履约期原子抢占防并发双付双刷）';

-- 4. payment_orders 增加新人首充独立有效期赠金快照与生效优惠来源（绝不混入现金 amount）
ALTER TABLE payment_orders
    ADD COLUMN IF NOT EXISTS first_recharge_bonus_amount DECIMAL(20,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS first_recharge_bonus_validity_days INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS applied_promo_source VARCHAR(32) NOT NULL DEFAULT 'none';

CREATE INDEX IF NOT EXISTS idx_payment_orders_user_type_status
    ON payment_orders (user_id, order_type, status);

-- 5. 预置新人限时首充默认参数（开关默认关闭 false，预填默认 72h / 30天有效期 / 5%-8%-10% 三档 / best_of 取优）
INSERT INTO settings (key, value, updated_at)
VALUES
    ('FIRST_RECHARGE_ENABLED', 'false', NOW()),
    ('FIRST_RECHARGE_WINDOW_HOURS', '72', NOW()),
    ('FIRST_RECHARGE_BONUS_VALIDITY_DAYS', '30', NOW()),
    ('FIRST_RECHARGE_BONUS_TIERS', '[{"min_amount":10,"bonus_percent":5},{"min_amount":50,"bonus_percent":8},{"min_amount":100,"bonus_percent":10}]', NOW()),
    ('FIRST_RECHARGE_STACK_MODE', 'best_of', NOW()),
    ('FIRST_RECHARGE_NOTICE', '', NOW())
ON CONFLICT (key) DO NOTHING;
