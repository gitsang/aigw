-- Short human-readable identifier shown next to the provider name. Backfilled
-- from the name for existing rows so the console always has something to show;
-- a partial unique index keeps non-empty slugs unique.

UPDATE providers SET slug = name WHERE slug = '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_providers_slug ON providers(slug) WHERE slug <> '';
