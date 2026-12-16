package migrate

// migrate_baseline_schema runs sql/migrate_baseline_schema.sql as a one-time migration task.
var migrateBaselineSchema = sqlFileTask("migrate_baseline_schema")
