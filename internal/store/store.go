package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gitsang/aigw/internal/crypto"
	"github.com/gitsang/aigw/internal/logfilter"
	"github.com/gitsang/aigw/internal/rules"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid input")
)

type Store struct {
	pool   *pgxpool.Pool
	cipher *crypto.Cipher
}

type Credentials struct {
	APIKey        string
	ProxyPassword string
}

type ProxySettings struct {
	Type     string
	URL      string
	Username string
	Password string
}

func (p ProxySettings) Enabled() bool {
	return p.Type != "" && p.URL != ""
}

type RetryPolicy struct {
	Count         int
	Backoff       string
	InitialMS     int
	MaxMS         int
	LinearDelayMS int
}

func (r RetryPolicy) Enabled() bool { return r.Count > 0 }

func (r RetryPolicy) Delay(retry int) time.Duration {
	if retry < 1 {
		retry = 1
	}
	switch r.Backoff {
	case BackoffLinear:
		return time.Duration(r.LinearDelayMS) * time.Millisecond
	default:
		d := time.Duration(r.InitialMS) * time.Millisecond
		if d <= 0 {
			return 0
		}
		for i := 1; i < retry; i++ {
			d *= 2
			if max := time.Duration(r.MaxMS) * time.Millisecond; max > 0 && d > max {
				return max
			}
		}
		if max := time.Duration(r.MaxMS) * time.Millisecond; max > 0 && d > max {
			d = max
		}
		return d
	}
}

type RuntimeTarget struct {
	TargetID      string
	RoutingID     string
	Role          string
	ProviderID    string
	ProviderName  string
	BaseURL       string
	AuthType      string
	APIKey        string
	Headers       map[string]string
	TimeoutMS     int
	UpstreamModel string
	APISchema     string
	Endpoint      string
	Weight        int
	Priority      int
	Cost          ModelCost
	Proxy         ProxySettings
	Retry         RetryPolicy
}

func New(ctx context.Context, databaseURL string, maxConns, minConns int32, secretCipher *crypto.Cipher) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}
	if minConns >= 0 {
		cfg.MinConns = minConns
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{pool: pool, cipher: secretCipher}, nil
}

func (s *Store) Close() { s.pool.Close() }

// Pool exposes the underlying connection pool, used by the migration executor.
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func randomKey() (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 36)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return "aigw_" + string(b), nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func marshalHeaders(h map[string]string) []byte {
	if h == nil {
		h = map[string]string{}
	}
	b, _ := json.Marshal(h)
	return b
}

