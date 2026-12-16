package migrate

// migrate_audio_billing adds the audio billing columns to provider_models and
// request_logs as a one-time migration task.
var migrateAudioBilling = sqlFileTask("migrate_audio_billing")
