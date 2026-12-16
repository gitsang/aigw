package store

// Backup and restore of the whole gateway configuration.
//
// A backup never contains plaintext secrets: provider credentials are exported
// exactly as they are stored, i.e. AES-GCM ciphertext under the server's
// security.encryption_key, and API keys are exported as their SHA-256 hash.
// Runtime data (request_logs) and last_used_at are not exported.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gitsang/aigw/internal/rules"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	BackupFormat  = "aigw.backup"
	BackupVersion = 1
)

// Backup is the document written by GET /api/admin/backup and accepted by
// POST /api/admin/backup.
//
// On import every section is optional: a section that is present (even as an
// empty array) replaces all rows of that kind, a section that is absent leaves
// the stored rows untouched.
type Backup struct {
	Format         string                 `json:"format"`
	Version        int                    `json:"version"`
	ExportedAt     *time.Time             `json:"exported_at,omitempty"`
	Settings       *BackupSettings        `json:"settings,omitempty"`
	Providers      *[]BackupProvider      `json:"providers,omitempty"`
	ProviderModels *[]BackupProviderModel `json:"provider_models,omitempty"`
	Routings       *[]BackupRouting       `json:"routings,omitempty"`
	APIKeys        *[]BackupAPIKey        `json:"api_keys,omitempty"`
}

// BackupSettings is the gateway settings document. It is a plain struct (unlike
// store.Settings, which accepts the legacy "auto_route_match" key through a
// custom UnmarshalJSON) so that DisallowUnknownFields also rejects typos inside
// the settings object.
type BackupSettings struct {
	AutoModelMatch bool `json:"auto_model_match"`
}

type BackupProvider struct {
	ID                      string            `json:"id"`
	Slug                    string            `json:"slug"`
	Name                    string            `json:"name"`
	Description             string            `json:"description"`
	BaseURL                 string            `json:"base_url"`
	AuthType                string            `json:"auth_type"`
	APIKeyCiphertext        string            `json:"api_key_ciphertext"`
	APIKeyLast4             string            `json:"api_key_last4"`
	Headers                 map[string]string `json:"headers"`
	TimeoutMS               int               `json:"timeout_ms"`
	APISchema               APISchema         `json:"api_schema"`
	Enabled                 *bool             `json:"enabled,omitempty"`
	RetryCount              int               `json:"retry_count"`
	RetryBackoff            string            `json:"retry_backoff"`
	RetryInitialMS          int               `json:"retry_initial_ms"`
	RetryMaxMS              int               `json:"retry_max_ms"`
	RetryLinearIntervalMS   int               `json:"retry_linear_interval_ms"`
	ProxyType               string            `json:"proxy_type"`
	ProxyURL                string            `json:"proxy_url"`
	ProxyUsername           string            `json:"proxy_username"`
	ProxyPasswordCiphertext string            `json:"proxy_password_ciphertext"`
	ProxyPasswordLast4      string            `json:"proxy_password_last4"`
	CreatedAt               *time.Time        `json:"created_at,omitempty"`
}

type BackupProviderModel struct {
	ID              string     `json:"id"`
	ProviderID      string     `json:"provider_id"`
	ModelID         string     `json:"model_id"`
	DisplayName     string     `json:"display_name"`
	Source          string     `json:"source"`
	APISchema       APISchema  `json:"api_schema"`
	ContextWindow   int        `json:"context_window"`
	MaxOutputTokens int        `json:"max_output_tokens"`
	Cost            ModelCost  `json:"cost"`
	Enabled         *bool      `json:"enabled,omitempty"`
	CreatedAt       *time.Time `json:"created_at,omitempty"`
}

type BackupRouting struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Rules       string         `json:"rules"`
	Priority    int            `json:"priority"`
	Enabled     *bool          `json:"enabled,omitempty"`
	CreatedAt   *time.Time     `json:"created_at,omitempty"`
	Targets     []BackupTarget `json:"targets"`
}

