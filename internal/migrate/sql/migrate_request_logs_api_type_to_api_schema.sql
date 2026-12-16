-- request_logs.api_type was renamed to api_schema: the inbound API dialect is
-- an api_schema everywhere else (routing CEL, providers, models). Runs before
-- migrate_baseline_schema so the api_schema index can be created afterwards.

DO $$
BEGIN
    IF to_regclass('public.request_logs') IS NULL THEN
        RETURN;
    END IF;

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
