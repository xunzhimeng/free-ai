-- 分组限时打折配置（不覆盖原 rate_multiplier，到期后自动恢复原倍率）
ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS discount_enabled BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS discount_rate_multiplier DECIMAL(10,4) NULL;

ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS discount_starts_at TIMESTAMPTZ NULL;

ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS discount_expires_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_groups_discount_expiry
    ON groups (discount_expires_at)
    WHERE deleted_at IS NULL AND discount_enabled = TRUE AND discount_expires_at IS NOT NULL;

COMMENT ON COLUMN groups.discount_enabled IS '是否开启分组限时打折';
COMMENT ON COLUMN groups.discount_rate_multiplier IS '限时打折活动目标倍率（不修改原 rate_multiplier）';
COMMENT ON COLUMN groups.discount_starts_at IS '限时打折开始时间（NULL 表示开启即生效）';
COMMENT ON COLUMN groups.discount_expires_at IS '限时打折到期时间（到期自动切回原 rate_multiplier）';