type BackupTarget struct {
	ID              string     `json:"id"`
	Role            string     `json:"role"`
	ProviderID      string     `json:"provider_id"`
	ProviderModelID string     `json:"provider_model_id"`
	UpstreamModel   string     `json:"upstream_model"`
	Weight          int        `json:"weight"`
	Priority        int        `json:"priority"`
	Enabled         *bool      `json:"enabled,omitempty"`
	CreatedAt       *time.Time `json:"created_at,omitempty"`
}

type BackupAPIKey struct {
	Name          string     `json:"name"`
	KeyPrefix     string     `json:"key_prefix"`
	KeyHash       string     `json:"key_hash"`
	AllowedModels []string   `json:"allowed_models"`
	Enabled       *bool      `json:"enabled,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at"`
	CreatedAt     *time.Time `json:"created_at,omitempty"`

	// App is accepted for compatibility with backups exported before the app
	// field was removed and is ignored on import. It is never set on export.
	App string `json:"app,omitempty"`
}

// BackupResult reports what a restore wrote.
type BackupResult struct {
	Settings       bool `json:"settings"`
	Providers      int  `json:"providers"`
	ProviderModels int  `json:"provider_models"`
	Routings       int  `json:"routings"`
	RoutingTargets int  `json:"routing_targets"`
	APIKeys        int  `json:"api_keys"`
}

func backupSection[T any](section *[]T) []T {
	if section == nil {
		return nil
	}
	return *section
}

func boolOr(in *bool, fallback bool) bool {
	if in == nil {
		return fallback
	}
	return *in
}

func timeOrNow(in *time.Time) any {
	if in == nil || in.IsZero() {
		return nil
	}
	return *in
}

// ---------------------------------------------------------------- export

const backupProviderSelect = `
SELECT id, slug, name, description, base_url, auth_type,
       api_key_ciphertext, api_key_last4, headers, timeout_ms, api_schema, enabled,
       retry_count, retry_backoff, retry_initial_ms, retry_max_ms, retry_linear_interval_ms,
       proxy_type, proxy_url, proxy_username, proxy_password_ciphertext, proxy_password_last4,
       created_at
FROM providers ORDER BY created_at ASC, id ASC`

const backupProviderModelSelect = `
SELECT id, provider_id, model_id, display_name, source, api_schema,
       context_window, max_output_tokens,
       cost_currency, cost_input::float8, cost_output::float8,
       cost_cache_read::float8, cost_cache_write::float8,
       cost_input_per_second::float8, cost_input_per_character::float8, cost_tiers,
       enabled, created_at
FROM provider_models ORDER BY created_at ASC, id ASC`

const backupRoutingSelect = `
SELECT id, name, description, rules, priority, enabled, created_at
FROM routings ORDER BY created_at ASC, id ASC`

const backupTargetSelect = `
SELECT id, routing_id, role, provider_id, COALESCE(provider_model_id::text, ''),
       upstream_model, weight, priority, enabled, created_at
FROM routing_targets ORDER BY created_at ASC, id ASC`

const backupAPIKeySelect = `
SELECT name, key_prefix, key_hash, allowed_models, enabled, expires_at, created_at
FROM api_keys ORDER BY created_at ASC, id ASC`

// ExportBackup reads the whole configuration. Provider secrets are copied as
// stored; nothing is decrypted.
func (s *Store) ExportBackup(ctx context.Context) (Backup, error) {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return Backup{}, err
	}
	providers, err := s.exportProviders(ctx)
	if err != nil {
		return Backup{}, err
	}
	models, err := s.exportProviderModels(ctx)
	if err != nil {
		return Backup{}, err
	}
	routings, err := s.exportRoutings(ctx)
	if err != nil {
		return Backup{}, err
	}
	keys, err := s.exportAPIKeys(ctx)
	if err != nil {
		return Backup{}, err
	}
	exportedAt := time.Now().UTC().Truncate(time.Second)
	return Backup{
		Format:         BackupFormat,
		Version:        BackupVersion,
		ExportedAt:     &exportedAt,
		Settings:       &BackupSettings{AutoModelMatch: settings.AutoModelMatch},
		Providers:      &providers,
		ProviderModels: &models,
		Routings:       &routings,
		APIKeys:        &keys,
	}, nil
}

