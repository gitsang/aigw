-- The api schema configuration used to be spread over two columns: an
-- allow-list of API schemas (`api_types`) and an optional path per schema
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
    legacy_api_schemas CONSTANT TEXT[] := ARRAY['chat.completions','responses','messages'];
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
                               schema,
                               jsonb_build_object(
                                   'enabled', p.api_types @> ARRAY[schema],
                                   'endpoint', COALESCE(p.path_overrides ->> schema, '')
                               )
                           )
                           FROM unnest(legacy_api_schemas) AS schema
                       )
                   END AS api_schema
            FROM providers p
        ) AS legacy
        WHERE providers.id = legacy.id AND providers.api_schema = '{}'::jsonb;
        ALTER TABLE providers DROP COLUMN api_types;
        ALTER TABLE providers DROP COLUMN IF EXISTS path_overrides;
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
                               schema,
                               jsonb_build_object(
                                   'enabled', pm.api_types @> ARRAY[schema],
                                   'endpoint', COALESCE(pm.path_overrides ->> schema, '')
                               )
                           )
                           FROM unnest(legacy_api_schemas) AS schema
                       )
                   END AS api_schema
            FROM provider_models pm
        ) AS legacy
        WHERE provider_models.id = legacy.id AND provider_models.api_schema = '{}'::jsonb;
        ALTER TABLE provider_models DROP COLUMN api_types;
        ALTER TABLE provider_models DROP COLUMN IF EXISTS path_overrides;
    END IF;
END $$;
