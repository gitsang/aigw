-- The Google Interactions API authenticates with an x-goog-api-key header.
-- Widen the auth_type allow-list on existing deployments (a fresh database
-- already has the widened CHECK from migrate_baseline_schema).

ALTER TABLE providers DROP CONSTRAINT IF EXISTS providers_auth_type_check;
ALTER TABLE providers ADD CONSTRAINT providers_auth_type_check
    CHECK (auth_type IN ('bearer', 'x-api-key', 'x-goog-api-key', 'none'));
