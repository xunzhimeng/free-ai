-- Tune default ops alert rules to reduce email noise:
-- 1) Disable redundant P1 '错误率过高' (>5%) that duplicates P0 '成功率过低' (<95%).
-- 2) Extend short 1m/5m failure-rate windows to 10m window & 10m sustained with >=30m cooldown.
-- 3) Disable email notifications on non-critical default P2 rules.
-- 4) Scope existing ops email alert config to critical-only and auto-select active '%自研%'
--    groups when group_ids has not been configured yet (admin can edit freely in UI afterwards).

UPDATE ops_alert_rules
SET enabled = false,
    notify_email = false,
    updated_at = NOW()
WHERE name = '错误率过高'
  AND metric_type = 'error_rate'
  AND operator = '>'
  AND threshold = 5.0;

UPDATE ops_alert_rules
SET window_minutes = 10,
    sustained_minutes = GREATEST(sustained_minutes, 10),
    cooldown_minutes = GREATEST(cooldown_minutes, 30),
    description = '当错误率超过 20% 且持续 10 分钟时触发告警（服务严重异常）',
    updated_at = NOW()
WHERE name = '错误率极高'
  AND metric_type = 'error_rate'
  AND window_minutes < 10;

UPDATE ops_alert_rules
SET window_minutes = 10,
    sustained_minutes = GREATEST(sustained_minutes, 10),
    cooldown_minutes = GREATEST(cooldown_minutes, 30),
    description = '当成功率低于 95% 且持续 10 分钟时触发告警（服务可用性下降）',
    updated_at = NOW()
WHERE name = '成功率过低'
  AND metric_type = 'success_rate'
  AND window_minutes < 10;

UPDATE ops_alert_rules
SET notify_email = false,
    updated_at = NOW()
WHERE severity = 'P2'
  AND name IN ('P99延迟过高', 'P95延迟过高', 'CPU使用率过高')
  AND notify_email = true;

DO $$
DECLARE
    cfg jsonb;
    self_hosted_group_ids jsonb;
    existing_group_ids jsonb;
    current_min_severity text;
    changed boolean := false;
BEGIN
    BEGIN
        SELECT value::jsonb INTO cfg
        FROM settings
        WHERE key = 'ops_email_notification_config';
    EXCEPTION WHEN invalid_text_representation THEN
        RETURN;
    END;

    IF cfg IS NULL OR jsonb_typeof(cfg) IS DISTINCT FROM 'object' THEN
        RETURN;
    END IF;

    IF jsonb_typeof(cfg -> 'alert') IS DISTINCT FROM 'object' THEN
        RETURN;
    END IF;

    current_min_severity := COALESCE(BTRIM(cfg #>> '{alert,min_severity}'), '');
    IF current_min_severity IN ('', 'info', 'warning') THEN
        cfg := jsonb_set(cfg, '{alert,min_severity}', to_jsonb('critical'::text), true);
        changed := true;
    END IF;

    existing_group_ids := cfg #> '{alert,group_ids}';
    IF existing_group_ids IS NULL OR jsonb_typeof(existing_group_ids) IS DISTINCT FROM 'array' OR jsonb_array_length(existing_group_ids) = 0 THEN
        SELECT COALESCE(jsonb_agg(id ORDER BY id), '[]'::jsonb)
        INTO self_hosted_group_ids
        FROM groups
        WHERE deleted_at IS NULL
          AND status = 'active'
          AND name LIKE '%自研%';

        IF jsonb_array_length(self_hosted_group_ids) > 0 THEN
            cfg := jsonb_set(cfg, '{alert,group_ids}', self_hosted_group_ids, true);
            changed := true;
        END IF;
    END IF;

    IF changed THEN
        UPDATE settings
        SET value = cfg::text,
            updated_at = NOW()
        WHERE key = 'ops_email_notification_config';
    END IF;
END $$;