func decodeHeaders(raw []byte) map[string]string {
	out := map[string]string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (s *Store) ListProviders(ctx context.Context) ([]Provider, error) {
	rows, err := s.pool.Query(ctx, `
SELECT p.id, p.slug, p.name, p.description, p.base_url, p.auth_type, p.api_key_last4,
       (p.api_key_ciphertext <> ''), p.headers,
       p.timeout_ms, p.api_schema,
       p.enabled, p.created_at, p.updated_at,
       p.retry_count, p.retry_backoff, p.retry_initial_ms, p.retry_max_ms,
       p.retry_linear_interval_ms,
       p.proxy_type, p.proxy_url, p.proxy_username,
       (p.proxy_password_ciphertext <> ''), p.proxy_password_last4
FROM providers p ORDER BY p.created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Provider, 0)
	for rows.Next() {
		p, err := scanProvider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func scanProvider(row rowScanner) (Provider, error) {
	var p Provider
	var headers, schema []byte
	err := row.Scan(&p.ID, &p.Slug, &p.Name, &p.Description, &p.BaseURL, &p.AuthType, &p.APIKeyLast4, &p.HasAPIKey,
		&headers, &p.TimeoutMS,
		&schema,
		&p.Enabled, &p.CreatedAt, &p.UpdatedAt,
		&p.RetryCount, &p.RetryBackoff, &p.RetryInitialMS, &p.RetryMaxMS,
		&p.RetryLinearIntervalMS,
		&p.ProxyType, &p.ProxyURL, &p.ProxyUsername,
		&p.HasProxyPassword, &p.ProxyPasswordLast4)
	if err != nil {
		return p, err
	}
	p.Headers = decodeHeaders(headers)
	p.APISchema = decodeAPISchema(schema)
	return p, nil
}

const providerSelect = `
SELECT p.id, p.slug, p.name, p.description, p.base_url, p.auth_type, p.api_key_last4,
       (p.api_key_ciphertext <> ''), p.headers,
       p.timeout_ms, p.api_schema,
       p.enabled, p.created_at, p.updated_at,
       p.retry_count, p.retry_backoff, p.retry_initial_ms, p.retry_max_ms,
       p.retry_linear_interval_ms,
       p.proxy_type, p.proxy_url, p.proxy_username,
       (p.proxy_password_ciphertext <> ''), p.proxy_password_last4
FROM providers p`

func (s *Store) GetProvider(ctx context.Context, id string) (Provider, error) {
	row := s.pool.QueryRow(ctx, providerSelect+` WHERE p.id=$1 GROUP BY p.id`, id)
	p, err := scanProvider(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (s *Store) CreateProvider(ctx context.Context, in ProviderInput) (Provider, error) {
	schema, err := normalizeAPISchema(in.APISchema)
	if err != nil {
		return Provider{}, err
	}
	in.APISchema = schema
	enc, err := s.cipher.Encrypt(in.APIKey)
	if err != nil {
		return Provider{}, err
	}
	last4 := ""
	if len(in.APIKey) >= 4 {
		last4 = in.APIKey[len(in.APIKey)-4:]
	}
	proxyEnc, err := s.cipher.Encrypt(in.ProxyPassword)
	if err != nil {
		return Provider{}, err
	}
	proxyLast4 := ""
	if len(in.ProxyPassword) >= 4 {
		proxyLast4 = in.ProxyPassword[len(in.ProxyPassword)-4:]
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var id string
	err = s.pool.QueryRow(ctx, `
INSERT INTO providers (slug, name, description, base_url, auth_type, api_key_ciphertext, api_key_last4, headers,
timeout_ms, api_schema, enabled,
retry_count, retry_backoff, retry_initial_ms, retry_max_ms, retry_linear_interval_ms,
proxy_type, proxy_url, proxy_username, proxy_password_ciphertext, proxy_password_last4)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
RETURNING id`,
		normalizeSlug(in.Slug, in.Name), in.Name, in.Description, in.BaseURL, normalizeAuthType(in.AuthType), enc, last4,
		marshalHeaders(in.Headers),
		normalizeTimeout(in.TimeoutMS),
		marshalAPISchema(in.APISchema),
		enabled,
		normalizeProviderRetryCount(in.RetryCount), normalizeBackoff(in.RetryBackoff),
		max(0, in.RetryInitialMS), max(0, in.RetryMaxMS), max(0, in.RetryLinearIntervalMS),
		normalizeProxyType(in.ProxyType), strings.TrimSpace(in.ProxyURL),
		strings.TrimSpace(in.ProxyUsername), proxyEnc, proxyLast4).Scan(&id)
	if err != nil {
		return Provider{}, mapConstraintErr(err, "provider slug")
	}
	return s.GetProvider(ctx, id)
}

func (s *Store) UpdateProvider(ctx context.Context, id string, in ProviderInput) (Provider, error) {
	schema, err := normalizeAPISchema(in.APISchema)
	if err != nil {
		return Provider{}, err
	}
	in.APISchema = schema
	enc, err := s.cipher.Encrypt(in.APIKey)
	if err != nil {
		return Provider{}, err
	}
	last4 := ""
	if len(in.APIKey) >= 4 {
		last4 = in.APIKey[len(in.APIKey)-4:]
	}
	proxyEnc, err := s.cipher.Encrypt(in.ProxyPassword)
	if err != nil {
		return Provider{}, err
	}
	proxyLast4 := ""
	if len(in.ProxyPassword) >= 4 {
		proxyLast4 = in.ProxyPassword[len(in.ProxyPassword)-4:]
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	cmd, err := s.pool.Exec(ctx, `
UPDATE providers SET slug=$2, name=$3, description=$4, base_url=$5, auth_type=$6,
api_key_ciphertext=CASE WHEN $7::text='' THEN api_key_ciphertext ELSE $7 END,
api_key_last4=CASE WHEN $7::text='' THEN api_key_last4 ELSE $8 END,
headers=$9, timeout_ms=$10, api_schema=$11, enabled=$12,
retry_count=$13, retry_backoff=$14, retry_initial_ms=$15, retry_max_ms=$16,
retry_linear_interval_ms=$17,
proxy_type=$18, proxy_url=$19, proxy_username=$20,
proxy_password_ciphertext=CASE WHEN $21::text='' THEN proxy_password_ciphertext ELSE $21 END,
proxy_password_last4=CASE WHEN $21::text='' THEN proxy_password_last4 ELSE $22 END
WHERE id=$1`,
		id, normalizeSlug(in.Slug, in.Name), in.Name, in.Description, in.BaseURL,
		normalizeAuthType(in.AuthType), enc, last4,
		marshalHeaders(in.Headers),
		normalizeTimeout(in.TimeoutMS), marshalAPISchema(in.APISchema),
		enabled,
		normalizeProviderRetryCount(in.RetryCount), normalizeBackoff(in.RetryBackoff),
		max(0, in.RetryInitialMS), max(0, in.RetryMaxMS), max(0, in.RetryLinearIntervalMS),
		normalizeProxyType(in.ProxyType), strings.TrimSpace(in.ProxyURL),
		strings.TrimSpace(in.ProxyUsername), proxyEnc, proxyLast4)
	if err != nil {
		return Provider{}, mapConstraintErr(err, "provider slug")
	}
	if cmd.RowsAffected() == 0 {
		return Provider{}, ErrNotFound
	}
	return s.GetProvider(ctx, id)
}

func (s *Store) DeleteProvider(ctx context.Context, id string) error {
	cmd, err := s.pool.Exec(ctx, `DELETE FROM providers WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func mapConstraintErr(err error, label string) error {
	if strings.Contains(err.Error(), "duplicate key") {
		return fmt.Errorf("%w: %s already exists", ErrConflict, label)
	}
	return err
}

func normalizeSlug(slug, name string) string {
	candidate := strings.TrimSpace(slug)
	if candidate == "" {
		var b strings.Builder
		for _, r := range strings.ToLower(strings.TrimSpace(name)) {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
				b.WriteRune(r)
			case r == ' ' || r == '-' || r == '_' || r == '.':
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
					b.WriteByte('-')
				}
			}
		}
		candidate = strings.Trim(b.String(), "-")
	}
	if len(candidate) > 64 {
		candidate = candidate[:64]
	}
	return candidate
}

func normalizeAuthType(v string) string {
	switch v {
	case "x-api-key", "x-goog-api-key", "none":
		return v
	default:
		return "bearer"
	}
}

func normalizeTimeout(v int) int {
	if v <= 0 {
		return 120000
	}
	return v
}

func normalizeProviderRetryCount(v int) int {
	if v < 0 {
		return 0
	}
	if v > 20 {
		return 20
	}
	return v
}

func normalizeBackoff(v string) string {
	if v == BackoffLinear {
		return BackoffLinear
	}
	return BackoffExponential
}

func normalizeProxyType(v string) string {
	switch v {
	case ProxyHTTP, ProxySOCKS5:
		return v
	default:
		return ProxyNone
	}
}

func (s *Store) ListRoutings(ctx context.Context) ([]Routing, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, name, description, rules, priority, enabled, created_at, updated_at
FROM routings ORDER BY priority DESC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Routing, 0)
	for rows.Next() {
		r, err := scanRouting(rows)
		if err != nil {
			return nil, err
		}
		r.Targets, err = s.loadTargets(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanRouting(row rowScanner) (Routing, error) {
	var r Routing
	err := row.Scan(&r.ID, &r.Name, &r.Description, &r.Rules, &r.Priority, &r.Enabled, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

func (s *Store) GetRouting(ctx context.Context, id string) (Routing, error) {
	row := s.pool.QueryRow(ctx, `
SELECT id, name, description, rules, priority, enabled, created_at, updated_at
FROM routings WHERE id=$1`, id)
	r, err := scanRouting(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	r.Targets, err = s.loadTargets(ctx, id)
	return r, err
}

func (s *Store) loadTargets(ctx context.Context, routingID string) ([]RoutingTarget, error) {
	rows, err := s.pool.Query(ctx, `
SELECT t.id, t.routing_id, t.role, t.provider_id, p.name, p.base_url,
       COALESCE(t.provider_model_id::text,''), COALESCE(pm.model_id,''), t.upstream_model,
       t.weight, t.priority, t.enabled
FROM routing_targets t
JOIN providers p ON p.id=t.provider_id
LEFT JOIN provider_models pm ON pm.id=t.provider_model_id
WHERE t.routing_id=$1
ORDER BY t.created_at ASC`, routingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RoutingTarget, 0)
	for rows.Next() {
		t, err := scanTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func scanTarget(row rowScanner) (RoutingTarget, error) {
	var t RoutingTarget
	err := row.Scan(&t.ID, &t.RoutingID, &t.Role, &t.ProviderID, &t.ProviderName, &t.ProviderBaseURL,
		&t.ProviderModelID, &t.UpstreamModel, &t.UpstreamModel,
		&t.Weight, &t.Priority, &t.Enabled)
	if err != nil {
		return t, err
	}
	return t, nil
}

func normalizeRoutingInput(in RoutingInput) (RoutingInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, fmt.Errorf("%w: name is required", ErrInvalid)
	}
	in.Description = strings.TrimSpace(in.Description)
	in.Rules = strings.TrimSpace(in.Rules)
	if err := rules.Validate(in.Rules); err != nil {
		return in, fmt.Errorf("%w: %s", ErrInvalid, err)
	}
	if in.Priority == nil {
		p := len(in.Rules)
		in.Priority = &p
	}
	return in, nil
}

func (s *Store) CreateRouting(ctx context.Context, in RoutingInput) (Routing, error) {
	in, err := normalizeRoutingInput(in)
	if err != nil {
		return Routing{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Routing{}, err
	}
	defer tx.Rollback(ctx)
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var id string
	err = tx.QueryRow(ctx, `
INSERT INTO routings (name, description, rules, priority, enabled)
VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		in.Name, in.Description, in.Rules, *in.Priority, enabled).Scan(&id)
	if err != nil {
		return Routing{}, mapConstraintErr(err, "routing name")
	}
	if err := insertTargets(ctx, tx, id, in.Targets); err != nil {
		return Routing{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Routing{}, err
	}
	return s.GetRouting(ctx, id)
}

func (s *Store) UpdateRouting(ctx context.Context, id string, in RoutingInput) (Routing, error) {
	in, err := normalizeRoutingInput(in)
	if err != nil {
		return Routing{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Routing{}, err
	}
	defer tx.Rollback(ctx)
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	cmd, err := tx.Exec(ctx, `
UPDATE routings SET name=$2, description=$3, rules=$4, priority=$5, enabled=$6
WHERE id=$1`,
		id, in.Name, in.Description, in.Rules, *in.Priority, enabled)
	if err != nil {
		return Routing{}, mapConstraintErr(err, "routing name")
	}
	if cmd.RowsAffected() == 0 {
		return Routing{}, ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM routing_targets WHERE routing_id=$1`, id); err != nil {
		return Routing{}, err
	}
	if err := insertTargets(ctx, tx, id, in.Targets); err != nil {
		return Routing{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Routing{}, err
	}
	return s.GetRouting(ctx, id)
}

func insertTargets(ctx context.Context, tx pgx.Tx, routingID string, targets []RoutingTargetInput) error {
	for _, t := range targets {
		role := RoleLB
		if t.Role == RoleFallback {
			role = RoleFallback
		}
		upstreamModel := strings.TrimSpace(t.UpstreamModel)
		var modelID *string
		if strings.TrimSpace(t.ProviderModelID) != "" {
			var owner, modelName string
			if err := tx.QueryRow(ctx, `
SELECT provider_id::text, model_id FROM provider_models WHERE id=$1`,
				t.ProviderModelID).Scan(&owner, &modelName); err != nil {
				return fmt.Errorf("load provider model: %w", err)
			}
			if owner != t.ProviderID {
				return fmt.Errorf("provider model does not belong to selected provider")
			}
			id := t.ProviderModelID
			modelID = &id
			upstreamModel = modelName
		}
		weight := t.Weight
		if weight <= 0 {
			weight = 100
		}
		enabled := true
		if t.Enabled != nil {
			enabled = *t.Enabled
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO routing_targets (routing_id, role, provider_id, provider_model_id, upstream_model,
weight, priority, enabled)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			routingID, role, t.ProviderID, modelID, upstreamModel, weight, t.Priority,
			enabled); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteRouting(ctx context.Context, id string) error {
	cmd, err := s.pool.Exec(ctx, `DELETE FROM routings WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const apiKeySelect = `SELECT id, name, key_prefix, allowed_models, enabled,
expires_at, last_used_at, created_at FROM api_keys`

func scanAPIKey(row rowScanner) (APIKey, error) {
	var k APIKey
	err := row.Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.AllowedModels, &k.Enabled,
		&k.ExpiresAt, &k.LastUsedAt, &k.CreatedAt)
	return k, err
}

func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.pool.Query(ctx, apiKeySelect+` ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]APIKey, 0)
	for rows.Next() {
		k, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) CreateAPIKey(ctx context.Context, in APIKeyInput) (APIKey, string, error) {
	plain, err := randomKey()
	if err != nil {
		return APIKey{}, "", err
	}
	prefix := plain
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	models := in.AllowedModels
	if models == nil {
		models = []string{}
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var id string
	err = s.pool.QueryRow(ctx, `
INSERT INTO api_keys (name, key_prefix, key_hash, allowed_models, enabled, expires_at)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		in.Name, prefix, hashKey(plain), models, enabled,
		in.ExpiresAt).Scan(&id)
	if err != nil {
		return APIKey{}, "", err
	}
	k, err := scanAPIKey(s.pool.QueryRow(ctx, apiKeySelect+` WHERE id=$1`, id))
	return k, plain, err
}

func (s *Store) UpdateAPIKey(ctx context.Context, id string, in APIKeyInput) (APIKey, error) {
	models := in.AllowedModels
	if models == nil {
		models = []string{}
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	cmd, err := s.pool.Exec(ctx, `
UPDATE api_keys SET name=$2, allowed_models=$3, enabled=$4, expires_at=$5
WHERE id=$1`, id, in.Name, models, enabled, in.ExpiresAt)
	if err != nil {
		return APIKey{}, err
	}
	if cmd.RowsAffected() == 0 {
		return APIKey{}, ErrNotFound
	}
	return scanAPIKey(s.pool.QueryRow(ctx, apiKeySelect+` WHERE id=$1`, id))
}

func (s *Store) DeleteAPIKey(ctx context.Context, id string) error {
	cmd, err := s.pool.Exec(ctx, `DELETE FROM api_keys WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AuthenticateAPIKey(ctx context.Context, plain string) (APIKey, error) {
	k, err := scanAPIKey(s.pool.QueryRow(ctx, apiKeySelect+`
WHERE key_hash=$1 AND enabled=TRUE AND (expires_at IS NULL OR expires_at > now())`,
		hashKey(plain)))
	if errors.Is(err, pgx.ErrNoRows) {
		return k, ErrNotFound
	}
	return k, err
}

func (s *Store) TouchAPIKey(ctx context.Context, id string) {
	_, _ = s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at=now() WHERE id=$1`, id)
}

func (s *Store) InsertRequestLog(ctx context.Context, l RequestLog) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO request_logs (request_id, api_schema, model, upstream_model, api_key_name,
provider_name, routing_name, status_code, latency_ms, prompt_tokens, completion_tokens,
cache_read_tokens, total_tokens, cost, audio_seconds, audio_characters, stream, attempt_count,
fallback_used, error, client_ip, ttft_ms, api_key_id, routing_id, provider_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,
nullif($23,'')::uuid, nullif($24,'')::uuid, nullif($25,'')::uuid)`,
		l.RequestID, l.APISchema, l.Model, l.UpstreamModel, l.APIKeyName, l.ProviderName,
		l.RoutingName, l.StatusCode, l.LatencyMS, l.PromptTokens, l.CompletionTokens,
		l.CacheReadTokens, l.TotalTokens,
		l.Cost, l.AudioSeconds, l.AudioCharacters, l.Stream, l.AttemptCount,
		l.FallbackUsed, l.Error, l.ClientIP, l.TTFTMS, l.APIKeyID, l.RoutingID, l.ProviderID)
	return err
}

func (s *Store) ListLogs(ctx context.Context, f LogFilter) ([]RequestLog, int64, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	where := []string{"1=1"}
	args := []any{}
	add := func(clause string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(clause, len(args)))
	}
	// Search is a CEL expression over request_logs fields (see
	// internal/logfilter). It is translated to a parameterized SQL WHERE
	// clause whose placeholders start at $1, so it must be applied before
	// the other filters append their arguments.
	if f.Search != "" {
		sel, err := logfilter.Compile(f.Search)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: %s", ErrInvalid, err)
		}
		where = append(where, sel.Clause)
		args = append(args, sel.Args...)
	}
	if f.APISchema != "" {
		add("api_schema=$%d", f.APISchema)
	}
	if f.Model != "" {
		add("model=$%d", f.Model)
	}
	if f.KeyName != "" {
		add("api_key_name=$%d", f.KeyName)
	}
	if f.Provider != "" {
		add("provider_name=$%d", f.Provider)
	}
	if f.Status > 0 {
		add("status_code=$%d", f.Status)
	}
	if f.From != nil {
		add("created_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("created_at <= $%d", *f.To)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM request_logs WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
SELECT id, created_at, request_id, api_schema, model, upstream_model, api_key_name,
       COALESCE(api_key_id::text, ''), provider_name, COALESCE(provider_id::text, ''),
       routing_name, COALESCE(routing_id::text, ''), status_code, latency_ms, ttft_ms,
       prompt_tokens, completion_tokens, cache_read_tokens, total_tokens, cost::float8,
       audio_seconds::float8, audio_characters, stream, attempt_count, fallback_used,
       error, client_ip
FROM request_logs WHERE %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d`,
		whereSQL, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]RequestLog, 0)
	for rows.Next() {
		var l RequestLog
		err := rows.Scan(&l.ID, &l.CreatedAt, &l.RequestID, &l.APISchema, &l.Model, &l.UpstreamModel,
			&l.APIKeyName, &l.APIKeyID, &l.ProviderName, &l.ProviderID,
			&l.RoutingName, &l.RoutingID, &l.StatusCode, &l.LatencyMS, &l.TTFTMS,
			&l.PromptTokens, &l.CompletionTokens, &l.CacheReadTokens, &l.TotalTokens, &l.Cost,
			&l.AudioSeconds, &l.AudioCharacters, &l.Stream,
			&l.AttemptCount, &l.FallbackUsed, &l.Error, &l.ClientIP)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

// GetStats aggregates request_logs over window. search is an optional CEL
// expression over request_logs fields (see internal/logfilter) applied to
// every aggregation, so the stats describe the same rows the logs page would
// list for that filter.
func (s *Store) GetStats(ctx context.Context, window StatsWindow, search string) (Stats, error) {
	st := Stats{
		RequestsByAPI: map[string]int64{},
		ModelStats:    []ModelStat{},
		RecentSeries:  []TimeSeriesPoint{},
	}
	if window.From.IsZero() {
		window.From = time.Now().Add(-24 * time.Hour)
	}
	granularity := seriesBucket(window, time.Now())
	st.SeriesGranularity = granularity
	where := []string{}
	args := []any{}
	// The CEL filter's placeholders start at $1, so it must be applied before
	// the window bounds append their arguments.
	if strings.TrimSpace(search) != "" {
		sel, err := logfilter.Compile(search)
		if err != nil {
			return st, fmt.Errorf("%w: %s", ErrInvalid, err)
		}
		where = append(where, sel.Clause)
		args = append(args, sel.Args...)
	}
	args = append(args, window.From)
	where = append(where, fmt.Sprintf("created_at >= $%d", len(args)))
	var toArg any
	if window.To != nil {
		toArg = *window.To
	}
	args = append(args, toArg)
	where = append(where, fmt.Sprintf("($%d::timestamptz IS NULL OR created_at <= $%d)", len(args), len(args)))
	whereSQL := strings.Join(where, " AND ")

	// Status split shared by the totals and the series: success is 2xx/3xx,
	// cancelled is the client-closed code 499 (see statusClientClosedRequest
	// in internal/app/gateway.go), error is everything else (status 0 or >=400
	// except 499). failed_requests keeps its old meaning: error + cancelled.
	const (
		successWhere   = "status_code >= 200 AND status_code < 400"
		cancelledWhere = "status_code = 499"
		errorWhere     = "status_code <> 499 AND (status_code >= 400 OR status_code = 0)"
		failedWhere    = "status_code >= 400 OR status_code = 0"
	)

	err := s.pool.QueryRow(ctx, `
SELECT COUNT(*),
       COUNT(*) FILTER (WHERE `+successWhere+`),
       COUNT(*) FILTER (WHERE `+cancelledWhere+`),
       COUNT(*) FILTER (WHERE `+errorWhere+`),
       COUNT(*) FILTER (WHERE `+failedWhere+`),
       COALESCE(AVG(latency_ms),0)::float8,
       COALESCE(PERCENTILE_CONT(0.90) WITHIN GROUP (ORDER BY latency_ms),0)::float8,
       COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms),0)::float8,
       COALESCE(PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY latency_ms),0)::float8,
       COALESCE(SUM(total_tokens),0)::bigint,
       COALESCE(SUM(prompt_tokens),0)::bigint,
       COALESCE(SUM(completion_tokens),0)::bigint,
       COALESCE(SUM(cache_read_tokens),0)::bigint,
       COALESCE(SUM(cost),0)::float8
FROM request_logs WHERE `+whereSQL, args...).Scan(
		&st.TotalRequests, &st.SuccessRequests, &st.CancelledRequests, &st.ErrorRequests,
		&st.FailedRequests, &st.AvgLatencyMS, &st.P90LatencyMS, &st.P95LatencyMS,
		&st.P99LatencyMS, &st.TotalTokens, &st.PromptTokens, &st.CompletionTokens,
		&st.CacheReadTokens, &st.TotalCost)
	if err != nil {
		return st, err
	}
	if st.PromptTokens > 0 {
		st.CacheHitRate = float64(st.CacheReadTokens) / float64(st.PromptTokens)
	}

	rows, err := s.pool.Query(ctx, `
SELECT api_schema, COUNT(*) FROM request_logs WHERE `+whereSQL+`
GROUP BY api_schema`, args...)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return st, err
		}
		st.RequestsByAPI[k] = v
	}
	rows.Close()

	rows, err = s.pool.Query(ctx, `
SELECT model, COUNT(*), COALESCE(SUM(total_tokens),0)::bigint, COALESCE(SUM(cost),0)::float8
FROM request_logs WHERE `+whereSQL+`
GROUP BY model ORDER BY COUNT(*) DESC LIMIT 10`, args...)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var m ModelStat
		if err := rows.Scan(&m.Model, &m.Requests, &m.Tokens, &m.Cost); err != nil {
			rows.Close()
			return st, err
		}
		st.ModelStats = append(st.ModelStats, m)
	}
	rows.Close()

	rows, err = s.pool.Query(ctx, `
SELECT date_trunc('`+granularity+`', created_at) AS bucket, COUNT(*),
       COUNT(*) FILTER (WHERE `+successWhere+`),
       COUNT(*) FILTER (WHERE `+cancelledWhere+`),
       COUNT(*) FILTER (WHERE `+errorWhere+`),
       COALESCE(SUM(total_tokens),0)::bigint,
       COALESCE(SUM(prompt_tokens),0)::bigint,
       COALESCE(SUM(completion_tokens),0)::bigint,
       COALESCE(SUM(cache_read_tokens),0)::bigint,
       COALESCE(SUM(cost),0)::float8,
       COALESCE(AVG(latency_ms),0)::float8,
       COALESCE(PERCENTILE_CONT(0.90) WITHIN GROUP (ORDER BY latency_ms),0)::float8,
       COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms),0)::float8,
       COALESCE(PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY latency_ms),0)::float8,
       COALESCE(SUM(completion_tokens) FILTER (WHERE ttft_ms > 0 AND latency_ms > ttft_ms)
                * 1000.0
                / NULLIF(SUM(latency_ms - ttft_ms) FILTER (WHERE ttft_ms > 0 AND latency_ms > ttft_ms), 0),
                0)::float8
FROM request_logs WHERE `+whereSQL+`
GROUP BY bucket ORDER BY bucket ASC`, args...)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var p TimeSeriesPoint
		if err := rows.Scan(&p.Time, &p.Requests, &p.SuccessRequests, &p.CancelledRequests,
			&p.ErrorRequests, &p.Tokens, &p.PromptTokens, &p.CompletionTokens,
			&p.CacheReadTokens, &p.Cost, &p.AvgLatencyMS, &p.P90LatencyMS, &p.P95LatencyMS,
			&p.P99LatencyMS, &p.Speed); err != nil {
			return st, err
		}
		st.RecentSeries = append(st.RecentSeries, p)
	}
	return st, rows.Err()
}

// seriesBucket picks the trend aggregation granularity for a stats window:
// windows longer than 72 hours are bucketed by day, shorter ones by hour.
func seriesBucket(window StatsWindow, now time.Time) string {
	end := now
	if window.To != nil && window.To.Before(end) {
		end = *window.To
	}
	if end.Sub(window.From) > 72*time.Hour {
		return "day"
	}
	return "hour"
}

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }
