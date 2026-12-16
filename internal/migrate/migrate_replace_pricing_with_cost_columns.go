package migrate

// migrate_replace_pricing_with_cost_columns runs sql/migrate_replace_pricing_with_cost_columns.sql as a one-time migration task.
var migrateReplacePricingWithCostColumns = sqlFileTask("migrate_replace_pricing_with_cost_columns")
