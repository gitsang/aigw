CREATE TABLE IF NOT EXISTS providers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    base_url TEXT NOT NULL,
    auth_type TEXT NOT NULL DEFAULT 'bearer' CHECK (auth_type IN ('bearer', 'x-api-key', 'x-goog-api-key', 'none')),
    api_key_ciphertext TEXT NOT NULL DEFAULT '',
    api_key_last4 TEXT NOT NULL DEFAULT '',
    headers JSONB NOT NULL DEFAULT '{}'::jsonb,
    timeout_ms INTEGER NOT NULL DEFAULT 120000 CHECK (timeout_ms > 0),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    api_schema JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE providers ADD COLUMN IF NOT EXISTS api_schema JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE providers DROP COLUMN IF EXISTS input_price_per_million;
ALTER TABLE providers DROP COLUMN IF EXISTS output_price_per_million;

-- The Google Interactions API authenticates with an x-goog-api-key header.
-- Widen the auth_type allow-list on existing deployments; CREATE TABLE above
-- already carries the new list for fresh databases.
ALTER TABLE providers DROP CONSTRAINT IF EXISTS providers_auth_type_check;
ALTER TABLE providers ADD CONSTRAINT providers_auth_type_check
    CHECK (auth_type IN ('bearer', 'x-api-key', 'x-goog-api-key', 'none'));

-- Upstream health probing was removed: routing no longer sends background
-- probe requests, so the probe snapshot table is gone.
DROP TABLE IF EXISTS target_health;

-- --------------------------------------- legacy "virtual model" → "routing"
-- Virtual models became routing rules: a CEL expression over {provider, model,
-- api_schema} selects the targets, matching by public model name is gone, and
-- routing-level retry/fallback policies were removed (provider retry remains).
-- Rename the legacy tables, columns, triggers and indexes in place so existing
-- deployments keep their data; the CREATE TABLE statements below then become
-- no-ops on a migrated database. Deployments still on the older "route" naming
-- are folded into virtual_models first.
DO $$
BEGIN
    -- Fold the oldest "routing_rules" naming into virtual_models so a single
    -- migration path handles every legacy generation.
    IF to_regclass('public.routing_rules') IS NOT NULL
       AND to_regclass('public.virtual_models') IS NULL
       AND to_regclass('public.routings') IS NULL THEN
        ALTER TABLE routing_rules RENAME TO virtual_models;
    END IF;
    IF to_regclass('public.routing_targets') IS NOT NULL
       AND to_regclass('public.virtual_model_targets') IS NULL THEN
        ALTER TABLE routing_targets RENAME TO virtual_model_targets;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'virtual_model_targets' AND column_name = 'rule_id') THEN
        ALTER TABLE virtual_model_targets RENAME COLUMN rule_id TO virtual_model_id;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_trigger
               WHERE tgname = 'routing_rules_set_updated_at'
                 AND tgrelid = to_regclass('public.virtual_models')) THEN
        ALTER TRIGGER routing_rules_set_updated_at ON virtual_models
            RENAME TO virtual_models_set_updated_at;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_trigger
               WHERE tgname = 'routing_targets_set_updated_at'
                 AND tgrelid = to_regclass('public.virtual_model_targets')) THEN
        ALTER TRIGGER routing_targets_set_updated_at ON virtual_model_targets
            RENAME TO virtual_model_targets_set_updated_at;
    END IF;

    -- virtual model → routing.
    IF to_regclass('public.virtual_models') IS NOT NULL
       AND to_regclass('public.routings') IS NULL THEN
        ALTER TABLE virtual_models RENAME TO routings;
    END IF;
    IF to_regclass('public.virtual_model_targets') IS NOT NULL
       AND to_regclass('public.routing_targets') IS NULL THEN
        ALTER TABLE virtual_model_targets RENAME TO routing_targets;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'routing_targets' AND column_name = 'virtual_model_id') THEN
        ALTER TABLE routing_targets RENAME COLUMN virtual_model_id TO routing_id;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_trigger
               WHERE tgname = 'virtual_models_set_updated_at'
                 AND tgrelid = to_regclass('public.routings')) THEN
        ALTER TRIGGER virtual_models_set_updated_at ON routings
            RENAME TO routings_set_updated_at;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_trigger
               WHERE tgname = 'virtual_model_targets_set_updated_at'
                 AND tgrelid = to_regclass('public.routing_targets')) THEN
        ALTER TRIGGER virtual_model_targets_set_updated_at ON routing_targets
            RENAME TO routing_targets_set_updated_at;
    END IF;
