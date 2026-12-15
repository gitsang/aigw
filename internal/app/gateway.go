package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gitsang/aigw/internal/config"
	"github.com/gitsang/aigw/internal/router"
	"github.com/gitsang/aigw/internal/rules"
	"github.com/gitsang/aigw/internal/store"
	"github.com/gitsang/aigw/internal/translate"
	"github.com/gitsang/aigw/internal/upstream"
	"github.com/gitsang/aigw/pkg/sse"
	"github.com/google/uuid"
)

const (
	// statusClientClosedRequest is the de-facto nginx code for "the client
	// closed the connection before we answered". It is recorded in request_logs
	// instead of a 5xx so a caller hanging up is not counted as an outage.
	statusClientClosedRequest = 499
)

type App struct {
	cfg      config.Config
	store    *store.Store
	upstream *upstream.Client
	runner   *router.Runner
	log      *slog.Logger
	started  time.Time
}

func New(cfg config.Config, st *store.Store, log *slog.Logger) *App {
	return &App{
		cfg: cfg, store: st, upstream: upstream.NewClient(), runner: router.NewRunner(),
		log: log, started: time.Now(),
	}
}

type attemptState struct {
	target     store.RuntimeTarget
	reader     *sse.Reader
	firstEvent *sse.Event
	parsed     translate.Response
	usage      translate.Usage
}

func apiSchemaForPath(path string) string {
	switch path {
	case "/v1/responses":
		return translate.APIResponses
	case "/v1/messages", "/messages":
		return translate.APIMessages
	case "/v1beta/interactions", "/v1/interactions":
		return translate.APIInteractions
	default:
		return translate.APIChat
	}
}

func (a *App) Gateway(apiSchema string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := "req_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		w.Header().Set("X-Request-ID", requestID)

		apiKey, err := a.authenticateAPIKey(r)
		if err != nil {
			writeGatewayError(w, apiSchema, http.StatusUnauthorized, "invalid_api_key", "missing or invalid API key")
			return
		}
		defer a.store.TouchAPIKey(context.Background(), apiKey.ID)

		r.Body = http.MaxBytesReader(w, r.Body, a.cfg.Gateway.MaxBodyBytes)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeGatewayError(w, apiSchema, http.StatusRequestEntityTooLarge, "invalid_request_error", "request body is too large or unreadable")
			return
		}

		req, err := translate.ParseRequest(apiSchema, body)
		if err != nil {
			writeGatewayError(w, apiSchema, http.StatusBadRequest, "invalid_request_error", err.Error())
			return
		}
		if strings.TrimSpace(req.Model) == "" {
			writeGatewayError(w, apiSchema, http.StatusBadRequest, "invalid_request_error", "model is required")
			return
		}
		if len(apiKey.AllowedModels) > 0 && !slices.Contains(apiKey.AllowedModels, req.Model) {
			writeGatewayError(w, apiSchema, http.StatusForbidden, "model_not_allowed",
				fmt.Sprintf("API key is not allowed to use model %q", req.Model))
			return
		}

		routing, autoTarget, err := a.resolveRouting(r.Context(), req.Model, apiSchema)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeGatewayError(w, apiSchema, http.StatusNotFound, "model_not_found",
					fmt.Sprintf("no routing rule or provider model matched %q", req.Model))
				return
			}
			a.log.Error("resolve routing", "error", err)
			writeGatewayError(w, apiSchema, http.StatusInternalServerError, "gateway_error", "failed to resolve routing")
			return
		}
		// The gateway adds no deadline of its own: the provider's timeout_ms is the
		// single limit on an upstream call. A non-zero request_timeout would cut
		// long streams before the provider's own budget is spent.
		ctx := r.Context()
		cancel := context.CancelFunc(func() {})
		if a.cfg.Gateway.RequestTimeout > 0 {
			ctx, cancel = context.WithTimeout(ctx, a.cfg.Gateway.RequestTimeout)
		}
		defer cancel()

		state := &attemptState{}
		result := a.runner.Execute(ctx, routing, func(execCtx context.Context, target store.RoutingTarget) router.AttemptOutcome {
			if autoTarget != nil {
				return a.attemptResolved(execCtx, req, *autoTarget, state)
			}
			return a.attempt(execCtx, req, apiSchema, target, state)
		})

		logEntry := store.RequestLog{
			RequestID: requestID, APISchema: apiSchema, Model: req.Model,
			APIKeyName: apiKey.Name, RoutingName: routing.Name, Stream: req.Stream,
			AttemptCount: len(result.Attempts), FallbackUsed: result.FallbackUsed,
			ClientIP: clientIP(r),
		}
		status := 0
		if result.Err == nil {
			status = http.StatusOK
		}
		defer func() {
			elapsed := time.Since(start)
			logEntry.StatusCode = status
			if logEntry.StatusCode == 0 {
				logEntry.StatusCode = http.StatusBadGateway
			}
			logEntry.LatencyMS = int(elapsed.Milliseconds())
			if result.Err != nil {
				logEntry.Error = result.Err.Error()
			}
			if state.target.ProviderName != "" {
				logEntry.ProviderName = state.target.ProviderName
			}
			if state.target.UpstreamModel != "" {
				logEntry.UpstreamModel = state.target.UpstreamModel
			}
			usage := state.usage
			if result.Err == nil && req.Stream {
				usage = state.usage
			}
			logEntry.PromptTokens = usage.PromptTokens
			logEntry.CompletionTokens = usage.CompletionTokens
			logEntry.TotalTokens = usage.TotalTokens
			if logEntry.TotalTokens == 0 {
				logEntry.TotalTokens = usage.PromptTokens + usage.CompletionTokens
			}
			logEntry.Cost = calculateCost(state.target, usage)
			if err := a.store.InsertRequestLog(context.Background(), logEntry); err != nil {
				a.log.Error("insert request log", "error", err)
			}
		}()

		if result.Err != nil {
			status = result.StatusCode
			if status < 400 || status > 599 {
				if errors.Is(result.Err, context.DeadlineExceeded) {
					status = http.StatusGatewayTimeout
				} else if errors.Is(result.Err, router.ErrNoRoute) {
					status = http.StatusServiceUnavailable
				} else {
					status = http.StatusBadGateway
				}
			}
			writeGatewayError(w, apiSchema, status, "upstream_error", result.Err.Error())
			return
		}

		if req.Stream {
			status = a.streamResponse(w, r, apiSchema, req, state)
			return
		}
		downstream, err := translate.BuildResponse(apiSchema, state.parsed, req.Model)
		if err != nil {
			status = http.StatusBadGateway
			writeGatewayError(w, apiSchema, status, "gateway_error", err.Error())
			return
		}
		status = http.StatusOK
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(downstream)
	}
}

