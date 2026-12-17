-- Request log timings and entity ids.
--
-- ttft_ms is the time to the first downstream token for streamed LLM responses.
-- It stays 0 when the notion does not apply (non-streaming responses, ASR/TTS).
-- Generation speed is not stored: it is derived from completion_tokens and
-- latency_ms - ttft_ms.
--
-- api_key_id / routing_id / provider_id bind a log row to the entity row it
-- used, so history survives renames. The matching *_name columns stay as the
-- display snapshot taken at request time. The ids are nullable: rows written
-- before this migration (and auto-matched requests, which have no routing)
-- leave them NULL. No foreign keys on purpose — logs are an append-only audit
-- trail and must not change when the referenced row is deleted.
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS ttft_ms INTEGER NOT NULL DEFAULT 0
    CHECK (ttft_ms >= 0);
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS api_key_id UUID;
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS routing_id UUID;
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS provider_id UUID;

CREATE INDEX IF NOT EXISTS idx_request_logs_api_key_id ON request_logs(api_key_id);
CREATE INDEX IF NOT EXISTS idx_request_logs_provider_id ON request_logs(provider_id);