func (s *Store) exportProviders(ctx context.Context) ([]BackupProvider, error) {
	rows, err := s.pool.Query(ctx, backupProviderSelect)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupProvider{}
	for rows.Next() {
		var p BackupProvider
		var headers, schema []byte
		var enabled bool
		var createdAt time.Time
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Description, &p.BaseURL, &p.AuthType,
			&p.APIKeyCiphertext, &p.APIKeyLast4, &headers, &p.TimeoutMS, &schema, &enabled,
			&p.RetryCount, &p.RetryBackoff, &p.RetryInitialMS, &p.RetryMaxMS,
			&p.RetryLinearIntervalMS,
			&p.ProxyType, &p.ProxyURL, &p.ProxyUsername,
			&p.ProxyPasswordCiphertext, &p.ProxyPasswordLast4,
			&createdAt); err != nil {
			return nil, err
		}
		p.Headers = decodeHeaders(headers)
		p.APISchema = decodeAPISchema(schema)
		p.Enabled = &enabled
		p.CreatedAt = &createdAt
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) exportProviderModels(ctx context.Context) ([]BackupProviderModel, error) {
	rows, err := s.pool.Query(ctx, backupProviderModelSelect)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupProviderModel{}
	for rows.Next() {
		var m BackupProviderModel
		var schema, tiers []byte
		var enabled bool
		var createdAt time.Time
		if err := rows.Scan(&m.ID, &m.ProviderID, &m.ModelID, &m.DisplayName, &m.Source,
			&schema, &m.ContextWindow, &m.MaxOutputTokens,
			&m.Cost.Currency, &m.Cost.Input, &m.Cost.Output,
			&m.Cost.CacheRead, &m.Cost.CacheWrite,
			&m.Cost.InputCostPerSecond, &m.Cost.InputCostPerCharacter, &tiers,
			&enabled, &createdAt); err != nil {
			return nil, err
		}
		m.APISchema = decodeAPISchema(schema)
		m.Cost.Tiers = []CostTier{}
		if len(tiers) > 0 {
			_ = json.Unmarshal(tiers, &m.Cost.Tiers)
		}
		m.Enabled = &enabled
		m.CreatedAt = &createdAt
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) exportRoutings(ctx context.Context) ([]BackupRouting, error) {
	rows, err := s.pool.Query(ctx, backupRoutingSelect)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupRouting{}
	index := map[string]int{}
	for rows.Next() {
		var rt BackupRouting
		var enabled bool
		var createdAt time.Time
		if err := rows.Scan(&rt.ID, &rt.Name, &rt.Description, &rt.Rules, &rt.Priority,
			&enabled, &createdAt); err != nil {
			return nil, err
		}
		rt.Enabled = &enabled
		rt.CreatedAt = &createdAt
		rt.Targets = []BackupTarget{}
		index[rt.ID] = len(out)
		out = append(out, rt)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	trows, err := s.pool.Query(ctx, backupTargetSelect)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	for trows.Next() {
		var t BackupTarget
		var routingID string
		var enabled bool
		var createdAt time.Time
		if err := trows.Scan(&t.ID, &routingID, &t.Role, &t.ProviderID, &t.ProviderModelID,
			&t.UpstreamModel, &t.Weight, &t.Priority, &enabled, &createdAt); err != nil {
			return nil, err
		}
		t.Enabled = &enabled
		t.CreatedAt = &createdAt
		if i, ok := index[routingID]; ok {
			out[i].Targets = append(out[i].Targets, t)
		}
	}
	return out, trows.Err()
}

func (s *Store) exportAPIKeys(ctx context.Context) ([]BackupAPIKey, error) {
	rows, err := s.pool.Query(ctx, backupAPIKeySelect)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupAPIKey{}
	for rows.Next() {
		var k BackupAPIKey
		var enabled bool
		var createdAt time.Time
		if err := rows.Scan(&k.Name, &k.KeyPrefix, &k.KeyHash, &k.AllowedModels,
			&enabled, &k.ExpiresAt, &createdAt); err != nil {
			return nil, err
		}
		if k.AllowedModels == nil {
			k.AllowedModels = []string{}
		}
		k.Enabled = &enabled
		k.CreatedAt = &createdAt
		out = append(out, k)
	}
	return out, rows.Err()
}

// -------------------------------------------------------------- validation

// ImportBackup validates the document, then replaces every present section in
// a single transaction. Rows keep their ids and creation timestamps so that
// cross references and created_at ordering survive.
func (s *Store) ImportBackup(ctx context.Context, doc Backup) (BackupResult, error) {
	result := BackupResult{Settings: doc.Settings != nil}
	providers := backupSection(doc.Providers)
	models := backupSection(doc.ProviderModels)
	routings := backupSection(doc.Routings)
	keys := backupSection(doc.APIKeys)

	// Validate everything before touching the database: a restore must either
	// apply completely or not at all.
	if err := s.validateBackup(ctx, doc); err != nil {
		return result, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)

	// Delete in FK-safe order: routings cascade into routing_targets;
	// provider_models and providers are then unreferenced.
	if doc.Routings != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM routings`); err != nil {
			return result, mapBackupDeleteErr(err, "routings")
		}
	}
	if doc.ProviderModels != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM provider_models`); err != nil {
			return result, mapBackupDeleteErr(err, "provider models")
		}
	}
	if doc.Providers != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM providers`); err != nil {
			return result, mapBackupDeleteErr(err, "providers")
		}
	}
	if doc.APIKeys != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM api_keys`); err != nil {
			return result, mapBackupDeleteErr(err, "API keys")
		}
	}

	for _, p := range providers {
		if err := insertBackupProvider(ctx, tx, p); err != nil {
			return result, err
		}
	}
	result.Providers = len(providers)

	for _, m := range models {
		if err := insertBackupProviderModel(ctx, tx, m); err != nil {
			return result, err
		}
	}
	result.ProviderModels = len(models)

	for _, rt := range routings {
		if err := insertBackupRouting(ctx, tx, rt); err != nil {
			return result, err
		}
		result.Routings++
		result.RoutingTargets += len(rt.Targets)
	}

	for _, k := range keys {
		if err := insertBackupAPIKey(ctx, tx, k); err != nil {
			return result, err
		}
	}
	result.APIKeys = len(keys)

	if doc.Settings != nil {
		raw, err := json.Marshal(Settings{AutoModelMatch: doc.Settings.AutoModelMatch})
		if err != nil {
			return result, err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO settings (key, value) VALUES ('gateway', $1)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, raw); err != nil {
			return result, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Store) validateBackup(ctx context.Context, doc Backup) error {
	if doc.Format != BackupFormat {
		return fmt.Errorf("%w: format must be %q, got %q", ErrInvalid, BackupFormat, doc.Format)
	}
	if doc.Version != BackupVersion {
		return fmt.Errorf("%w: unsupported backup version %d (this build understands version %d)",
			ErrInvalid, doc.Version, BackupVersion)
	}
	// Replacing providers deletes the rows the other sections reference: provider
	// models cascade away, routing targets are ON DELETE RESTRICT. Refusing the
	// combination keeps the "absent section is left untouched" promise.
	if doc.Providers != nil && doc.ProviderModels == nil {
		return fmt.Errorf("%w: the providers section cannot be restored without provider_models (replacing providers deletes their models); include provider_models in the file", ErrInvalid)
	}
	if doc.Providers != nil && doc.Routings == nil {
		return fmt.Errorf("%w: the providers section cannot be restored without routings (routing targets reference providers); include routings in the file", ErrInvalid)
	}

	providerIDs := map[string]bool{}
	providerSeen := map[string]bool{}
	for i, p := range backupSection(doc.Providers) {
		where := fmt.Sprintf("providers[%d]", i)
		providerID, err := requireUUID(where+".id", p.ID)
		if err != nil {
			return err
		}
		if providerSeen[providerID] {
			return fmt.Errorf("%w: %s: duplicate provider id %q", ErrInvalid, where, providerID)
		}
		providerSeen[providerID] = true
		if strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("%w: %s: name is required", ErrInvalid, where)
		}
		slug := strings.TrimSpace(p.Slug)
		for _, r := range slug {
			if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-' && r != '_' {
				return fmt.Errorf("%w: %s: slug may only contain lowercase letters, digits, '-' and '_'", ErrInvalid, where)
			}
		}
		switch p.AuthType {
		case "", "bearer", "x-api-key", "x-goog-api-key", "none":
		default:
			return fmt.Errorf("%w: %s: auth_type must be one of bearer, x-api-key, x-goog-api-key, none", ErrInvalid, where)
		}
		switch p.ProxyType {
		case ProxyNone, ProxyHTTP, ProxySOCKS5:
		default:
			return fmt.Errorf("%w: %s: proxy_type must be one of '', 'http', 'socks5'", ErrInvalid, where)
		}
		switch p.RetryBackoff {
		case "", BackoffExponential, BackoffLinear:
		default:
			return fmt.Errorf("%w: %s: retry_backoff must be 'exponential' or 'linear'", ErrInvalid, where)
		}
		if p.TimeoutMS < 0 {
			return fmt.Errorf("%w: %s: timeout_ms must not be negative", ErrInvalid, where)
		}
		if p.RetryCount < 0 || p.RetryCount > 20 {
			return fmt.Errorf("%w: %s: retry_count must be between 0 and 20", ErrInvalid, where)
		}
		if p.RetryInitialMS < 0 || p.RetryMaxMS < 0 || p.RetryLinearIntervalMS < 0 {
			return fmt.Errorf("%w: %s: retry delays must not be negative", ErrInvalid, where)
		}
		if _, err := normalizeAPISchema(p.APISchema); err != nil {
			return fmt.Errorf("%w: %s: %s", ErrInvalid, where, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
		}
		if err := s.checkCiphertext(where+".api_key_ciphertext", p.APIKeyCiphertext); err != nil {
			return err
		}
		if err := s.checkCiphertext(where+".proxy_password_ciphertext", p.ProxyPasswordCiphertext); err != nil {
			return err
		}
		providerIDs[providerID] = true
	}

	// A file that omits the providers section keeps the stored providers, so
	// references have to be checked against those instead.
	if doc.Providers == nil {
		live, err := s.liveProviderIDs(ctx)
		if err != nil {
			return err
		}
		providerIDs = live
	}

	// provider model id → owning provider id.
	modelOwners := map[string]string{}
	modelSeen := map[string]bool{}
	for i, m := range backupSection(doc.ProviderModels) {
		where := fmt.Sprintf("provider_models[%d]", i)
		modelPK, err := requireUUID(where+".id", m.ID)
		if err != nil {
			return err
		}
		if modelSeen[modelPK] {
			return fmt.Errorf("%w: %s: duplicate provider model id %q", ErrInvalid, where, modelPK)
		}
		modelSeen[modelPK] = true
		providerID, err := requireUUID(where+".provider_id", m.ProviderID)
		if err != nil {
			return err
		}
		if !providerIDs[providerID] {
			return fmt.Errorf("%w: %s: provider_id %q does not exist in providers", ErrInvalid, where, providerID)
		}
		if strings.TrimSpace(m.ModelID) == "" {
			return fmt.Errorf("%w: %s: model_id is required", ErrInvalid, where)
		}
		if m.ContextWindow < 0 || m.MaxOutputTokens < 0 {
			return fmt.Errorf("%w: %s: context_window and max_output_tokens must not be negative", ErrInvalid, where)
		}
		switch m.Source {
		case "", "manual", "discovered":
		default:
			return fmt.Errorf("%w: %s: source must be 'manual' or 'discovered'", ErrInvalid, where)
		}
		if _, err := normalizeAPISchema(m.APISchema); err != nil {
			return fmt.Errorf("%w: %s: %s", ErrInvalid, where, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
		}
		if _, err := normalizeModelCost(m.Cost); err != nil {
			return fmt.Errorf("%w: %s: %s", ErrInvalid, where, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
		}
		modelOwners[modelPK] = providerID
	}
	if doc.ProviderModels == nil {
		live, err := s.liveProviderModels(ctx)
		if err != nil {
			return err
		}
		modelOwners = live
	}

	routingSeen := map[string]bool{}
	targetSeen := map[string]bool{}
	for i, rt := range backupSection(doc.Routings) {
		where := fmt.Sprintf("routings[%d]", i)
		routingID, err := requireUUID(where+".id", rt.ID)
		if err != nil {
			return err
		}
		if routingSeen[routingID] {
			return fmt.Errorf("%w: %s: duplicate routing id %q", ErrInvalid, where, routingID)
		}
		routingSeen[routingID] = true
		if strings.TrimSpace(rt.Name) == "" {
			return fmt.Errorf("%w: %s: name is required", ErrInvalid, where)
		}
		if err := rules.Validate(rt.Rules); err != nil {
			return fmt.Errorf("%w: %s: %s", ErrInvalid, where, err)
		}
		for j, t := range rt.Targets {
			twhere := fmt.Sprintf("%s.targets[%d]", where, j)
			targetID, err := requireUUID(twhere+".id", t.ID)
			if err != nil {
				return err
			}
			if targetSeen[targetID] {
				return fmt.Errorf("%w: %s: duplicate routing target id %q", ErrInvalid, twhere, targetID)
			}
			targetSeen[targetID] = true
			switch t.Role {
			case "", RoleLB, RoleFallback:
			default:
				return fmt.Errorf("%w: %s: role must be 'lb' or 'fallback'", ErrInvalid, twhere)
			}
			providerID, err := requireUUID(twhere+".provider_id", t.ProviderID)
			if err != nil {
				return err
			}
			if !providerIDs[providerID] {
				return fmt.Errorf("%w: %s: provider_id %q does not exist in providers", ErrInvalid, twhere, providerID)
			}
			if strings.TrimSpace(t.ProviderModelID) != "" {
				modelPK, err := requireUUID(twhere+".provider_model_id", t.ProviderModelID)
				if err != nil {
					return err
				}
				owner, ok := modelOwners[modelPK]
				if !ok {
					return fmt.Errorf("%w: %s: provider_model_id %q does not exist in provider_models",
						ErrInvalid, twhere, modelPK)
				}
				if owner != providerID {
					return fmt.Errorf("%w: %s: provider_model_id %q does not belong to provider %q",
						ErrInvalid, twhere, modelPK, providerID)
				}
			}
			if t.Weight < 0 {
				return fmt.Errorf("%w: %s: weight must not be negative", ErrInvalid, twhere)
			}
		}
	}

	for i, k := range backupSection(doc.APIKeys) {
		where := fmt.Sprintf("api_keys[%d]", i)
		if strings.TrimSpace(k.Name) == "" {
			return fmt.Errorf("%w: %s: name is required", ErrInvalid, where)
		}
		if strings.TrimSpace(k.KeyHash) == "" {
			return fmt.Errorf("%w: %s: key_hash is required", ErrInvalid, where)
		}
	}
	return nil
}

// normID renders an already-validated UUID in its canonical form so that a
// file using upper-case hex still references the same rows on insert.
func normID(value string) string {
	trimmed := strings.TrimSpace(value)
	if id, err := uuid.Parse(trimmed); err == nil {
		return id.String()
	}
	return trimmed
}

// requireUUID insists on a parseable UUID and returns its canonical, trimmed
// form so callers key their maps exactly like the insert statements do.
func requireUUID(field, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("%w: %s is required", ErrInvalid, field)
	}
	id, err := uuid.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %s must be a UUID, got %q", ErrInvalid, field, value)
	}
	return id.String(), nil
}