func splitRequestedModel(requested string) (provider, model string) {
	requested = strings.TrimSpace(requested)
	if i := strings.Index(requested, "/"); i >= 0 {
		return requested[:i], requested[i+1:]
	}
	return "", requested
}

func (a *App) resolveRouting(ctx context.Context, requestedModel, inboundAPISchema string) (store.Routing, *store.RuntimeTarget, error) {
	provider, model := splitRequestedModel(requestedModel)
	routings, err := a.store.ListRoutings(ctx)
	if err != nil {
		return store.Routing{}, nil, err
	}
	for _, routing := range routings {
		if !routing.Enabled {
			continue
		}
		ok, err := rules.Match(routing.Rules, provider, model, inboundAPISchema)
		if err != nil {
			a.log.Warn("routing rule evaluation failed", "routing", routing.Name, "error", err)
			continue
		}
		if ok {
			return routing, nil, nil
		}
	}
	if !a.store.AutoModelMatchEnabled(ctx) {
		return store.Routing{}, nil, store.ErrNotFound
	}
	match, err := a.store.MatchProviderModel(ctx, requestedModel)
	if err != nil {
		return store.Routing{}, nil, err
	}
	target, err := a.store.ResolveModelTarget(ctx, match.ProviderModelID, inboundAPISchema)
	if err != nil {
		return store.Routing{}, nil, err
	}
	a.log.Info("auto matched model", "requested", requestedModel, "matched", match.ID(),
		"provider", target.ProviderName)
	return autoMatchRouting(target), &target, nil
}

const autoMatchModelName = "auto-match"

func autoMatchRouting(target store.RuntimeTarget) store.Routing {
	return store.Routing{
		Name:    autoMatchModelName,
		Enabled: true,
		Targets: []store.RoutingTarget{{
			ID:            target.TargetID,
			Role:          store.RoleLB,
			ProviderID:    target.ProviderID,
			ProviderName:  target.ProviderName,
			UpstreamModel: target.UpstreamModel,
			Weight:        100,
			Enabled:       true,
		}},
	}
}

