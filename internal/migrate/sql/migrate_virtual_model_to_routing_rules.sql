-- Virtual models matched requests by their public model name; they are now
-- CEL-based routing rules matched by a `rules` expression. Preserve the legacy
-- matching behavior as an equivalent CEL rule before retiring the column:
-- escape backslashes and double quotes so the generated string literal stays
-- valid. Routing-level retry/fallback policies were removed too (retry lives
-- on the provider), so their columns and the log columns go away.

DO $$
BEGIN
    IF to_regclass('public.routings') IS NULL THEN
        RETURN;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'routings' AND column_name = 'virtual_model') THEN
        UPDATE routings
        SET rules = 'model == "' || replace(replace(virtual_model, '\', '\\'), '"', '\"') || '"'
        WHERE rules = '' AND virtual_model <> '';
    END IF;

    ALTER TABLE routings DROP COLUMN IF EXISTS virtual_model;
    ALTER TABLE routings DROP COLUMN IF EXISTS retry_count;
    ALTER TABLE routings DROP COLUMN IF EXISTS retry_policy;
    ALTER TABLE routings DROP COLUMN IF EXISTS fallback_policy;
    ALTER TABLE routings DROP COLUMN IF EXISTS retry_delay_ms;
    ALTER TABLE routings DROP COLUMN IF EXISTS max_backoff_ms;

    -- Routing-level policies are no longer logged.
    IF to_regclass('public.request_logs') IS NOT NULL THEN
        ALTER TABLE request_logs DROP COLUMN IF EXISTS fallback_policy;
        ALTER TABLE request_logs DROP COLUMN IF EXISTS retry_policy;
    END IF;
END $$;
