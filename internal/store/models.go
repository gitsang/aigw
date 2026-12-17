package store

import (
	"time"
)

const (
	RoleLB       = "lb"
	RoleFallback = "fallback"
)

type APISchemaEntry struct {
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"`
}

type APISchema map[string]APISchemaEntry

const (
	ProxyNone   = ""
	ProxyHTTP   = "http"
	ProxySOCKS5 = "socks5"
)

const (
	BackoffExponential = "exponential"
	BackoffLinear      = "linear"
)

type Provider struct {
	ID          string            `json:"id"`
	Slug        string            `json:"slug"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	BaseURL     string            `json:"base_url"`
	AuthType    string            `json:"auth_type"`
	APIKeyLast4 string            `json:"api_key_last4"`
	HasAPIKey   bool              `json:"has_api_key"`
	Headers     map[string]string `json:"headers"`
	TimeoutMS   int               `json:"timeout_ms"`
	APISchema   APISchema         `json:"api_schema"`
	Enabled     bool              `json:"enabled"`

	RetryCount            int    `json:"retry_count"`
	RetryBackoff          string `json:"retry_backoff"`
	RetryInitialMS        int    `json:"retry_initial_ms"`
	RetryMaxMS            int    `json:"retry_max_ms"`
	RetryLinearIntervalMS int    `json:"retry_linear_interval_ms"`

	ProxyType          string `json:"proxy_type"`
	ProxyURL           string `json:"proxy_url"`
	ProxyUsername      string `json:"proxy_username"`
	HasProxyPassword   bool   `json:"has_proxy_password"`
	ProxyPasswordLast4 string `json:"proxy_password_last4"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ProviderInput struct {
	Slug        string            `json:"slug"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	BaseURL     string            `json:"base_url"`
	AuthType    string            `json:"auth_type"`
	APIKey      string            `json:"api_key"`
	Headers     map[string]string `json:"headers"`
	TimeoutMS   int               `json:"timeout_ms"`
	APISchema   APISchema         `json:"api_schema"`
	Enabled     *bool             `json:"enabled"`

	RetryCount            int    `json:"retry_count"`
	RetryBackoff          string `json:"retry_backoff"`
	RetryInitialMS        int    `json:"retry_initial_ms"`
	RetryMaxMS            int    `json:"retry_max_ms"`
	RetryLinearIntervalMS int    `json:"retry_linear_interval_ms"`

	ProxyType     string `json:"proxy_type"`
	ProxyURL      string `json:"proxy_url"`
	ProxyUsername string `json:"proxy_username"`
	ProxyPassword string `json:"proxy_password"`
}

type RoutingTarget struct {
	ID              string `json:"id"`
	RoutingID       string `json:"routing_id"`
	Role            string `json:"role"`
	ProviderID      string `json:"provider_id"`
	ProviderName    string `json:"provider_name"`
	ProviderBaseURL string `json:"provider_base_url,omitempty"`
	ProviderModelID string `json:"provider_model_id,omitempty"`
	UpstreamModel   string `json:"upstream_model"`
	Weight          int    `json:"weight"`
	Priority        int    `json:"priority"`
	Enabled         bool   `json:"enabled"`
}

type Routing struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Rules       string          `json:"rules"`
	Priority    int             `json:"priority"`
	Enabled     bool            `json:"enabled"`
	Targets     []RoutingTarget `json:"targets"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type RoutingInput struct {
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Rules       string               `json:"rules"`
	Priority    *int                 `json:"priority"`
	Enabled     *bool                `json:"enabled"`
	Targets     []RoutingTargetInput `json:"targets"`
}

type RoutingTargetInput struct {
	ID              string `json:"id,omitempty"`
	Role            string `json:"role"`
	ProviderID      string `json:"provider_id"`
	ProviderModelID string `json:"provider_model_id,omitempty"`
	UpstreamModel   string `json:"upstream_model"`
	Weight          int    `json:"weight"`
	Priority        int    `json:"priority"`
	Enabled         *bool  `json:"enabled"`
}

type CostTier struct {
	InputTokensAbove int     `json:"input_tokens_above"`
	Input            float64 `json:"input"`
	Output           float64 `json:"output"`
	CacheRead        float64 `json:"cache_read"`
	CacheWrite       float64 `json:"cache_write"`
}

type ModelCost struct {
	Currency   string  `json:"currency"`
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	// InputCostPerSecond is the per-second audio input price (ASR).
	InputCostPerSecond float64 `json:"input_cost_per_second"`
	// InputCostPerCharacter is the per-character text input price (TTS).
	InputCostPerCharacter float64    `json:"input_cost_per_character"`
	Tiers                 []CostTier `json:"tiers"`
}

type ProviderModel struct {
	ID              string    `json:"id"`
	ProviderID      string    `json:"provider_id"`
	ModelID         string    `json:"model_id"`
	DisplayName     string    `json:"display_name"`
	Source          string    `json:"source"`
	APISchema       APISchema `json:"api_schema"`
	ContextWindow   int       `json:"context_window"`
	MaxOutputTokens int       `json:"max_output_tokens"`
	Cost            ModelCost `json:"cost"`
	Enabled         bool      `json:"enabled"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type ProviderModelInput struct {
	ModelID         string    `json:"model_id"`
	DisplayName     string    `json:"display_name"`
	APISchema       APISchema `json:"api_schema"`
	ContextWindow   int       `json:"context_window"`
	MaxOutputTokens int       `json:"max_output_tokens"`
	Cost            ModelCost `json:"cost"`
	Enabled         *bool     `json:"enabled"`
}

type APISchemaResolution struct {
	APISchema string `json:"api_schema"`
	Path      string `json:"path"`
	Model     string `json:"model,omitempty"`
}

type APIKey struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	KeyPrefix     string     `json:"key_prefix"`
	AllowedModels []string   `json:"allowed_models"`
	Enabled       bool       `json:"enabled"`
	ExpiresAt     *time.Time `json:"expires_at"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type APIKeyInput struct {
	Name          string     `json:"name"`
	AllowedModels []string   `json:"allowed_models"`
	Enabled       *bool      `json:"enabled"`
	ExpiresAt     *time.Time `json:"expires_at"`
}

type RequestLog struct {
	ID               int64     `json:"id"`
	CreatedAt        time.Time `json:"time"`
	RequestID        string    `json:"request_id"`
	APISchema        string    `json:"api_schema"`
	Model            string    `json:"model"`
	UpstreamModel    string    `json:"upstream_model"`
	APIKeyName       string    `json:"api_key_name"`
	APIKeyID         string    `json:"api_key_id"`
	ProviderName     string    `json:"provider_name"`
	ProviderID       string    `json:"provider_id"`
	RoutingName      string    `json:"routing_name"`
	RoutingID        string    `json:"routing_id"`
	StatusCode       int       `json:"status_code"`
	LatencyMS        int       `json:"latency_ms"`
	TTFTMS           int       `json:"ttft_ms"`
	PromptTokens     int       `json:"prompt_tokens"`
	CompletionTokens int       `json:"completion_tokens"`
	CacheReadTokens  int       `json:"cache_read_tokens"`
	TotalTokens      int       `json:"total_tokens"`
	Cost             float64   `json:"cost"`
	AudioSeconds     float64   `json:"audio_seconds"`
	AudioCharacters  int64     `json:"audio_characters"`
	Stream           bool      `json:"stream"`
	AttemptCount     int       `json:"attempt_count"`
	FallbackUsed     bool      `json:"fallback_used"`
	Error            string    `json:"error"`
	ClientIP         string    `json:"client_ip"`
}

type LogFilter struct {
	Limit     int
	Offset    int
	APISchema string
	Model     string
	KeyName   string
	Provider  string
	Status    int
	// Search is a CEL expression over request_logs fields (model, status,
	// latency_ms, ...) translated to a SQL WHERE clause by
	// internal/logfilter. Empty means no search filter.
	Search string
	From   *time.Time
	To     *time.Time
}

// StatsWindow is the created_at window that stats are aggregated over. A nil
// To means no upper bound (up to now).
type StatsWindow struct {
	From time.Time
	To   *time.Time
}

type ModelStat struct {
	Model    string  `json:"model"`
	Requests int64   `json:"requests"`
	Tokens   int64   `json:"tokens"`
	Cost     float64 `json:"cost"`
}

type Stats struct {
	TotalRequests     int64             `json:"total_requests"`
	SuccessRequests   int64             `json:"success_requests"`
	FailedRequests    int64             `json:"failed_requests"`
	CancelledRequests int64             `json:"cancelled_requests"`
	ErrorRequests     int64             `json:"error_requests"`
	AvgLatencyMS      float64           `json:"avg_latency_ms"`
	P90LatencyMS      float64           `json:"p90_latency_ms"`
	P95LatencyMS      float64           `json:"p95_latency_ms"`
	P99LatencyMS      float64           `json:"p99_latency_ms"`
	TotalTokens       int64             `json:"total_tokens"`
	PromptTokens      int64             `json:"prompt_tokens"`
	CompletionTokens  int64             `json:"completion_tokens"`
	CacheReadTokens   int64             `json:"cache_read_tokens"`
	CacheHitRate      float64           `json:"cache_hit_rate"`
	TotalCost         float64           `json:"total_cost"`
	RequestsByAPI     map[string]int64  `json:"requests_by_api"`
	ModelStats        []ModelStat       `json:"model_stats"`
	RecentSeries      []TimeSeriesPoint `json:"recent_series"`
	// SeriesGranularity is the trend bucket size: "hour" or "day".
	SeriesGranularity string `json:"series_granularity"`
}

type TimeSeriesPoint struct {
	Time              time.Time `json:"time"`
	Requests          int64     `json:"requests"`
	SuccessRequests   int64     `json:"success_requests"`
	ErrorRequests     int64     `json:"error_requests"`
	CancelledRequests int64     `json:"cancelled_requests"`
	Tokens            int64     `json:"tokens"`
	PromptTokens      int64     `json:"prompt_tokens"`
	CompletionTokens  int64     `json:"completion_tokens"`
	CacheReadTokens   int64     `json:"cache_read_tokens"`
	Cost              float64   `json:"cost"`
	AvgLatencyMS      float64   `json:"avg_latency_ms"`
	P90LatencyMS      float64   `json:"p90_latency_ms"`
	P95LatencyMS      float64   `json:"p95_latency_ms"`
	P99LatencyMS      float64   `json:"p99_latency_ms"`
	Speed             float64   `json:"speed"`
}
