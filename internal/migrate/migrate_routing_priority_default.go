package migrate

// migrate_routing_priority_default runs sql/migrate_routing_priority_default.sql as a one-time migration task.
var migrateRoutingPriorityDefault = sqlFileTask("migrate_routing_priority_default")
