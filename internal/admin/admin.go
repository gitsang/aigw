package admin

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gitsang/aigw/internal/apischema"
	"github.com/gitsang/aigw/internal/domain"
	"github.com/gitsang/aigw/internal/migrate"
	"github.com/gitsang/aigw/internal/store"
	"github.com/gitsang/aigw/internal/upstream"
	"github.com/gitsang/aigw/internal/version"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	store     *store.Store
	log       *slog.Logger
	token     string
	modelsDev priceCatalog
	repos     *domain.Repositories
}

func New(st *store.Store, token string, log *slog.Logger, catalog priceCatalog, repos *domain.Repositories) *Handler {
	return &Handler{store: st, token: token, log: log, modelsDev: catalog, repos: repos}
}

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/admin", func(r chi.Router) {
		r.Use(h.auth)
		r.Get("/session", h.session)
		r.Get("/stats", h.stats)
		r.Get("/logs", h.logs)
		r.Get("/api-schemas", h.listAPISchemas)
		r.Get("/models", h.listModels)
		r.Route("/settings", func(r chi.Router) {
			r.Get("/", h.getSettings)
			r.Put("/", h.updateSettings)
		})
		r.Route("/providers", func(r chi.Router) {
			r.Get("/", h.listProviders)
			r.Post("/", h.createProvider)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", h.getProvider)
				r.Put("/", h.updateProvider)
				r.Delete("/", h.deleteProvider)
				r.Get("/models", h.listProviderModels)
				r.Post("/models", h.createProviderModel)
				r.Post("/models/discover", h.discoverProviderModels)
				r.Get("/models/modelsdev", h.lookupModelPrices)
				r.Post("/models/sync-prices", h.syncModelPrices)
				r.Put("/models/{modelID}", h.updateProviderModel)
				r.Delete("/models/{modelID}", h.deleteProviderModel)
			})
		})
		r.Route("/routings", func(r chi.Router) {
			r.Get("/", h.listRoutings)
			r.Post("/", h.createRouting)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", h.getRouting)
				r.Put("/", h.updateRouting)
				r.Delete("/", h.deleteRouting)
			})
		})
		r.Route("/backup", func(r chi.Router) {
			r.Get("/", h.exportBackup)
			r.Post("/", h.importBackup)
		})
		r.Route("/keys", func(r chi.Router) {
			r.Get("/", h.listKeys)
			r.Post("/", h.createKey)
			r.Route("/{id}", func(r chi.Router) {
				r.Put("/", h.updateKey)
				r.Delete("/", h.deleteKey)
			})
		})
		r.Route("/migrations", func(r chi.Router) {
			r.Get("/", h.listMigrations)
			r.Get("/version", h.migrationVersion)
			r.Delete("/{taskID}", h.deleteMigrationRecord)
		})
	})
}

