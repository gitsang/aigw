package migrate

// migrate_request_log_ttft_ids adds the ttft_ms column and the api_key_id /
// routing_id / provider_id columns to request_logs as a one-time migration
// task.
var migrateRequestLogTTFTAndIDs = sqlFileTask("migrate_request_log_ttft_ids")
