package migrate

// migrate_drop_routing_api_type_columns runs sql/migrate_drop_routing_api_type_columns.sql as a one-time migration task.
var migrateDropRoutingAPITypeColumns = sqlFileTask("migrate_drop_routing_api_type_columns")
