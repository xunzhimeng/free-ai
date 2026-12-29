-- 邀请返现独立批次钱包（默认有效期 60 天 / 可配置天数，与现金余额独立核算，不可提现退款）
CREATE TABLE IF NOT EXISTS user_affiliate_rebate_grants (
    id               BIGSERIAL PRIMARY KEY,
    user_id          BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ledger_id        BIGINT NOT NULL UNIQUE REFERENCES user_affiliate_ledger(id) ON DELETE CASCADE,
    source_user_id   BIGINT NULL REFERENCES users(id) ON DELETE SET NULL,
    source_order_id  BIGINT NULL REFERENCES payment_orders(id) ON DELETE SET NULL,
    source_type      VARCHAR(24) NOT NULL DEFAULT 'recharge'
                     CHECK (source_type IN ('recharge', 'redeem', 'admin', 'legacy_migration')),
    rate_percent     DECIMAL(5,2) NOT NULL DEFAULT 0,
    base_amount      DECIMAL(20,8) NOT NULL DEFAULT 0,
    initial_amount   DECIMAL(20,8) NOT NULL CHECK (initial_amount > 0),
    remaining_amount DECIMAL(20,8) NOT NULL CHECK (remaining_amount >= 0),
    used_amount      DECIMAL(20,8) NOT NULL DEFAULT 0 CHECK (used_amount >= 0),
    reversed_amount  DECIMAL(20,8) NOT NULL DEFAULT 0 CHECK (reversed_amount >= 0),
    expired_amount   DECIMAL(20,8) NOT NULL DEFAULT 0 CHECK (expired_amount >= 0),
    frozen_until     TIMESTAMPTZ NULL,
    expires_at       TIMESTAMPTZ NOT NULL,
    status           VARCHAR(16) NOT NULL DEFAULT 'active'
                     CHECK (status IN ('active', 'exhausted', 'expired', 'reversed')),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (remaining_amount + used_amount + reversed_amount + expired_amount = initial_amount)
);

CREATE INDEX IF NOT EXISTS idx_aff_rebate_grants_active_fifo
    ON user_affiliate_rebate_grants (user_id, expires_at ASC, id ASC)
    WHERE status = 'active' AND remaining_amount > 0;

