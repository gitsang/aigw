package migrate

// migrate_drop_health_probe_schema runs sql/migrate_drop_health_probe_schema.sql as a one-time migration task.
var migrateDropHealthProbeSchema = sqlFileTask("migrate_drop_health_probe_schema")