END $$;

-- Request logs follow the rename; the policy columns are retired below.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'request_logs' AND column_name = 'route_name') THEN
        ALTER TABLE request_logs RENAME COLUMN route_name TO virtual_model_name;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'request_logs' AND column_name = 'virtual_model_name') THEN
        ALTER TABLE request_logs RENAME COLUMN virtual_model_name TO routing_name;
    END IF;
END $$;

-- Constraint-backed indexes keep their old names after a table rename; rename
-- them too so a migrated database looks exactly like a freshly created one.
DO $$
BEGIN
    IF to_regclass('public.routing_rules_pkey') IS NOT NULL THEN
        ALTER INDEX routing_rules_pkey RENAME TO virtual_models_pkey;
    END IF;
    IF to_regclass('public.routing_rules_virtual_model_key') IS NOT NULL THEN
        ALTER INDEX routing_rules_virtual_model_key RENAME TO virtual_models_virtual_model_key;
    END IF;
    IF to_regclass('public.routing_targets_pkey') IS NOT NULL THEN
        ALTER INDEX routing_targets_pkey RENAME TO virtual_model_targets_pkey;
    END IF;
    IF to_regclass('public.virtual_models_pkey') IS NOT NULL THEN
        ALTER INDEX virtual_models_pkey RENAME TO routings_pkey;
    END IF;
    IF to_regclass('public.virtual_model_targets_pkey') IS NOT NULL THEN
        ALTER INDEX virtual_model_targets_pkey RENAME TO routing_targets_pkey;
    END IF;
END $$;

-- The legacy public-name uniqueness constraint has no equivalent: routing
-- names are made unique by idx_routings_name below instead. Drop the
-- constraint (which owns its index) on migrated databases.
DO $$
BEGIN
    IF to_regclass('public.routings') IS NOT NULL THEN
        ALTER TABLE routings DROP CONSTRAINT IF EXISTS virtual_models_virtual_model_key;
        ALTER TABLE routings DROP CONSTRAINT IF EXISTS routing_rules_virtual_model_key;
    END IF;
END $$;

-- The secondary indexes follow their renamed tables; drop the legacy names so
-- the IF NOT EXISTS CREATE INDEX statements below recreate them under the new ones.
DROP INDEX IF EXISTS idx_routing_targets_rule_id;
DROP INDEX IF EXISTS idx_routing_targets_provider_id;
DROP INDEX IF EXISTS idx_virtual_model_targets_virtual_model_id;
DROP INDEX IF EXISTS idx_virtual_model_targets_provider_id;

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

ALTER TABLE routings ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE routings ADD COLUMN IF NOT EXISTS rules TEXT NOT NULL DEFAULT '';
-- Matching priority: higher values are evaluated first (ties by creation
-- order). The column arrives with default 0; rows still at 0 are seeded with
-- the length of their rules expression, the same default the API applies when
-- priority is omitted. Runs after the legacy-rules backfill below.
ALTER TABLE routings ADD COLUMN IF NOT EXISTS priority INTEGER NOT NULL DEFAULT 0;