func (a *App) attempt(ctx context.Context, req translate.Request, inboundAPISchema string, target store.RoutingTarget, state *attemptState) router.AttemptOutcome {
	runtimeTarget, err := a.store.ResolveTarget(ctx, target.ID, inboundAPISchema)
	if err != nil {
		return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: fmt.Errorf("load target: %w", err)}
	}
	return a.attemptResolved(ctx, req, runtimeTarget, state)
}

func (a *App) attemptResolved(ctx context.Context, req translate.Request, runtimeTarget store.RuntimeTarget, state *attemptState) router.AttemptOutcome {
	*state = attemptState{target: runtimeTarget}
	body, err := translate.BuildUpstreamRequest(runtimeTarget.APISchema, req, runtimeTarget.UpstreamModel)
	if err != nil {
		return router.AttemptOutcome{Retryable: false, StatusCode: http.StatusBadGateway, Err: err}
	}
	resp, err := a.upstream.Do(ctx, runtimeTarget, body)
	if err != nil {
		if ctx.Err() != nil {
			// Distinguish a real timeout from the caller hanging up. Mapping
			// context.Canceled to 504 blamed the gateway/upstream for what was
			// in fact a closed client connection and sent debugging in circles.
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return router.AttemptOutcome{Retryable: false, StatusCode: http.StatusGatewayTimeout, Err: ctx.Err()}
			}
			return router.AttemptOutcome{Retryable: false, StatusCode: statusClientClosedRequest, Err: ctx.Err()}
		}
		return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		err := fmt.Errorf("provider %s returned %d: %s", runtimeTarget.ProviderName, resp.StatusCode, strings.TrimSpace(string(raw)))
		return router.AttemptOutcome{Retryable: isRetryableStatus(resp.StatusCode), StatusCode: resp.StatusCode, Err: err}
	}
	*state = attemptState{target: runtimeTarget}
	if !req.Stream {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if err != nil {
			return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: err}
		}
		parsed, err := translate.ParseResponse(runtimeTarget.APISchema, raw)
		if err != nil {
			return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: err}
		}
		state.parsed = parsed
		state.usage = parsed.Usage
		return router.AttemptOutcome{Success: true, StatusCode: http.StatusOK}
	}

	reader := sse.NewReader(resp.Body)
	first, err := reader.Next()
	if err != nil {
		resp.Body.Close()
		return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: fmt.Errorf("read upstream stream: %w", err)}
	}
	if isStreamError(first) {
		resp.Body.Close()
		return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway,
			Err: fmt.Errorf("upstream stream error: %s", truncate(string(first.Data), 300))}
	}
	state.reader = reader
	state.firstEvent = &first
	return router.AttemptOutcome{Success: true, StatusCode: http.StatusOK}
}

func (a *App) streamResponse(w http.ResponseWriter, r *http.Request, apiSchema string, req translate.Request, state *attemptState) int {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeGatewayError(w, apiSchema, http.StatusInternalServerError, "gateway_error", "streaming is not supported by the server")
		return http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	conv := translate.NewStreamConverter(state.target.APISchema, apiSchema, req.Model)
	writer := sse.NewWriter(w)
	status := http.StatusOK

	writeEvents := func(events []sse.Event) {
		for _, ev := range events {
			if err := writer.WriteEvent(ev.Event, ev.Data); err != nil {
				return
			}
		}
		flusher.Flush()
	}

	process := func(ev sse.Event) bool {
		events, err := conv.Feed(ev)
		if err != nil {
			a.log.Warn("stream conversion failed", "error", err, "request_id", r.Header.Get("X-Request-ID"))
			writeStreamError(writer, apiSchema, err.Error())
			flusher.Flush()
			status = http.StatusBadGateway
			return false
		}
		writeEvents(events)
		return true
	}

	if state.firstEvent != nil {
		if !process(*state.firstEvent) {
			state.usage = conv.Usage()
			return status
		}
	}
	for {
		ev, err := state.reader.Next()
		if err == io.EOF {
			process(sse.Event{Data: []byte("[DONE]")})
			break
		}
		if err != nil {
			a.log.Warn("read upstream stream", "error", err)
			writeStreamError(writer, apiSchema, err.Error())
			flusher.Flush()
			status = http.StatusBadGateway
			break
		}
		if !process(ev) {
			break
		}
	}
	state.usage = conv.Usage()
	return status
}