// checkCiphertext proves that a stored secret was encrypted with this
// instance's key. The plaintext is discarded: nothing here needs it.
func (s *Store) checkCiphertext(field, ciphertext string) error {
	if ciphertext == "" {
		return nil
	}
	if s.cipher == nil {
		return fmt.Errorf("%w: cannot verify %s: encryption is not configured", ErrInvalid, field)
	}
	if _, err := s.cipher.Decrypt(ciphertext); err != nil {
		return fmt.Errorf(
			"%w: backup was created with a different encryption_key; restore on an instance with the matching key (%s does not decrypt)",
			ErrInvalid, field)
	}
	return nil
}

func (s *Store) liveProviderIDs(ctx context.Context) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text FROM providers`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) liveProviderModels(ctx context.Context) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, provider_id::text FROM provider_models`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, providerID string
		if err := rows.Scan(&id, &providerID); err != nil {
			return nil, err
		}
		out[id] = providerID
	}
	return out, rows.Err()
}

// ----------------------------------------------------------------- inserts

func insertBackupProvider(ctx context.Context, tx pgx.Tx, p BackupProvider) error {
	schema, err := normalizeAPISchema(p.APISchema)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO providers (id, slug, name, description, base_url, auth_type,
api_key_ciphertext, api_key_last4, headers, timeout_ms, api_schema, enabled,
retry_count, retry_backoff, retry_initial_ms, retry_max_ms, retry_linear_interval_ms,
proxy_type, proxy_url, proxy_username, proxy_password_ciphertext, proxy_password_last4,
created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,
        COALESCE($23::timestamptz, now()), COALESCE($23::timestamptz, now()))`,
		normID(p.ID), p.Slug, p.Name, p.Description, p.BaseURL,
		normalizeAuthType(p.AuthType), p.APIKeyCiphertext, p.APIKeyLast4,
		marshalHeaders(p.Headers), normalizeTimeout(p.TimeoutMS), marshalAPISchema(schema),
		boolOr(p.Enabled, true),
		normalizeProviderRetryCount(p.RetryCount), normalizeBackoff(p.RetryBackoff),
		p.RetryInitialMS, p.RetryMaxMS, p.RetryLinearIntervalMS,
		normalizeProxyType(p.ProxyType), p.ProxyURL, p.ProxyUsername,
		p.ProxyPasswordCiphertext, p.ProxyPasswordLast4,
		timeOrNow(p.CreatedAt))
	if err != nil {
		return mapBackupErr(err, "provider (name, slug or id)")
	}
	return nil
}

func insertBackupProviderModel(ctx context.Context, tx pgx.Tx, m BackupProviderModel) error {
	schema, err := normalizeAPISchema(m.APISchema)
	if err != nil {
		return err
	}
	cost, err := normalizeModelCost(m.Cost)
	if err != nil {
		return err
	}
	source := "manual"
	if m.Source == "discovered" {
		source = "discovered"
	}
	_, err = tx.Exec(ctx, `
INSERT INTO provider_models (id, provider_id, model_id, display_name, source, api_schema,
context_window, max_output_tokens,
cost_currency, cost_input, cost_output, cost_cache_read, cost_cache_write,
cost_input_per_second, cost_input_per_character, cost_tiers,
enabled, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,
        COALESCE($18::timestamptz, now()), COALESCE($18::timestamptz, now()))`,
		normID(m.ID), normID(m.ProviderID), m.ModelID, m.DisplayName,
		source, marshalAPISchema(schema), m.ContextWindow, m.MaxOutputTokens,
		cost.Currency, cost.Input, cost.Output, cost.CacheRead, cost.CacheWrite,
		cost.InputCostPerSecond, cost.InputCostPerCharacter,
		marshalCostTiers(cost.Tiers), boolOr(m.Enabled, true), timeOrNow(m.CreatedAt))
	if err != nil {
		return mapBackupErr(err, "provider model (id or model_id)")
	}
	return nil
}

func insertBackupRouting(ctx context.Context, tx pgx.Tx, rt BackupRouting) error {
	if _, err := tx.Exec(ctx, `
INSERT INTO routings (id, name, description, rules, priority, enabled, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6, COALESCE($7::timestamptz, now()), COALESCE($7::timestamptz, now()))`,
		normID(rt.ID), rt.Name, rt.Description, rt.Rules, rt.Priority,
		boolOr(rt.Enabled, true), timeOrNow(rt.CreatedAt)); err != nil {
		return mapBackupErr(err, "routing (name or id)")
	}
	for _, t := range rt.Targets {
		var providerModelID any
		if strings.TrimSpace(t.ProviderModelID) != "" {
			providerModelID = normID(t.ProviderModelID)
		}
		role := RoleLB
		if t.Role == RoleFallback {
			role = RoleFallback
		}
		weight := t.Weight
		if weight <= 0 {
			weight = 100
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO routing_targets (id, routing_id, role, provider_id, provider_model_id,
upstream_model, weight, priority, enabled, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,
        COALESCE($10::timestamptz, now()), COALESCE($10::timestamptz, now()))`,
			normID(t.ID), normID(rt.ID), role,
			normID(t.ProviderID), providerModelID, t.UpstreamModel,
			weight, t.Priority, boolOr(t.Enabled, true), timeOrNow(t.CreatedAt)); err != nil {
			return mapBackupErr(err, "routing target (id, provider or provider model)")
		}
	}
	return nil
}

