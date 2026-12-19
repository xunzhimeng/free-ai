-- Retire legacy channel monitor modes (v1/v2) so existing installations default to v3.
UPDATE settings
SET value = 'v3',
    updated_at = NOW()
WHERE key = 'channel_monitor_mode'
  AND value IN ('', 'v1', 'v2');
