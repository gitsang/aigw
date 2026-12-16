-- Rename the legacy routing-rule and virtual-model tables into their current
-- names (routings / routing_targets) in place, so existing deployments keep
-- their data. Runs before migrate_baseline_schema so its CREATE TABLE IF NOT
-- EXISTS statements never shadow a not-yet-renamed legacy table.
--
-- Fold the oldest "routing_rules" naming into virtual_models first, then
-- virtual_models into routings. Every step is guarded so the task is a no-op
-- on a fresh database or an already-migrated one.

DO $$
BEGIN
    -- ------------------------------------------- legacy "route" → "virtual model"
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
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'request_logs' AND column_name = 'route_name') THEN
        ALTER TABLE request_logs RENAME COLUMN route_name TO virtual_model_name;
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

    -- ------------------------------------------- virtual model → routing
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
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'request_logs' AND column_name = 'virtual_model_name') THEN
        ALTER TABLE request_logs RENAME COLUMN virtual_model_name TO routing_name;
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
    -- so migrate_baseline_schema recreates them under the new ones.
    DROP INDEX IF EXISTS idx_routing_targets_rule_id;
    DROP INDEX IF EXISTS idx_routing_targets_provider_id;
    DROP INDEX IF EXISTS idx_virtual_model_targets_virtual_model_id;
    DROP INDEX IF EXISTS idx_virtual_model_targets_provider_id;
END $$;
