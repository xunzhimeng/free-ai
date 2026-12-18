-- Preserve user-configured failover order for additional API key groups.
ALTER TABLE api_key_groups ADD COLUMN IF NOT EXISTS sort_order INTEGER NOT NULL DEFAULT 0;
