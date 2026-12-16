-- Data migration for databases created by earlier releases.
--
-- Everything here is a no-op on a fresh database (the tables do not exist yet,
-- baseline_schema creates the final shape afterwards) and on a database that
-- has already been migrated (every rename/drop is guarded by
-- information_schema/to_regclass checks). The task is idempotent, so deleting
-- its record and restarting it re-runs safely.
--
-- It runs BEFORE baseline_schema so a legacy table (virtual_models, ...) is
-- renamed into its current name instead of being shadowed by a fresh, empty
-- CREATE TABLE IF NOT EXISTS routings.

DO $$
DECLARE
    legacy_protocols CONSTANT TEXT[] := ARRAY['chat.completions','responses','messages'];
BEGIN
    -- No providers table means a fresh database: nothing legacy to migrate.
    IF to_regclass('public.providers') IS NULL THEN
        RETURN;
    END IF;

    -- ------------------------------------------- legacy "route"/"virtual model" → routing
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

    -- Request logs follow the rename; the policy columns are retired below.
    IF to_regclass('public.request_logs') IS NOT NULL THEN
        IF EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_name = 'request_logs' AND column_name = 'route_name') THEN
            ALTER TABLE request_logs RENAME COLUMN route_name TO virtual_model_name;
        END IF;
        IF EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_name = 'request_logs' AND column_name = 'virtual_model_name') THEN
            ALTER TABLE request_logs RENAME COLUMN virtual_model_name TO routing_name;
        END IF;
        -- The inbound API dialect is api_schema everywhere else.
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
        -- Routing-level policies are no longer logged.
        ALTER TABLE request_logs DROP COLUMN IF EXISTS fallback_policy;
        ALTER TABLE request_logs DROP COLUMN IF EXISTS retry_policy;
        ALTER TABLE request_logs DROP COLUMN IF EXISTS app;
        DROP INDEX IF EXISTS idx_request_logs_app;
    END IF;

    -- Constraint-backed indexes keep their old names after a table rename;
    -- rename them too so a migrated database looks like a freshly created one.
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

    -- The legacy public-name uniqueness constraint has no equivalent: routing
    -- names are made unique by idx_routings_name instead.
    IF to_regclass('public.routings') IS NOT NULL THEN
        ALTER TABLE routings DROP CONSTRAINT IF EXISTS virtual_models_virtual_model_key;
        ALTER TABLE routings DROP CONSTRAINT IF EXISTS routing_rules_virtual_model_key;
    END IF;

    -- The secondary indexes follow their renamed tables; drop the legacy names
    -- so baseline_schema recreates them under the new ones.
    DROP INDEX IF EXISTS idx_routing_targets_rule_id;
    DROP INDEX IF EXISTS idx_routing_targets_provider_id;
    DROP INDEX IF EXISTS idx_virtual_model_targets_virtual_model_id;
    DROP INDEX IF EXISTS idx_virtual_model_targets_provider_id;

    -- ------------------------------------------------------ providers
    -- Upstream health probing was removed; the probe snapshot table is gone.
    DROP TABLE IF EXISTS target_health;
    -- Provider-level health check overrides were removed.
    ALTER TABLE providers DROP COLUMN IF EXISTS health_check_url;
    ALTER TABLE providers DROP COLUMN IF EXISTS health_check_method;
    ALTER TABLE providers DROP COLUMN IF EXISTS health_check_headers;
    ALTER TABLE providers DROP COLUMN IF EXISTS health_check_body;
    ALTER TABLE providers DROP COLUMN IF EXISTS health_check_interval_ms;
    ALTER TABLE providers DROP COLUMN IF EXISTS health_check_timeout_ms;
    -- Per-provider prices moved to provider_models.
    ALTER TABLE providers DROP COLUMN IF EXISTS input_price_per_million;
    ALTER TABLE providers DROP COLUMN IF EXISTS output_price_per_million;

    -- The Google Interactions API authenticates with an x-goog-api-key header:
    -- widen the auth_type allow-list on existing deployments.
    ALTER TABLE providers DROP CONSTRAINT IF EXISTS providers_auth_type_check;
    ALTER TABLE providers ADD CONSTRAINT providers_auth_type_check
        CHECK (auth_type IN ('bearer', 'x-api-key', 'x-goog-api-key', 'none'));

    -- Short identifier shown next to the provider name, backfilled from the
    -- name for existing rows.
    ALTER TABLE providers ADD COLUMN IF NOT EXISTS slug TEXT NOT NULL DEFAULT '';
    UPDATE providers SET slug = name WHERE slug = '';

    -- ------------------------------------------- protocol config → api_schema
    -- The protocol configuration used to be spread over two columns: an
    -- allow-list of protocols (api_types) and an optional path per protocol
    -- (path_overrides). Fold them into one JSONB document, then retire them.
    ALTER TABLE providers ADD COLUMN IF NOT EXISTS api_schema JSONB NOT NULL DEFAULT '{}'::jsonb;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'providers' AND column_name = 'api_types') THEN
        UPDATE providers SET api_schema = legacy.api_schema
        FROM (
            SELECT p.id,
                   CASE
                       WHEN COALESCE(array_length(p.api_types, 1), 0) = 0 THEN '{}'::jsonb
                       ELSE (
                           SELECT jsonb_object_agg(
                               proto,
                               jsonb_build_object(
                                   'enabled', p.api_types @> ARRAY[proto],
                                   'endpoint', COALESCE(p.path_overrides ->> proto, '')
                               )
                           )
                           FROM unnest(legacy_protocols) AS proto
                       )
                   END AS api_schema
            FROM providers p
        ) AS legacy
        WHERE providers.id = legacy.id AND providers.api_schema = '{}'::jsonb;
        ALTER TABLE providers DROP COLUMN api_types;
        ALTER TABLE providers DROP COLUMN path_overrides;
    END IF;

    -- ------------------------------------------------------ routings
    IF to_regclass('public.routings') IS NOT NULL THEN
        ALTER TABLE routings ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
        ALTER TABLE routings ADD COLUMN IF NOT EXISTS rules TEXT NOT NULL DEFAULT '';
        ALTER TABLE routings ADD COLUMN IF NOT EXISTS priority INTEGER NOT NULL DEFAULT 0;

        -- A legacy virtual model matched requests by its public model name.
        -- Preserve that behavior as an equivalent CEL rule before retiring the
        -- column; escape backslashes and double quotes so the generated string
        -- literal stays valid.
        IF EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_name = 'routings' AND column_name = 'virtual_model') THEN
            UPDATE routings
            SET rules = 'model == "' || replace(replace(virtual_model, '\', '\\'), '"', '\"') || '"'
            WHERE rules = '' AND virtual_model <> '';
        END IF;

        ALTER TABLE routings DROP COLUMN IF EXISTS virtual_model;
        -- Routing-level retry and fallback policies were removed; only the
        -- per-provider retry configuration remains.
        ALTER TABLE routings DROP COLUMN IF EXISTS retry_count;
        ALTER TABLE routings DROP COLUMN IF EXISTS retry_policy;
        ALTER TABLE routings DROP COLUMN IF EXISTS fallback_policy;
        ALTER TABLE routings DROP COLUMN IF EXISTS retry_delay_ms;
        ALTER TABLE routings DROP COLUMN IF EXISTS max_backoff_ms;
        ALTER TABLE routings DROP COLUMN IF EXISTS api_types;

        -- Priority defaults to the length of the rules expression, the same
        -- default the API applies when priority is omitted.
        UPDATE routings SET priority = length(rules) WHERE priority = 0 AND rules <> '';
    END IF;

    -- ------------------------------------------------------ provider_models
    IF to_regclass('public.provider_models') IS NOT NULL THEN
        ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS api_schema JSONB NOT NULL DEFAULT '{}'::jsonb;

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
                               FROM unnest(legacy_protocols) AS proto
                           )
                       END AS api_schema
                FROM provider_models pm
            ) AS legacy
            WHERE provider_models.id = legacy.id AND provider_models.api_schema = '{}'::jsonb;
            ALTER TABLE provider_models DROP COLUMN api_types;
            ALTER TABLE provider_models DROP COLUMN path_overrides;
        END IF;

        -- Seed the flat pricing columns from the legacy per-million pair, then
        -- retire them.
        IF EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_name = 'provider_models' AND column_name = 'input_price_per_million') THEN
            ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_input NUMERIC(14,6) NOT NULL DEFAULT 0;
            ALTER TABLE provider_models ADD COLUMN IF NOT EXISTS cost_output NUMERIC(14,6) NOT NULL DEFAULT 0;
            UPDATE provider_models
            SET cost_input = input_price_per_million, cost_output = output_price_per_million
            WHERE cost_input = 0 AND cost_output = 0;
            ALTER TABLE provider_models DROP COLUMN input_price_per_million;
            ALTER TABLE provider_models DROP COLUMN output_price_per_million;
        END IF;
    END IF;

    -- ------------------------------------------------------ routing_targets
    IF to_regclass('public.routing_targets') IS NOT NULL THEN
        ALTER TABLE routing_targets DROP COLUMN IF EXISTS api_type;
        ALTER TABLE routing_targets DROP COLUMN IF EXISTS api_types;
        ALTER TABLE routing_targets DROP COLUMN IF EXISTS upstream_path;
    END IF;

    -- The per-key "app" label was removed.
    IF to_regclass('public.api_keys') IS NOT NULL THEN
        ALTER TABLE api_keys DROP COLUMN IF EXISTS app;
    END IF;
END $$;
