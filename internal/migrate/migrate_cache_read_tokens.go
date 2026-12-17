package migrate

// migrate_cache_read_tokens adds the cache_read_tokens column to request_logs
// as a one-time migration task.
var migrateCacheReadTokens = sqlFileTask("migrate_cache_read_tokens")
