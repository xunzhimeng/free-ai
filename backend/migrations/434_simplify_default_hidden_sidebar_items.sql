-- Simplify default Smart-Ops/Advanced sidebar menu items by hiding non-core
-- entries once on upgrade (default off), matching application defaults.
-- Existing manual saves after upgrade remain respected.
DO $$
DECLARE
    hidden_items jsonb;
    item text;
    changed boolean := false;
    defaults text[] := ARRAY[
        '/admin/ai-ops',
        '/admin/usage-discount',
        '/admin/load-balancer',
        '/admin/token-guard-v2',
        '/admin/auto-config',
        '/admin/media-generation',
        '/admin/announcements',
        '/admin/redeem',
        '/admin/promo-codes'
    ];
BEGIN
    BEGIN
        SELECT value::jsonb INTO hidden_items
        FROM settings WHERE key = 'smart_ops_hidden_menu_items';
    EXCEPTION WHEN invalid_text_representation THEN
        -- Invalid and missing preferences use the application's defaults.
        RETURN;
    END;

    IF jsonb_typeof(hidden_items) IS DISTINCT FROM 'array' THEN
        RETURN;
    END IF;

    FOREACH item IN ARRAY defaults LOOP
        IF NOT (hidden_items ? item) THEN
            hidden_items := hidden_items || jsonb_build_array(item);
            changed := true;
        END IF;
    END LOOP;

    IF changed THEN
        UPDATE settings
        SET value = hidden_items::text,
            updated_at = NOW()
        WHERE key = 'smart_ops_hidden_menu_items';
    END IF;
END $$;