CREATE INDEX IF NOT EXISTS idx_aff_rebate_grants_user_created
    ON user_affiliate_rebate_grants (user_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_aff_rebate_grants_expiry_sweep
    ON user_affiliate_rebate_grants (expires_at)
    WHERE status = 'active' AND remaining_amount > 0;

CREATE INDEX IF NOT EXISTS idx_aff_rebate_grants_source_order
    ON user_affiliate_rebate_grants (source_order_id)
    WHERE source_order_id IS NOT NULL;

COMMENT ON TABLE user_affiliate_rebate_grants IS '邀请返现独立批次额度表（按 expires_at FIFO 优先抵扣消费，不可转余额或提现退款）';

-- 被邀请人退款时若对应批次已被邀请人消费完毕，超出部分记入 aff_debt_amount，由后续新增返现自动冲抵，不动邀请人现金余额
ALTER TABLE user_affiliates
    ADD COLUMN IF NOT EXISTS aff_debt_amount DECIMAL(20,8) NOT NULL DEFAULT 0;

COMMENT ON COLUMN user_affiliates.aff_debt_amount IS '因被邀请人退款产生但批次已消费完的待冲抵返现欠额';

-- usage_logs 记录单次调用由邀请返现额度抵扣的金额（USD）
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS rebate_cost DECIMAL(20,10) NOT NULL DEFAULT 0;

-- 生图/视频预冻结 Hold 记录冻结的返现批次明细 [{grant_id, amount}]
ALTER TABLE batch_image_money_holds
    ADD COLUMN IF NOT EXISTS rebate_hold_detail JSONB NULL;

COMMENT ON COLUMN user_affiliate_ledger.action IS 'accrue|reverse|transfer|withdraw|expire|legacy_migration';

-- 存量负数 aff_quota（历史退款穿透）迁入 aff_debt_amount 并归零
UPDATE user_affiliates
SET aff_debt_amount = aff_debt_amount + (-aff_quota),
    aff_quota = 0,
    updated_at = NOW()
WHERE aff_quota < 0;

-- 存量正数未转出 aff_quota 自动一次性迁入 60 天有效期的独立返现批次，并写审计 ledger、归零 aff_quota（幂等）
WITH drained AS (
    UPDATE user_affiliates
    SET aff_quota = 0,
        updated_at = NOW()
    WHERE aff_quota > 0
    RETURNING user_id, aff_quota AS amount, aff_frozen_quota, aff_history_quota
),
ledgers AS (
    INSERT INTO user_affiliate_ledger (
        user_id,
        action,
        amount,
        aff_quota_after,
        aff_frozen_quota_after,
        aff_history_quota_after,
        created_at,
        updated_at
    )
    SELECT d.user_id,
           'legacy_migration',
           d.amount,
           0,
           d.aff_frozen_quota,
           d.aff_history_quota,
           NOW(),
           NOW()
    FROM drained d
    RETURNING id, user_id, amount
)
INSERT INTO user_affiliate_rebate_grants (
    user_id,
    ledger_id,
    source_type,
    rate_percent,
    base_amount,
    initial_amount,
    remaining_amount,
    expires_at,
    status,
    created_at,
    updated_at
)
SELECT l.user_id,
       l.id,
       'legacy_migration',
       0,
       0,
       l.amount,
       l.amount,
       NOW() + INTERVAL '60 days',
       'active',
       NOW(),
       NOW()
FROM ledgers l;

-- 存量仍在冻结期内的历史 accrue 流水同步建立批次并归零旧池 aff_frozen_quota（幂等）
WITH legacy_frozen AS (
    SELECT a.id AS ledger_id,
           a.user_id,
           a.source_user_id,
           a.source_order_id,
           COALESCE(a.base_amount, 0) AS base_amount,
           (a.amount + COALESCE(rev.total, 0)) AS net_amount,
           a.frozen_until,
           a.created_at
    FROM user_affiliate_ledger a
    LEFT JOIN LATERAL (
        SELECT SUM(r.amount) AS total
        FROM user_affiliate_ledger r
        WHERE r.source_ledger_id = a.id AND r.action = 'reverse'
    ) rev ON TRUE
    WHERE a.action = 'accrue'
      AND a.frozen_until IS NOT NULL
      AND (a.amount + COALESCE(rev.total, 0)) > 0
      AND NOT EXISTS (
          SELECT 1 FROM user_affiliate_rebate_grants g WHERE g.ledger_id = a.id
      )
),
inserted_frozen AS (
    INSERT INTO user_affiliate_rebate_grants (
        user_id,
        ledger_id,
        source_user_id,
        source_order_id,
        source_type,
        rate_percent,
        base_amount,
        initial_amount,
        remaining_amount,
        frozen_until,
        expires_at,
        status,
        created_at,
        updated_at
    )
    SELECT lf.user_id,
           lf.ledger_id,
           lf.source_user_id,
           lf.source_order_id,
           'legacy_migration',
           0,
           lf.base_amount,
           lf.net_amount,
           lf.net_amount,
           lf.frozen_until,
           GREATEST(lf.frozen_until, NOW()) + INTERVAL '60 days',
           'active',
           lf.created_at,
           NOW()
    FROM legacy_frozen lf
    ON CONFLICT (ledger_id) DO NOTHING
    RETURNING user_id
)
UPDATE user_affiliates
SET aff_frozen_quota = 0,
    updated_at = NOW()
WHERE aff_frozen_quota <> 0;

-- 初始化阶梯返现、有效期、口径与站排名默认系统配置（幂等，不覆盖已有自定义值）
INSERT INTO settings (key, value, updated_at)
VALUES
    ('affiliate_rebate_tiers', '[{"min_invites":1,"max_invites":5,"rate_percent":3},{"min_invites":6,"max_invites":20,"rate_percent":5},{"min_invites":21,"max_invites":null,"rate_percent":7}]', NOW()),
    ('affiliate_rebate_validity_days', '60', NOW()),
    ('affiliate_tier_qualification', 'paid', NOW()),
    ('rankings_enabled', 'true', NOW()),
    ('rankings_show_amount', 'true', NOW())
ON CONFLICT (key) DO NOTHING;
