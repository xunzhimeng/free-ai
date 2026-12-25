-- Personal / merchant static Alipay QR code payment with unique cent-slot
-- allocations and permanent bill-receipt replay guards.

-- Deliberately no cascading FK: deleting an order must never make its amount
-- slot or official Alipay receipt available for a new order, including late payments.
CREATE TABLE IF NOT EXISTS alipay_qr_allocations (
    app_id TEXT NOT NULL,
    order_id BIGINT NOT NULL UNIQUE,
    base_amount_cents BIGINT NOT NULL CHECK (base_amount_cents > 0),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    starts_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    cooldown_until TIMESTAMPTZ NOT NULL,
    user_id BIGINT NOT NULL,
    client_ip TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_checked_at TIMESTAMPTZ,
    PRIMARY KEY (app_id, order_id)
);

CREATE TABLE IF NOT EXISTS alipay_qr_receipts (
    app_id TEXT NOT NULL,
    receipt_id TEXT NOT NULL,
    trade_no TEXT NOT NULL DEFAULT '',
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    order_id BIGINT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (app_id, receipt_id)
);

CREATE INDEX IF NOT EXISTS idx_alipay_qr_allocations_slot
    ON alipay_qr_allocations(app_id, amount_cents, cooldown_until);

CREATE INDEX IF NOT EXISTS idx_alipay_qr_allocations_match
    ON alipay_qr_allocations(app_id, amount_cents, starts_at, cooldown_until);

CREATE INDEX IF NOT EXISTS idx_alipay_qr_allocations_user_created
    ON alipay_qr_allocations(user_id, created_at);

CREATE INDEX IF NOT EXISTS idx_alipay_qr_allocations_ip_created
    ON alipay_qr_allocations(client_ip, created_at);