-- A legacy virtual model matched requests by its public model name. Preserve
-- that behavior as an equivalent CEL rule before retiring the column; escape
-- backslashes and double quotes so the generated string literal stays valid.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'routings' AND column_name = 'virtual_model') THEN
        UPDATE routings
        SET rules = 'model == "' || replace(replace(virtual_model, '\', '\\'), '"', '\"') || '"'
        WHERE rules = '' AND virtual_model <> '';
    END IF;
END $$;

ALTER TABLE routings DROP COLUMN IF EXISTS virtual_model;
-- Routing-level retry and fallback policies were removed; only the
-- per-provider retry configuration remains.
ALTER TABLE routings DROP COLUMN IF EXISTS retry_count;
ALTER TABLE routings DROP COLUMN IF EXISTS retry_policy;
ALTER TABLE routings DROP COLUMN IF EXISTS fallback_policy;
ALTER TABLE routings DROP COLUMN IF EXISTS retry_delay_ms;
ALTER TABLE routings DROP COLUMN IF EXISTS max_backoff_ms;
ALTER TABLE routings DROP COLUMN IF EXISTS api_types;
UPDATE routings SET priority = length(rules) WHERE priority = 0 AND rules <> '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_routings_name ON routings(name);

CREATE TABLE IF NOT EXISTS routing_targets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    routing_id UUID NOT NULL REFERENCES routings(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'lb' CHECK (role IN ('lb', 'fallback')),
    provider_id UUID NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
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
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens INTEGER NOT NULL DEFAULT 0,
    cost NUMERIC(16,8) NOT NULL DEFAULT 0,
    stream BOOLEAN NOT NULL DEFAULT FALSE,
    attempt_count INTEGER NOT NULL DEFAULT 1,
    fallback_used BOOLEAN NOT NULL DEFAULT FALSE,
    error TEXT NOT NULL DEFAULT '',
    client_ip TEXT NOT NULL DEFAULT ''
);
-- request_logs.api_type was renamed to api_schema: the inbound API dialect is
-- an api_schema everywhere else (routing CEL, providers, models).
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'request_logs' AND column_name = 'api_type')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_name = 'request_logs' AND column_name = 'api_schema') THEN
        ALTER TABLE request_logs RENAME COLUMN api_type TO api_schema;
    END IF;
    IF to_regclass('public.idx_request_logs_api_type') IS NOT NULL
       AND to_regclass('public.idx_request_logs_api_schema') IS NULL THEN
        ALTER INDEX idx_request_logs_api_type RENAME TO idx_request_logs_api_schema;
    END IF;
END $$;

-- Routing-level policies are no longer logged.
ALTER TABLE request_logs DROP COLUMN IF EXISTS fallback_policy;
ALTER TABLE request_logs DROP COLUMN IF EXISTS retry_policy;
-- The per-key "app" label and its log column were removed.
ALTER TABLE api_keys DROP COLUMN IF EXISTS app;
ALTER TABLE request_logs DROP COLUMN IF EXISTS app;
DROP INDEX IF EXISTS idx_request_logs_app;
CREATE INDEX IF NOT EXISTS idx_request_logs_created_at ON request_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_request_logs_model ON request_logs(model);
CREATE INDEX IF NOT EXISTS idx_request_logs_api_schema ON request_logs(api_schema);
CREATE INDEX IF NOT EXISTS idx_routing_targets_routing_id ON routing_targets(routing_id);
CREATE INDEX IF NOT EXISTS idx_routing_targets_provider_id ON routing_targets(provider_id);


-- ------------------------------------------------------ provider model catalog
CREATE TABLE IF NOT EXISTS provider_models (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id UUID NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    model_id TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'discovered')),
    api_schema JSONB NOT NULL DEFAULT '{}'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider_id, model_id)
);
CREATE INDEX IF NOT EXISTS idx_provider_models_provider_id ON provider_models(provider_id);
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS api_schema JSONB NOT NULL DEFAULT '{}'::jsonb;

-- ------------------------------------------- protocol config → api_schema
-- The protocol configuration used to be spread over two columns: an allow-list
-- of protocols (`api_types`) and an optional path per protocol
-- (`path_overrides`). It is now a single JSONB document per row:
--
--   {"chat.completions": {"enabled": true, "endpoint": ""},
--    "responses":        {"enabled": true, "endpoint": "/v1/responses"},
--    "messages":         {"enabled": false, "endpoint": ""}}
--
-- An empty document means "not configured": a provider then speaks the
-- built-in defaults and a provider model inherits its provider. Fold the legacy
-- columns into the new one, then retire them. The guard keeps this a no-op on
-- databases that already migrated (or were created by this version).
DO $$
DECLARE
    protocols CONSTANT TEXT[] := ARRAY['chat.completions','responses','messages'];
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'providers' AND column_name = 'api_types') THEN
        UPDATE providers SET api_schema = legacy.api_schema
        FROM (
            SELECT p.id,
                   CASE
                       -- An empty allow-list meant "inherit the built-in
                       -- defaults", so the new document stays empty too.
                       WHEN COALESCE(array_length(p.api_types, 1), 0) = 0 THEN '{}'::jsonb
                       ELSE (
                           SELECT jsonb_object_agg(
                               proto,
                               jsonb_build_object(
                                   'enabled', p.api_types @> ARRAY[proto],
                                   'endpoint', COALESCE(p.path_overrides ->> proto, '')
                               )
                           )
                           FROM unnest(protocols) AS proto
                       )
                   END AS api_schema
            FROM providers p
        ) AS legacy
        WHERE providers.id = legacy.id AND providers.api_schema = '{}'::jsonb;
        ALTER TABLE providers DROP COLUMN api_types;
        ALTER TABLE providers DROP COLUMN path_overrides;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'provider_models' AND column_name = 'api_types') THEN
        UPDATE provider_models SET api_schema = legacy.api_schema
        FROM (
            SELECT pm.id,
                   CASE
                       WHEN COALESCE(array_length(pm.api_types, 1), 0) = 0 THEN '{}'::jsonb
                       ELSE (
                           SELECT jsonb_object_agg(
                               proto,
                               jsonb_build_object(
                                   'enabled', pm.api_types @> ARRAY[proto],
                                   'endpoint', COALESCE(pm.path_overrides ->> proto, '')
                               )
                           )
                           FROM unnest(protocols) AS proto
                       )
                   END AS api_schema
            FROM provider_models pm
        ) AS legacy
        WHERE provider_models.id = legacy.id AND provider_models.api_schema = '{}'::jsonb;
        ALTER TABLE provider_models DROP COLUMN api_types;
        ALTER TABLE provider_models DROP COLUMN path_overrides;
    END IF;
