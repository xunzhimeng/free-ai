-- Support per-batch once-per-user limits (Scenario A) and shared multi-use redeem codes (Scenario B).
-- max_uses: 1 = single-use (default), >1 = shared limited uses, -1 = shared unlimited uses.
-- per_user_limit: 0 = unlimited per user (subject to max_uses), 1 = at most once per user (scoped by batch_key or code).
ALTER TABLE redeem_codes
    ADD COLUMN IF NOT EXISTS max_uses INT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS used_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS per_user_limit INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS batch_key VARCHAR(64) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_redeem_codes_batch_key
    ON redeem_codes (batch_key)
    WHERE batch_key <> '';

CREATE TABLE IF NOT EXISTS redeem_code_usages (
    id BIGSERIAL PRIMARY KEY,
    redeem_code_id BIGINT NOT NULL REFERENCES redeem_codes(id) ON DELETE RESTRICT,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    batch_key VARCHAR(64) NOT NULL DEFAULT '',
    once_per_user_scope VARCHAR(96),
    used_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_redeem_code_usages_code_id
    ON redeem_code_usages (redeem_code_id, used_at DESC);

CREATE INDEX IF NOT EXISTS idx_redeem_code_usages_user_id
    ON redeem_code_usages (user_id, used_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS uq_redeem_code_usages_user_scope
    ON redeem_code_usages (user_id, once_per_user_scope)
    WHERE once_per_user_scope IS NOT NULL;
