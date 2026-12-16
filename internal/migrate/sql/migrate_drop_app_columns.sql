-- The per-key "app" label was removed from API keys, and its log column and
-- index go with it.

ALTER TABLE api_keys DROP COLUMN IF EXISTS app;
ALTER TABLE request_logs DROP COLUMN IF EXISTS app;
DROP INDEX IF EXISTS idx_request_logs_app;
