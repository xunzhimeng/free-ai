-- Per-API-key OpenAI Fast / UltraFast tier overrides and denied model patterns.
ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS force_openai_fast BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS force_openai_ultrafast BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS denied_models JSONB NOT NULL DEFAULT '[]'::jsonb
    CHECK (jsonb_typeof(denied_models) = 'array');

COMMENT ON COLUMN api_keys.force_openai_fast IS
    'Force OpenAI requests using this API key onto service_tier=priority';
COMMENT ON COLUMN api_keys.force_openai_ultrafast IS
    'Force eligible OpenAI models using this API key onto service_tier=ultrafast (takes precedence over force_openai_fast)';
COMMENT ON COLUMN api_keys.denied_models IS
    'Per-API-key denied model IDs or wildcard patterns (e.g. *astra*); empty allows all group models';
