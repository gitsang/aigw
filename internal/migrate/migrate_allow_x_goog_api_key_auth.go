package migrate

// migrate_allow_x_goog_api_key_auth runs sql/migrate_allow_x_goog_api_key_auth.sql as a one-time migration task.
var migrateAllowXGoogAPIKeyAuth = sqlFileTask("migrate_allow_x_goog_api_key_auth")
