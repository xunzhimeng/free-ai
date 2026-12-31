-- Allow per-subsite toggles for online payment/top-up and inherited main-site custom menus.
-- Existing subsites default to true so current deployments keep their behavior unchanged.
ALTER TABLE subsites
  ADD COLUMN IF NOT EXISTS payment_enabled BOOLEAN NOT NULL DEFAULT true,
  ADD COLUMN IF NOT EXISTS custom_menus_enabled BOOLEAN NOT NULL DEFAULT true;
