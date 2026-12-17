-- Cache read tokens.
--
-- cache_read_tokens is the portion of prompt_tokens served from the upstream
-- prompt cache as reported by the provider usage block. It is 0 when the
-- upstream does not report cached tokens. The stats page derives the cache hit
-- rate from cache_read_tokens / prompt_tokens.
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS cache_read_tokens INTEGER NOT NULL DEFAULT 0
    CHECK (cache_read_tokens >= 0);