func insertBackupAPIKey(ctx context.Context, tx pgx.Tx, k BackupAPIKey) error {
	allowed := k.AllowedModels
	if allowed == nil {
		allowed = []string{}
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO api_keys (name, key_prefix, key_hash, allowed_models, enabled, expires_at, created_at)
VALUES ($1,$2,$3,$4,$5,$6, COALESCE($7::timestamptz, now()))`,
		k.Name, k.KeyPrefix, k.KeyHash, allowed, boolOr(k.Enabled, true),
		k.ExpiresAt, timeOrNow(k.CreatedAt)); err != nil {
		return mapBackupErr(err, "API key (key_hash)")
	}
	return nil
}

// ------------------------------------------------------------------- errors

func mapBackupErr(err error, label string) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "duplicate key") {
		return fmt.Errorf("%w: %s already exists", ErrConflict, label)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23503":
			return fmt.Errorf("%w: %s references a row that does not exist: %s",
				ErrInvalid, label, strings.TrimSpace(pgErr.Detail))
		case "23502", "23514", "22P02", "22003":
			detail := strings.TrimSpace(pgErr.Message)
			if d := strings.TrimSpace(pgErr.Detail); d != "" {
				detail += ": " + d
			}
			return fmt.Errorf("%w: %s: %s", ErrInvalid, label, detail)
		}
	}
	return err
}

func mapBackupDeleteErr(err error, table string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return fmt.Errorf("%w: cannot replace %s because other rows still reference them: %s; include the related section in the backup file",
			ErrConflict, table, strings.TrimSpace(pgErr.Detail))
	}
	return err
}
