package migrate

// migrate_backfill_provider_slug runs sql/migrate_backfill_provider_slug.sql as a one-time migration task.
var migrateBackfillProviderSlug = sqlFileTask("migrate_backfill_provider_slug")
