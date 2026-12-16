-- A routing accepts every entry API schema: the inbound api_schema is forwarded
-- as-is and each target negotiates its own upstream api_schema. The per-routing
-- and per-target api_type / api_types / upstream_path columns are gone.

ALTER TABLE routings DROP COLUMN IF EXISTS api_types;
ALTER TABLE routing_targets DROP COLUMN IF EXISTS api_type;
ALTER TABLE routing_targets DROP COLUMN IF EXISTS api_types;
ALTER TABLE routing_targets DROP COLUMN IF EXISTS upstream_path;
