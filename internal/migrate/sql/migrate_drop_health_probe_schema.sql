-- Upstream health probing was removed: routing no longer sends background probe
-- requests (so the probe snapshot table is gone), and provider-level
-- health-check overrides are gone too.

DROP TABLE IF EXISTS target_health;

ALTER TABLE providers DROP COLUMN IF EXISTS health_check_url;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_method;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_headers;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_body;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_interval_ms;
ALTER TABLE providers DROP COLUMN IF EXISTS health_check_timeout_ms;
