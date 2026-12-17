-- Initial schema: every table in its current final shape.
--
-- DDL only — no data migration (that lives in legacy_data_migrate). Every
-- statement is idempotent: CREATE TABLE/INDEX IF NOT EXISTS plus ADD COLUMN IF
-- NOT EXISTS, so the task is a no-op on an existing database and can be
-- replayed after its record is deleted.

CREATE TABLE IF NOT EXISTS providers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    slug TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    base_url TEXT NOT NULL,
    auth_type TEXT NOT NULL DEFAULT 'bearer' CHECK (auth_type IN ('bearer', 'x-api-key', 'x-goog-api-key', 'none')),
    api_key_ciphertext TEXT NOT NULL DEFAULT '',
    api_key_last4 TEXT NOT NULL DEFAULT '',
    headers JSONB NOT NULL DEFAULT '{}'::jsonb,
    timeout_ms INTEGER NOT NULL DEFAULT 120000 CHECK (timeout_ms > 0),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    api_schema JSONB NOT NULL DEFAULT '{}'::jsonb,
    retry_count INTEGER NOT NULL DEFAULT 0 CHECK (retry_count BETWEEN 0 AND 20),
    retry_backoff TEXT NOT NULL DEFAULT 'exponential' CHECK (retry_backoff IN ('exponential', 'linear')),
    retry_initial_ms INTEGER NOT NULL DEFAULT 500 CHECK (retry_initial_ms >= 0),
    retry_max_ms INTEGER NOT NULL DEFAULT 10000 CHECK (retry_max_ms >= 0),
    retry_linear_interval_ms INTEGER NOT NULL DEFAULT 5000 CHECK (retry_linear_interval_ms >= 0),
    proxy_type TEXT NOT NULL DEFAULT '' CHECK (proxy_type IN ('', 'http', 'socks5')),
    proxy_url TEXT NOT NULL DEFAULT '',
    proxy_username TEXT NOT NULL DEFAULT '',
    proxy_password_ciphertext TEXT NOT NULL DEFAULT '',
    proxy_password_last4 TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS provider_models (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id UUID NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    model_id TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'discovered')),
    api_schema JSONB NOT NULL DEFAULT '{}'::jsonb,
    context_window INTEGER NOT NULL DEFAULT 0 CHECK (context_window >= 0),
    max_output_tokens INTEGER NOT NULL DEFAULT 0 CHECK (max_output_tokens >= 0),
    cost_currency TEXT NOT NULL DEFAULT 'USD',
    cost_input NUMERIC(14,6) NOT NULL DEFAULT 0,
    cost_output NUMERIC(14,6) NOT NULL DEFAULT 0,
    cost_cache_read NUMERIC(14,6) NOT NULL DEFAULT 0,
    cost_cache_write NUMERIC(14,6) NOT NULL DEFAULT 0,
    cost_tiers JSONB NOT NULL DEFAULT '[]'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider_id, model_id)
);

