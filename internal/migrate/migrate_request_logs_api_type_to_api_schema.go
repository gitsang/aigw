package migrate

// migrate_request_logs_api_type_to_api_schema runs sql/migrate_request_logs_api_type_to_api_schema.sql as a one-time migration task.
var migrateRequestLogsAPITypeToAPISchema = sqlFileTask("migrate_request_logs_api_type_to_api_schema")