END $$;

ALTER TABLE routing_targets
    ADD COLUMN IF NOT EXISTS provider_model_id UUID REFERENCES provider_models(id) ON DELETE SET NULL;
ALTER TABLE routing_targets DROP COLUMN IF EXISTS api_type;
ALTER TABLE routing_targets DROP COLUMN IF EXISTS api_types;
ALTER TABLE routing_targets DROP COLUMN IF EXISTS upstream_path;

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

-- ------------------------------------------------- provider behavior settings
ALTER TABLE providers ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';

-- Per-provider request retry, applied around each upstream call. A retry count
-- of 0 disables retries for the provider.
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

-- Outbound proxy. proxy_type '' means "connect directly".
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_type TEXT NOT NULL DEFAULT ''
    CHECK (proxy_type IN ('', 'http', 'socks5'));
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_url TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_username TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_password_ciphertext TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN IF NOT EXISTS proxy_password_last4 TEXT NOT NULL DEFAULT '';

-- Provider-level health check overrides were removed; probes share the global
-- health.interval / health.timeout schedule.
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_url;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_method;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_headers;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_body;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_interval_ms;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_timeout_ms;

-- ------------------------------------------------- provider slug + model costs
-- Short human-readable identifier shown next to the provider name. Backfilled
-- from the name for existing rows so the UI always has something to show.
ALTER TABLE providers ADD COLUMN IF NOT EXISTS slug TEXT NOT NULL DEFAULT '';
UPDATE providers SET slug = name WHERE slug = '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_providers_slug ON providers(slug) WHERE slug <> '';

-- Model context window and max output tokens (0 = unknown / provider default).
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS context_window INTEGER NOT NULL DEFAULT 0
    CHECK (context_window >= 0);
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS max_output_tokens INTEGER NOT NULL DEFAULT 0
    CHECK (max_output_tokens >= 0);

-- Flat per-million-token pricing. Currency is an ISO 4217 code.
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_currency TEXT NOT NULL DEFAULT 'USD';
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_input NUMERIC(14,6) NOT NULL DEFAULT 0;
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_output NUMERIC(14,6) NOT NULL DEFAULT 0;
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_cache_read NUMERIC(14,6) NOT NULL DEFAULT 0;
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_cache_write NUMERIC(14,6) NOT NULL DEFAULT 0;

-- Tiered pricing: [{"input_tokens_above":200000,"input":..,"output":..,
-- "cache_read":..,"cache_write":..}], applied once input tokens exceed the
-- threshold. Empty means flat pricing above.
ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_tiers JSONB NOT NULL DEFAULT '[]'::jsonb;

-- Seed the new pricing columns from the legacy pair, then retire them. Guarded
-- so re-running the schema on an already-migrated database is a no-op.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'provider_models' AND column_name = 'input_price_per_million') THEN
        UPDATE provider_models
        SET cost_input = input_price_per_million, cost_output = output_price_per_million
        WHERE cost_input = 0 AND cost_output = 0;
        ALTER TABLE provider_models DROP COLUMN input_price_per_million;
        ALTER TABLE provider_models DROP COLUMN output_price_per_million;
    END IF;
END $$;

-- ---------------------------------------------------------- gateway settings
-- Key/value document store for console-editable gateway behavior. The 'gateway'
-- row currently holds {"auto_model_match": bool}; a missing row means defaults.
CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
