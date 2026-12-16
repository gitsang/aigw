package migrate

// migrate_rename_routing_tables runs sql/migrate_rename_routing_tables.sql as a one-time migration task.
var migrateRenameRoutingTables = sqlFileTask("migrate_rename_routing_tables")