func writeStreamError(w *sse.Writer, apiSchema, msg string) {
	switch apiSchema {
	case translate.APIMessages:
		_ = w.WriteEvent("error", map[string]any{
			"type": "error", "error": map[string]any{"type": "api_error", "message": msg},
		})
	case translate.APIResponses:
		_ = w.WriteEvent("error", map[string]any{"type": "error", "message": msg, "code": "upstream_error"})
	case translate.APIInteractions:
		body := googleErrorBody(http.StatusInternalServerError, msg)
		body["event_type"] = "error"
		_ = w.WriteEvent("error", body)
	default:
		_ = w.WriteEvent("", map[string]any{
			"error": map[string]any{"message": msg, "type": "upstream_error", "code": "upstream_error"},
		})
	}
}

func isStreamError(ev sse.Event) bool {
	if ev.Event == "error" {
		return true
	}
	data := strings.TrimSpace(string(ev.Data))
	return strings.HasPrefix(data, `{"type":"error"`) || strings.HasPrefix(data, `{"error":`)
}

func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooManyRequests:
		return true
	}
	return status >= 500
}

func calculateCost(target store.RuntimeTarget, usage translate.Usage) float64 {
	if target.Cost.Currency == "" {
		return 0
	}
	price := effectiveCostTier(target.Cost, usage.PromptTokens)
	cached := min(usage.CacheReadTokens, usage.PromptTokens)
	cacheRead := float64(cached)
	cacheWrite := float64(min(usage.CacheWriteTokens, usage.PromptTokens-cached))
	freshInput := float64(usage.PromptTokens) - cacheRead - cacheWrite
	if freshInput < 0 {
		freshInput = 0
	}
	return (freshInput*price.Input +
		float64(usage.CompletionTokens)*price.Output +
		cacheRead*price.CacheRead +
		cacheWrite*price.CacheWrite) / 1e6
}

func effectiveCostTier(cost store.ModelCost, inputTokens int) store.CostTier {
	chosen := store.CostTier{
		Input: cost.Input, Output: cost.Output,
		CacheRead: cost.CacheRead, CacheWrite: cost.CacheWrite,
	}
	for _, tier := range cost.Tiers {
		if inputTokens > tier.InputTokensAbove {
			chosen = tier
		}
	}
	return chosen
}

func (a *App) authenticateAPIKey(r *http.Request) (store.APIKey, error) {
	key := inboundAPIKey(r)
	if key == "" {
		return store.APIKey{}, errors.New("missing API key")
	}
	return a.store.AuthenticateAPIKey(r.Context(), key)
}

func inboundAPIKey(r *http.Request) string {
	key := ""
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		key = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	if key == "" {
		key = strings.TrimSpace(r.Header.Get("x-api-key"))
	}
	if key == "" {
		key = strings.TrimSpace(r.Header.Get("x-goog-api-key"))
	}
	return key
}

func writeGatewayError(w http.ResponseWriter, apiSchema string, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if apiSchema == translate.APIMessages {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":  "error",
			"error": map[string]any{"type": code, "message": message},
		})
		return
	}
	if apiSchema == translate.APIInteractions {
		_ = json.NewEncoder(w).Encode(googleErrorBody(status, message))
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{"message": message, "type": code, "code": code},
	})
}

func googleErrorBody(status int, message string) map[string]any {
	return map[string]any{
		"error": map[string]any{
			"code":    status,
			"message": message,
			"status":  googleErrorStatus(status),
		},
	}
}

func googleErrorStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "INVALID_ARGUMENT"
	case http.StatusUnauthorized:
		return "UNAUTHENTICATED"
	case http.StatusForbidden:
		return "PERMISSION_DENIED"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusConflict:
		return "ABORTED"
	case http.StatusTooManyRequests:
		return "RESOURCE_EXHAUSTED"
	case http.StatusInternalServerError:
		return "INTERNAL"
	case http.StatusServiceUnavailable:
		return "UNAVAILABLE"
	case http.StatusGatewayTimeout:
		return "DEADLINE_EXCEEDED"
	default:
		return "UNKNOWN"
	}
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
