package store

import (
	"time"
)

const (
	APIChatCompletions = "chat.completions"
	APIResponses       = "responses"
	APIMessages        = "messages"
	// APIInteractions is the Google Gemini Interactions API.
	APIInteractions = "interactions"

	RoleLB       = "lb"
	RoleFallback = "fallback"
)

// APISchemaEntry is the configuration of one upstream protocol.
//
// Endpoint is the upstream path for that protocol; an empty Endpoint means the
// built-in default (see DefaultEndpoint).
type APISchemaEntry struct {
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"`
}

// APISchema maps an upstream protocol name (chat.completions, responses,
// messages) to its configuration.
//
// An empty map means "not configured": a provider then speaks the built-in
// defaults, and a provider model inherits its provider. A non-empty map is the
// complete list of protocols the upstream speaks — a protocol missing from it
// is not supported.
type APISchema map[string]APISchemaEntry

// Proxy types accepted by a provider. An empty ProxyType disables the proxy.
const (
	ProxyNone   = ""
	ProxyHTTP   = "http"
	ProxySOCKS5 = "socks5"
)

// Retry backoff strategies for per-provider request retries.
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

	// Per-provider request retry. RetryCount of 0 disables retries for this
	// provider.
	RetryCount            int    `json:"retry_count"`
	RetryBackoff          string `json:"retry_backoff"`
	RetryInitialMS        int    `json:"retry_initial_ms"`
	RetryMaxMS            int    `json:"retry_max_ms"`
	RetryLinearIntervalMS int    `json:"retry_linear_interval_ms"`

	// Outbound proxy settings.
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
	ID              string        `json:"id"`
	RoutingID       string        `json:"routing_id"`
	Role            string        `json:"role"`
	ProviderID      string        `json:"provider_id"`
	ProviderName    string        `json:"provider_name"`
	ProviderBaseURL string        `json:"provider_base_url,omitempty"`
	ProviderModelID string        `json:"provider_model_id,omitempty"`
	UpstreamModel   string        `json:"upstream_model"`
	Weight          int           `json:"weight"`
	Priority        int           `json:"priority"`
	Enabled         bool          `json:"enabled"`
	Health          *TargetHealth `json:"health,omitempty"`
}

type TargetHealth struct {
	Healthy    bool       `json:"healthy"`
	CheckedAt  *time.Time `json:"checked_at"`
	LatencyMS  int        `json:"latency_ms"`
	StatusCode int        `json:"status_code"`
	Error      string     `json:"error"`
}

// Routing is a routing rule: a CEL expression over the inbound request selects
// the ordered set of upstream targets that serves it.
//
// Priority orders rule matching: higher values are evaluated first, ties break
// by creation order. It defaults to the length of the rules expression, so more
// specific rules naturally win over shorter ones and an empty catch-all (0)
// matches last.
type Routing struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"` // required, unique
	Description string          `json:"description"`
	Rules       string          `json:"rules"` // CEL, "" = match all
	Priority    int             `json:"priority"`
	Enabled     bool            `json:"enabled"`
	Targets     []RoutingTarget `json:"targets"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type RoutingInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Rules       string `json:"rules"`
	// Priority is optional: nil (or omitted) defaults to len(Rules).
	Priority *int                 `json:"priority"`
	Enabled  *bool                `json:"enabled"`
	Targets  []RoutingTargetInput `json:"targets"`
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

// CostTier is a price bracket that applies once the request's input token
// count exceeds InputTokensAbove.
type CostTier struct {
	InputTokensAbove int     `json:"input_tokens_above"`
	Input            float64 `json:"input"`
	Output           float64 `json:"output"`
	CacheRead        float64 `json:"cache_read"`
	CacheWrite       float64 `json:"cache_write"`
}

// ModelCost is the per-million-token price list for a model, in an ISO 4217
// currency. Tiers override the flat prices once the input token count is
// exceeded; an empty tier list means flat pricing always applies.
type ModelCost struct {
	Currency   string     `json:"currency"`
	Input      float64    `json:"input"`
	Output     float64    `json:"output"`
	CacheRead  float64    `json:"cache_read"`
	CacheWrite float64    `json:"cache_write"`
	Tiers      []CostTier `json:"tiers"`
}

// DefaultModelCost is the price list used when a model has none configured.
func DefaultModelCost() ModelCost {
	return ModelCost{Currency: "USD", Tiers: []CostTier{}}
}

// ProviderModel is one upstream model exposed by a provider.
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

// APITypeResolution is the effective protocol/path for one model or target.
type APITypeResolution struct {
	APIType string `json:"api_type"`
	Path    string `json:"path"`
	Model   string `json:"model,omitempty"`
}

type APIKey struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	App           string     `json:"app"`
	KeyPrefix     string     `json:"key_prefix"`
	AllowedModels []string   `json:"allowed_models"`
	Enabled       bool       `json:"enabled"`
	ExpiresAt     *time.Time `json:"expires_at"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type APIKeyInput struct {
	Name          string     `json:"name"`
	App           string     `json:"app"`
	AllowedModels []string   `json:"allowed_models"`
	Enabled       *bool      `json:"enabled"`
	ExpiresAt     *time.Time `json:"expires_at"`
}

type RequestLog struct {
	ID               int64     `json:"id"`
	CreatedAt        time.Time `json:"time"`
	RequestID        string    `json:"request_id"`
	APIType          string    `json:"api_type"`
	Model            string    `json:"model"`
	UpstreamModel    string    `json:"upstream_model"`
	App              string    `json:"app"`
	APIKeyName       string    `json:"api_key_name"`
	ProviderName     string    `json:"provider_name"`
	RoutingName      string    `json:"routing_name"`
	StatusCode       int       `json:"status_code"`
	LatencyMS        int       `json:"latency_ms"`
	PromptTokens     int       `json:"prompt_tokens"`
	CompletionTokens int       `json:"completion_tokens"`
	TotalTokens      int       `json:"total_tokens"`
	Cost             float64   `json:"cost"`
	Stream           bool      `json:"stream"`
	AttemptCount     int       `json:"attempt_count"`
	FallbackUsed     bool      `json:"fallback_used"`
	Error            string    `json:"error"`
	ClientIP         string    `json:"client_ip"`
}

type LogFilter struct {
	Limit    int
	Offset   int
	APIType  string
	Model    string
	App      string
	KeyName  string
	Provider string
	Status   int
	Search   string
	From     *time.Time
	To       *time.Time
}

type Stats struct {
	TotalRequests    int64             `json:"total_requests"`
	SuccessRequests  int64             `json:"success_requests"`
	FailedRequests   int64             `json:"failed_requests"`
	AvgLatencyMS     float64           `json:"avg_latency_ms"`
	P95LatencyMS     float64           `json:"p95_latency_ms"`
	TotalTokens      int64             `json:"total_tokens"`
	PromptTokens     int64             `json:"prompt_tokens"`
	CompletionTokens int64             `json:"completion_tokens"`
	TotalCost        float64           `json:"total_cost"`
	RequestsByAPI    map[string]int64  `json:"requests_by_api"`
	RequestsByModel  map[string]int64  `json:"requests_by_model"`
	TopApps          []StatBreakdown   `json:"top_apps"`
	RecentSeries     []TimeSeriesPoint `json:"recent_series"`
}

type StatBreakdown struct {
	Name  string  `json:"name"`
	Count int64   `json:"count"`
	Cost  float64 `json:"cost"`
}

type TimeSeriesPoint struct {
	Time     time.Time `json:"time"`
	Requests int64     `json:"requests"`
	Tokens   int64     `json:"tokens"`
	Cost     float64   `json:"cost"`
}