CREATE TABLE IF NOT EXISTS routings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    rules TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS routing_targets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    routing_id UUID NOT NULL REFERENCES routings(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'lb' CHECK (role IN ('lb', 'fallback')),
    provider_id UUID NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
    provider_model_id UUID REFERENCES provider_models(id) ON DELETE SET NULL,
    upstream_model TEXT NOT NULL,
    weight INTEGER NOT NULL DEFAULT 100 CHECK (weight > 0),
    priority INTEGER NOT NULL DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    key_prefix TEXT NOT NULL,
    key_hash TEXT NOT NULL UNIQUE,
    allowed_models TEXT[] NOT NULL DEFAULT '{}'::TEXT[],
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    expires_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS request_logs (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    request_id TEXT NOT NULL DEFAULT '',
    api_schema TEXT NOT NULL,
    model TEXT NOT NULL,
    upstream_model TEXT NOT NULL DEFAULT '',
    api_key_name TEXT NOT NULL DEFAULT '',
    provider_name TEXT NOT NULL DEFAULT '',
    routing_name TEXT NOT NULL DEFAULT '',
    status_code INTEGER NOT NULL DEFAULT 0,
    latency_ms INTEGER NOT NULL DEFAULT 0,
    ttft_ms INTEGER NOT NULL DEFAULT 0 CHECK (ttft_ms >= 0),
    api_key_id UUID,
    routing_id UUID,
    provider_id UUID,
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    cache_read_tokens INTEGER NOT NULL DEFAULT 0 CHECK (cache_read_tokens >= 0),
    total_tokens INTEGER NOT NULL DEFAULT 0,
    cost NUMERIC(16,8) NOT NULL DEFAULT 0,
    stream BOOLEAN NOT NULL DEFAULT FALSE,
    attempt_count INTEGER NOT NULL DEFAULT 1,
    fallback_used BOOLEAN NOT NULL DEFAULT FALSE,
    error TEXT NOT NULL DEFAULT '',
    client_ip TEXT NOT NULL DEFAULT ''
);

-- Key/value document store for console-editable gateway behavior. The 'gateway'
-- row currently holds {"auto_model_match": bool}; a missing row means defaults.
CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Existing databases created before a column existed get it here; on a freshly
-- created table every statement is a no-op.
ALTER TABLE providers ADD COLUMN IF NOT EXISTS api_schema JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE providers ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN IF NOT EXISTS retry_count INTEGER NOT NULL DEFAULT 0
    CHECK (retry_count BETWEEN 0 AND 20);
ALTER TABLE providers ADD COLUMN IF NOT EXISTS retry_backoff TEXT NOT NULL DEFAULT 'exponential'
    CHECK (retry_backoff IN ('exponential', 'linear'));
ALTER TABLE providers ADD COLUMN IF NOT EXISTS retry_initial_ms INTEGER NOT NULL DEFAULT 500
    CHECK (retry_initial_ms >= 0);
ALTER TABLE providers ADD COLUMN IF NOT EXISTS retry_max_ms INTEGER NOT NULL DEFAULT 10000
    CHECK (retry_max_ms >= 0);
ALTER TABLE providers ADD COLUMN IF NOT EXISTS retry_linear_interval_ms INTEGER NOT NULL DEFAULT 5000
    CHECK (retry_linear_interval_ms >= 0);
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_type TEXT NOT NULL DEFAULT ''
    CHECK (proxy_type IN ('', 'http', 'socks5'));
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_url TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_username TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_password_ciphertext TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_password_last4 TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN IF NOT EXISTS slug TEXT NOT NULL DEFAULT '';

ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS api_schema JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS context_window INTEGER NOT NULL DEFAULT 0
    CHECK (context_window >= 0);
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS max_output_tokens INTEGER NOT NULL DEFAULT 0
    CHECK (max_output_tokens >= 0);
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_currency TEXT NOT NULL DEFAULT 'USD';
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_input NUMERIC(14,6) NOT NULL DEFAULT 0;
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_output NUMERIC(14,6) NOT NULL DEFAULT 0;
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_cache_read NUMERIC(14,6) NOT NULL DEFAULT 0;
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_cache_write NUMERIC(14,6) NOT NULL DEFAULT 0;
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_tiers JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS ttft_ms INTEGER NOT NULL DEFAULT 0
    CHECK (ttft_ms >= 0);
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS api_key_id UUID;
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS routing_id UUID;
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS provider_id UUID;
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS cache_read_tokens INTEGER NOT NULL DEFAULT 0
    CHECK (cache_read_tokens >= 0);

ALTER TABLE routings ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE routings ADD COLUMN IF NOT EXISTS rules TEXT NOT NULL DEFAULT '';
ALTER TABLE routings ADD COLUMN IF NOT EXISTS priority INTEGER NOT NULL DEFAULT 0;

ALTER TABLE routing_targets
    ADD COLUMN IF NOT EXISTS provider_model_id UUID REFERENCES provider_models(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_providers_slug ON providers(slug) WHERE slug <> '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_routings_name ON routings(name);
CREATE INDEX IF NOT EXISTS idx_provider_models_provider_id ON provider_models(provider_id);
CREATE INDEX IF NOT EXISTS idx_request_logs_created_at ON request_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_request_logs_model ON request_logs(model);
CREATE INDEX IF NOT EXISTS idx_request_logs_api_schema ON request_logs(api_schema);
CREATE INDEX IF NOT EXISTS idx_request_logs_api_key_id ON request_logs(api_key_id);
CREATE INDEX IF NOT EXISTS idx_request_logs_provider_id ON request_logs(provider_id);
CREATE INDEX IF NOT EXISTS idx_routing_targets_routing_id ON routing_targets(routing_id);
CREATE INDEX IF NOT EXISTS idx_routing_targets_provider_id ON routing_targets(provider_id);

CREATE OR REPLACE FUNCTION set_updated_at() RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS providers_set_updated_at ON providers;
CREATE TRIGGER providers_set_updated_at BEFORE UPDATE ON providers
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

DROP TRIGGER IF EXISTS routings_set_updated_at ON routings;
CREATE TRIGGER routings_set_updated_at BEFORE UPDATE ON routings
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

DROP TRIGGER IF EXISTS routing_targets_set_updated_at ON routing_targets;
CREATE TRIGGER routing_targets_set_updated_at BEFORE UPDATE ON routing_targets
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

DROP TRIGGER IF EXISTS provider_models_set_updated_at ON provider_models;
CREATE TRIGGER provider_models_set_updated_at BEFORE UPDATE ON provider_models
FOR EACH ROW EXECUTE FUNCTION set_updated_at();
