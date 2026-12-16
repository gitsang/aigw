package migrate

// migrate_drop_app_columns runs sql/migrate_drop_app_columns.sql as a one-time migration task.
var migrateDropAppColumns = sqlFileTask("migrate_drop_app_columns")
