package migrate

// migrate_api_types_to_api_schema runs sql/migrate_api_types_to_api_schema.sql as a one-time migration task.
var migrateAPITypesToAPISchema = sqlFileTask("migrate_api_types_to_api_schema")
