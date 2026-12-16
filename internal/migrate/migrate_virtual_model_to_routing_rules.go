package migrate

// migrate_virtual_model_to_routing_rules runs sql/migrate_virtual_model_to_routing_rules.sql as a one-time migration task.
var migrateVirtualModelToRoutingRules = sqlFileTask("migrate_virtual_model_to_routing_rules")