func (h *Handler) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.token == "" {
			writeError(w, http.StatusUnauthorized, "admin token is not configured")
			return
		}
		provided := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if provided == "" {
			provided = strings.TrimSpace(r.Header.Get("X-Admin-Token"))
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(h.token)) != 1 {
			writeError(w, http.StatusUnauthorized, "invalid admin token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) session(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (h *Handler) listProviders(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListProviders(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) getProvider(w http.ResponseWriter, r *http.Request) {
	item, err := h.store.GetProvider(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) createProvider(w http.ResponseWriter, r *http.Request) {
	var in store.ProviderInput
	if !decode(w, r, &in) {
		return
	}
	if msg := validateProviderInput(in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	item, err := h.store.CreateProvider(r.Context(), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) updateProvider(w http.ResponseWriter, r *http.Request) {
	var in store.ProviderInput
	if !decode(w, r, &in) {
		return
	}
	if msg := validateProviderInput(in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	item, err := h.store.UpdateProvider(r.Context(), chi.URLParam(r, "id"), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func validateProviderInput(in store.ProviderInput) string {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.BaseURL) == "" {
		return "name and base_url are required"
	}
	if slug := strings.TrimSpace(in.Slug); slug != "" {
		for _, r := range slug {
			ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
			if !ok {
				return "slug may only contain lowercase letters, digits, '-' and '_'"
			}
		}
	}
	switch in.ProxyType {
	case store.ProxyHTTP, store.ProxySOCKS5:
		if strings.TrimSpace(in.ProxyURL) == "" {
			return "proxy_url is required when a proxy type is selected"
		}
	case store.ProxyNone:
		if strings.TrimSpace(in.ProxyURL) != "" {
			return "proxy_type is required when proxy_url is set"
		}
	default:
		return "proxy_type must be one of '', 'http', 'socks5'"
	}
	if in.RetryCount < 0 || in.RetryCount > 20 {
		return "retry_count must be between 0 and 20"
	}
	if in.RetryBackoff != "" &&
		in.RetryBackoff != store.BackoffLinear && in.RetryBackoff != store.BackoffExponential {
		return "retry_backoff must be 'exponential' or 'linear'"
	}
	if in.RetryInitialMS < 0 || in.RetryMaxMS < 0 || in.RetryLinearIntervalMS < 0 {
		return "retry delays must not be negative"
	}
	return ""
}

func (h *Handler) deleteProvider(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeleteProvider(r.Context(), chi.URLParam(r, "id")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listRoutings(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListRoutings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) getRouting(w http.ResponseWriter, r *http.Request) {
	item, err := h.store.GetRouting(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func validateRoutingInput(in store.RoutingInput) string {
	if strings.TrimSpace(in.Name) == "" {
		return "name is required"
	}
	if len(in.Targets) == 0 {
		return "at least one target is required"
	}
	return ""
}

func (h *Handler) createRouting(w http.ResponseWriter, r *http.Request) {
	var in store.RoutingInput
	if !decode(w, r, &in) {
		return
	}
	if msg := validateRoutingInput(in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	item, err := h.store.CreateRouting(r.Context(), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) updateRouting(w http.ResponseWriter, r *http.Request) {
	var in store.RoutingInput
	if !decode(w, r, &in) {
		return
	}
	if msg := validateRoutingInput(in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	item, err := h.store.UpdateRouting(r.Context(), chi.URLParam(r, "id"), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteRouting(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeleteRouting(r.Context(), chi.URLParam(r, "id")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listKeys(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListAPIKeys(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// apiKeyBody is the request body of key create/update. The legacy "app" field
// is still accepted (and ignored) so older clients do not break, while any
// other unknown field is rejected.
type apiKeyBody struct {
	store.APIKeyInput
	App string `json:"app"`
}

func decodeAPIKeyInput(w http.ResponseWriter, r *http.Request) (store.APIKeyInput, bool) {
	var body apiKeyBody
	if !decode(w, r, &body) {
		return store.APIKeyInput{}, false
	}
	return body.APIKeyInput, true
}

func (h *Handler) createKey(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeAPIKeyInput(w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	item, key, err := h.store.CreateAPIKey(r.Context(), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"api_key": item, "key": key})
}

func (h *Handler) updateKey(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeAPIKeyInput(w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	item, err := h.store.UpdateAPIKey(r.Context(), chi.URLParam(r, "id"), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteKey(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeleteAPIKey(r.Context(), chi.URLParam(r, "id")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) logs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil {
		limit = 50
	}
	offset, err := strconv.Atoi(q.Get("offset"))
	if err != nil {
		offset = 0
	}
	status, err := strconv.Atoi(q.Get("status"))
	if err != nil {
		status = 0
	}
	filter := store.LogFilter{
		Limit:     limit,
		Offset:    offset,
		APISchema: q.Get("api_schema"),
		Model:     q.Get("model"),
		KeyName:   q.Get("api_key_name"),
		Provider:  q.Get("provider"),
		Status:    status,
		// search carries a CEL expression over request_logs fields (see
		// internal/logfilter); it is translated into SQL by store.ListLogs.
		Search: q.Get("search"),
	}
	window, msg := parseTimeWindow(q.Get("from"), q.Get("to"))
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !window.From.IsZero() {
		from := window.From
		filter.From = &from
	}
	filter.To = window.To
	items, total, err := h.store.ListLogs(r.Context(), filter)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "limit": filter.Limit, "offset": filter.Offset,
	})
}

// parseTimeWindow parses optional RFC3339 `from`/`to` query bounds. It returns
// an error message suitable for a 400 response when a bound is malformed or
// the range is inverted. Both bounds are optional.
func parseTimeWindow(fromRaw, toRaw string) (store.StatsWindow, string) {
	var window store.StatsWindow
	if v := strings.TrimSpace(fromRaw); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return window, "from must be an RFC3339 timestamp"
		}
		window.From = t
	}
	if v := strings.TrimSpace(toRaw); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return window, "to must be an RFC3339 timestamp"
		}
		window.To = &t
	}
	if window.To != nil && !window.From.IsZero() && window.To.Before(window.From) {
		return window, "to must not be before from"
	}
	return window, ""
}

// statsRangeStart resolves the legacy `range` preset (1h/24h/7d/30d) into a
// lower bound relative to now. Unknown or empty values fall back to 24h.
func statsRangeStart(preset string, now time.Time) time.Time {
	switch preset {
	case "1h":
		return now.Add(-time.Hour)
	case "7d":
		return now.Add(-7 * 24 * time.Hour)
	case "30d":
		return now.Add(-30 * 24 * time.Hour)
	default:
		return now.Add(-24 * time.Hour)
	}
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	window, msg := parseTimeWindow(q.Get("from"), q.Get("to"))
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	// Explicit from/to take precedence over the legacy range preset.
	if window.From.IsZero() {
		window.From = statsRangeStart(q.Get("range"), time.Now())
	}
	// search carries a CEL expression over request_logs fields, the same one
	// the logs page uses (see internal/logfilter).
	stats, err := h.store.GetStats(r.Context(), window, q.Get("search"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// listAPISchemas serves the api_schema registry so the web UI does not have
// to hardcode it.
func (h *Handler) listAPISchemas(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, apischema.All())
}

func (h *Handler) listModels(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListModelCatalog(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.store.GetSettings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (h *Handler) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if !decode(w, r, &in) {
		return
	}
	settings, err := h.store.UpdateSettings(r.Context(), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// backupBodyLimit is larger than decode's 2 MB: a backup carries every
// provider, model, routing and target in one document.
const backupBodyLimit = 32 << 20

func (h *Handler) exportBackup(w http.ResponseWriter, r *http.Request) {
	doc, err := h.store.ExportBackup(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		h.fail(w, err)
		return
	}
	filename := "aigw-backup-" + time.Now().UTC().Format("20060102T150405Z") + ".json"
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(body, '\n'))
}

func (h *Handler) importBackup(w http.ResponseWriter, r *http.Request) {
	var doc store.Backup
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, backupBodyLimit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		writeError(w, http.StatusBadRequest, "invalid backup JSON body: "+err.Error())
		return
	}
	result, err := h.store.ImportBackup(r.Context(), doc)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) listProviderModels(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListProviderModels(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) createProviderModel(w http.ResponseWriter, r *http.Request) {
	var in store.ProviderModelInput
	if !decode(w, r, &in) {
		return
	}
	item, err := h.store.CreateProviderModel(r.Context(), chi.URLParam(r, "id"), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) updateProviderModel(w http.ResponseWriter, r *http.Request) {
	var in store.ProviderModelInput
	if !decode(w, r, &in) {
		return
	}
	item, err := h.store.UpdateProviderModel(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "modelID"), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteProviderModel(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeleteProviderModel(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "modelID")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) discoverProviderModels(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "id")
	provider, creds, err := h.store.ProviderCredentials(r.Context(), providerID)
	if err != nil {
		h.fail(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	discovered, err := upstream.NewClient().ListModels(ctx, provider, creds.APIKey, creds.ProxyPassword, provider.Headers)
	if err != nil {
		h.fail(w, err)
		return
	}
	models := make([]store.DiscoveredModel, 0, len(discovered))
	for _, m := range discovered {
		models = append(models, store.DiscoveredModel{ID: m.ID, DisplayName: m.Name})
	}
	items, err := h.store.UpsertDiscoveredModels(r.Context(), providerID, models)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"discovered": len(models), "models": items})
}

type migrationRecord struct {
	TaskID      string     `json:"task_id"`
	Status      string     `json:"status"`
	Version     string     `json:"version"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	Error       string     `json:"error"`
}

func (h *Handler) listMigrations(w http.ResponseWriter, r *http.Request) {
	if h.repos == nil {
		writeError(w, http.StatusInternalServerError, "migrations are not configured")
		return
	}
	recs, err := h.repos.MigrationTask().List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]migrationRecord, 0, len(recs))
	for _, rec := range recs {
		status := "failed"
		if rec.Complete {
			status = "success"
		}
		completed := rec.CompletedTime
		items = append(items, migrationRecord{
			TaskID:      rec.Task,
			Status:      status,
			Version:     rec.Version,
			CompletedAt: &completed,
		})
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) migrationVersion(w http.ResponseWriter, r *http.Request) {
	if h.repos == nil {
		writeError(w, http.StatusInternalServerError, "migrations are not configured")
		return
	}
	rec, ok, err := h.repos.SchemaVersion().Get(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := map[string]any{
		"version":     version.Version,
		"schema":      "",
		"migrated_at": nil,
		"floor":       migrate.MigrationFloor,
	}
	if ok {
		out["schema"] = rec.Schema
		out["migrated_at"] = rec.MigratedAt
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) deleteMigrationRecord(w http.ResponseWriter, r *http.Request) {
	taskID := strings.TrimSpace(chi.URLParam(r, "taskID"))
	if taskID == "" {
		writeError(w, http.StatusBadRequest, "task_id is required")
		return
	}
	if h.repos == nil {
		writeError(w, http.StatusInternalServerError, "migrations are not configured")
		return
	}
	if err := h.repos.MigrationTask().Delete(r.Context(), taskID); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if errors.Is(err, store.ErrInvalid) {
		writeError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), store.ErrInvalid.Error()+": "))
		return
	}
	h.log.Error("admin request failed", "error", err)
	writeError(w, http.StatusInternalServerError, err.Error())
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
