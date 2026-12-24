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

	"github.com/gitsang/aigw/internal/apischema"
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
	target         store.RuntimeTarget
	reader         *sse.Reader
	firstEvent     *sse.Event
	parsed         translate.Response
	usage          translate.Usage
	asrResp        translate.ASRResponse
	ttsResp        translate.TTSResponse
	ttsStream      io.ReadCloser
	ttsContentType string
	// ttftMS is the time from handler entry to the first streamed downstream
	// event of the attempt that won; 0 when the request did not stream.
	ttftMS   int
	ttftSeen bool
}

// inboundKind resolves the api_schema id to its translation kind.
func inboundKind(apiSchema string) apischema.Kind {
	return apischema.MustLookup(apiSchema).Kind
}

// requestBodyLimit picks the body size cap: audio payloads are binary and get
// the larger audio_max_body_bytes limit.
func requestBodyLimit(cfg config.GatewayConfig, kind apischema.Kind) int64 {
	if kind == apischema.KindLLM {
		return cfg.MaxBodyBytes
	}
	return cfg.AudioMaxBodyBytes
}

// audioResponseContentType picks the Content-Type for a speech response. The
// upstream header wins; when it is missing, the inbound response_format names
// the container, and audio/mpeg is the OpenAI default.
func audioResponseContentType(apiSchema, upstreamContentType, responseFormat string) string {
	resp, err := translate.ParseTTSResponse(apiSchema, nil, upstreamContentType, responseFormat)
	if err != nil {
		if ct := strings.TrimSpace(upstreamContentType); ct != "" {
			return ct
		}
		return "audio/mpeg"
	}
	return resp.ContentType
}

// isStreamingTTSResponse reports whether the speech body must be forwarded
// chunk by chunk instead of buffered: either the caller asked for a stream or
// the upstream response is chunked.
func isStreamingTTSResponse(streamRequested bool, transferEncoding []string) bool {
	if streamRequested {
		return true
	}
	for _, enc := range transferEncoding {
		if strings.EqualFold(enc, "chunked") {
			return true
		}
	}
	return false
}

func (a *App) Gateway(apiSchema string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := "req_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		w.Header().Set("X-Request-ID", requestID)
		kind := inboundKind(apiSchema)

		apiKey, err := a.authenticateAPIKey(r)
		if err != nil {
			writeGatewayError(w, apiSchema, http.StatusUnauthorized, "invalid_api_key", "missing or invalid API key")
			return
		}
		defer a.store.TouchAPIKey(context.Background(), apiKey.ID)

		r.Body = http.MaxBytesReader(w, r.Body, requestBodyLimit(a.cfg.Gateway, kind))
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeGatewayError(w, apiSchema, http.StatusRequestEntityTooLarge, "invalid_request_error", "request body is too large or unreadable")
			return
		}

		var (
			llmReq translate.Request
			asrReq translate.ASRRequest
			ttsReq translate.TTSRequest
			model  string
			stream bool
		)
		switch kind {
		case apischema.KindASR:
			asrReq, err = translate.ParseASRRequest(apiSchema, body, r.Header.Get("Content-Type"))
			if err != nil {
				writeGatewayError(w, apiSchema, http.StatusBadRequest, "invalid_request_error", err.Error())
				return
			}
			model = asrReq.Model
		case apischema.KindTTS:
			ttsReq, err = translate.ParseTTSRequest(apiSchema, body)
			if err != nil {
				writeGatewayError(w, apiSchema, http.StatusBadRequest, "invalid_request_error", err.Error())
				return
			}
			model = ttsReq.Model
			stream = ttsReq.Stream
		default:
			llmReq, err = translate.ParseRequest(apiSchema, body)
			if err != nil {
				writeGatewayError(w, apiSchema, http.StatusBadRequest, "invalid_request_error", err.Error())
				return
			}
			model = llmReq.Model
			stream = llmReq.Stream
		}
		if strings.TrimSpace(model) == "" {
			writeGatewayError(w, apiSchema, http.StatusBadRequest, "invalid_request_error", "model is required")
			return
		}
		if len(apiKey.AllowedModels) > 0 && !slices.Contains(apiKey.AllowedModels, model) {
			writeGatewayError(w, apiSchema, http.StatusForbidden, "model_not_allowed",
				fmt.Sprintf("API key is not allowed to use model %q", model))
			return
		}

		routing, autoTarget, err := a.resolveRouting(r.Context(), model, apiSchema)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeGatewayError(w, apiSchema, http.StatusNotFound, "model_not_found",
					fmt.Sprintf("no routing rule or provider model matched %q", model))
				return
			}
			a.log.Error("resolve routing", "request_id", requestID, "api_schema", apiSchema, "model", model, "error", err)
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
			switch kind {
			case apischema.KindASR:
				if autoTarget != nil {
					return a.attemptASRResolved(execCtx, asrReq, *autoTarget, state)
				}
				return a.attemptASR(execCtx, asrReq, apiSchema, target, state)
			case apischema.KindTTS:
				if autoTarget != nil {
					return a.attemptTTSResolved(execCtx, ttsReq, *autoTarget, state)
				}
				return a.attemptTTS(execCtx, ttsReq, apiSchema, target, state)
			default:
				if autoTarget != nil {
					return a.attemptResolved(execCtx, llmReq, *autoTarget, state)
				}
				return a.attempt(execCtx, llmReq, apiSchema, target, state)
			}
		})
		if state.ttsStream != nil {
			defer state.ttsStream.Close()
		}

		logEntry := store.RequestLog{
			RequestID: requestID, APISchema: apiSchema, Model: model,
			APIKeyName: apiKey.Name, APIKeyID: apiKey.ID,
			RoutingName: routing.Name, RoutingID: routing.ID,
			Stream: stream, AttemptCount: len(result.Attempts),
			FallbackUsed: result.FallbackUsed, ClientIP: clientIP(r),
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
			if state.target.ProviderID != "" {
				logEntry.ProviderID = state.target.ProviderID
			}
			if state.target.UpstreamModel != "" {
				logEntry.UpstreamModel = state.target.UpstreamModel
			}
			logEntry.TTFTMS = state.ttftMS
			usage := state.usage
			logEntry.PromptTokens = usage.PromptTokens
			logEntry.CompletionTokens = usage.CompletionTokens
			logEntry.CacheReadTokens = usage.CacheReadTokens
			logEntry.TotalTokens = usage.TotalTokens
			if logEntry.TotalTokens == 0 {
				logEntry.TotalTokens = usage.PromptTokens + usage.CompletionTokens
			}
			logEntry.AudioSeconds = usage.AudioSeconds
			logEntry.AudioCharacters = usage.Characters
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
			a.log.Warn("gateway request failed",
				"request_id", requestID,
				"api_schema", apiSchema,
				"model", model,
				"routing", routing.Name,
				"stream", stream,
				"status", status,
				"error", result.Err.Error(),
				"attempt_count", len(result.Attempts),
				"fallback_used", result.FallbackUsed,
				"attempts", attemptLogs(result.Attempts),
			)
			writeGatewayError(w, apiSchema, status, "upstream_error", result.Err.Error())
			return
		}

		switch kind {
		case apischema.KindASR:
			status = a.writeASRResponse(w, apiSchema, asrReq, state)
			return
		case apischema.KindTTS:
			status = a.writeTTSResponse(w, apiSchema, ttsReq, state)
			return
		}

		if stream {
			status = a.streamResponse(w, r, apiSchema, llmReq, state, start)
			return
		}
		downstream, err := translate.BuildResponse(apiSchema, state.parsed, llmReq.Model)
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

func (a *App) writeASRResponse(w http.ResponseWriter, apiSchema string, req translate.ASRRequest, state *attemptState) int {
	downstream, contentType, err := translate.BuildASRResponse(apiSchema, state.asrResp, req.ResponseFormat)
	if err != nil {
		writeGatewayError(w, apiSchema, http.StatusBadGateway, "gateway_error", err.Error())
		return http.StatusBadGateway
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(downstream)
	return http.StatusOK
}

func (a *App) writeTTSResponse(w http.ResponseWriter, apiSchema string, req translate.TTSRequest, state *attemptState) int {
	if state.ttsStream != nil {
		contentType := audioResponseContentType(apiSchema, state.ttsContentType, req.ResponseFormat)
		return a.streamTTSResponse(w, state.ttsStream, contentType)
	}
	body, contentType, err := translate.BuildTTSResponse(apiSchema, state.ttsResp)
	if err != nil {
		writeGatewayError(w, apiSchema, http.StatusBadGateway, "gateway_error", err.Error())
		return http.StatusBadGateway
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return http.StatusOK
}

// streamTTSResponse forwards audio chunks as they arrive and flushes after
// every write so the caller hears the first bytes without waiting for EOF.
func (a *App) streamTTSResponse(w http.ResponseWriter, body io.Reader, contentType string) int {
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if flusher != nil {
		flusher.Flush()
	}
	buf := make([]byte, 32*1024)
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				return statusClientClosedRequest
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return http.StatusOK
			}
			a.log.Warn("read upstream audio stream", "error", readErr)
			return http.StatusBadGateway
		}
	}
}

// attemptLogs renders each routing attempt as a log-friendly value so a failed
// request shows which providers were tried, with what status and why.
func attemptLogs(attempts []router.AttemptLog) []map[string]any {
	out := make([]map[string]any, 0, len(attempts))
	for _, a := range attempts {
		entry := map[string]any{
			"attempt":    a.Attempt,
			"target_id":  a.Target.ID,
			"provider":   a.Target.ProviderName,
			"model":      a.Target.UpstreamModel,
			"fallback":   a.Fallback,
			"status":     a.StatusCode,
			"latency_ms": a.Latency.Milliseconds(),
		}
		if a.Error != "" {
			entry["error"] = a.Error
		}
		out = append(out, entry)
	}
	return out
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

// sendUpstream posts body to the target and maps transport failures and
// non-2xx statuses to attempt outcomes. A nil response means the attempt
// failed and the returned outcome is ready for the router.
func (a *App) sendUpstream(ctx context.Context, runtimeTarget store.RuntimeTarget, body []byte, contentType string) (*http.Response, router.AttemptOutcome) {
	resp, err := a.upstream.DoWithContentType(ctx, runtimeTarget, body, contentType)
	if err != nil {
		if ctx.Err() != nil {
			// Distinguish a real timeout from the caller hanging up. Mapping
			// context.Canceled to 504 blamed the gateway/upstream for what was
			// in fact a closed client connection and sent debugging in circles.
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, router.AttemptOutcome{Retryable: false, StatusCode: http.StatusGatewayTimeout, Err: ctx.Err()}
			}
			return nil, router.AttemptOutcome{Retryable: false, StatusCode: statusClientClosedRequest, Err: ctx.Err()}
		}
		return nil, router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		err := fmt.Errorf("provider %s returned %d: %s", runtimeTarget.ProviderName, resp.StatusCode, strings.TrimSpace(string(raw)))
		return nil, router.AttemptOutcome{Retryable: isRetryableStatus(resp.StatusCode), StatusCode: resp.StatusCode, Err: err}
	}
	return resp, router.AttemptOutcome{}
}

func (a *App) resolveAttemptTarget(ctx context.Context, target store.RoutingTarget, inboundAPISchema string) (store.RuntimeTarget, *router.AttemptOutcome) {
	runtimeTarget, err := a.store.ResolveTarget(ctx, target.ID, inboundAPISchema)
	if err != nil {
		outcome := router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: fmt.Errorf("load target: %w", err)}
		return store.RuntimeTarget{}, &outcome
	}
	return runtimeTarget, nil
}

func (a *App) attempt(ctx context.Context, req translate.Request, inboundAPISchema string, target store.RoutingTarget, state *attemptState) router.AttemptOutcome {
	runtimeTarget, fail := a.resolveAttemptTarget(ctx, target, inboundAPISchema)
	if fail != nil {
		return *fail
	}
	return a.attemptResolved(ctx, req, runtimeTarget, state)
}

func (a *App) attemptASR(ctx context.Context, req translate.ASRRequest, inboundAPISchema string, target store.RoutingTarget, state *attemptState) router.AttemptOutcome {
	runtimeTarget, fail := a.resolveAttemptTarget(ctx, target, inboundAPISchema)
	if fail != nil {
		return *fail
	}
	return a.attemptASRResolved(ctx, req, runtimeTarget, state)
}

func (a *App) attemptTTS(ctx context.Context, req translate.TTSRequest, inboundAPISchema string, target store.RoutingTarget, state *attemptState) router.AttemptOutcome {
	runtimeTarget, fail := a.resolveAttemptTarget(ctx, target, inboundAPISchema)
	if fail != nil {
		return *fail
	}
	return a.attemptTTSResolved(ctx, req, runtimeTarget, state)
}

func (a *App) attemptASRResolved(ctx context.Context, req translate.ASRRequest, runtimeTarget store.RuntimeTarget, state *attemptState) router.AttemptOutcome {
	*state = attemptState{target: runtimeTarget}
	body, contentType, err := translate.BuildASRRequest(runtimeTarget.APISchema, req, runtimeTarget.UpstreamModel)
	if err != nil {
		return router.AttemptOutcome{Retryable: false, StatusCode: http.StatusBadGateway, Err: err}
	}
	resp, fail := a.sendUpstream(ctx, runtimeTarget, body, contentType)
	if resp == nil {
		return fail
	}
	upstreamContentType := resp.Header.Get("Content-Type")
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	resp.Body.Close()
	if err != nil {
		return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: err}
	}
	parsed, err := translate.ParseASRResponse(runtimeTarget.APISchema, raw, upstreamContentType)
	if err != nil {
		return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: err}
	}
	fillASRDurationFromAudio(&parsed, req)
	state.asrResp = parsed
	state.usage = parsed.Usage
	return router.AttemptOutcome{Success: true, StatusCode: http.StatusOK}
}

func (a *App) attemptTTSResolved(ctx context.Context, req translate.TTSRequest, runtimeTarget store.RuntimeTarget, state *attemptState) router.AttemptOutcome {
	*state = attemptState{target: runtimeTarget}
	body, contentType, err := translate.BuildTTSRequest(runtimeTarget.APISchema, req, runtimeTarget.UpstreamModel)
	if err != nil {
		return router.AttemptOutcome{Retryable: false, StatusCode: http.StatusBadGateway, Err: err}
	}
	resp, fail := a.sendUpstream(ctx, runtimeTarget, body, contentType)
	if resp == nil {
		return fail
	}
	upstreamContentType := resp.Header.Get("Content-Type")
	if isStreamingTTSResponse(req.Stream, resp.TransferEncoding) {
		state.ttsStream = resp.Body
		state.ttsContentType = upstreamContentType
		state.usage = req.Usage()
		return router.AttemptOutcome{Success: true, StatusCode: http.StatusOK}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	resp.Body.Close()
	if err != nil {
		return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: err}
	}
	parsed, err := translate.ParseTTSResponse(runtimeTarget.APISchema, raw, upstreamContentType, req.ResponseFormat)
	if err != nil {
		return router.AttemptOutcome{Retryable: true, StatusCode: http.StatusBadGateway, Err: err}
	}
	state.ttsResp = parsed
	state.usage = req.Usage()
	return router.AttemptOutcome{Success: true, StatusCode: http.StatusOK}
}

func (a *App) attemptResolved(ctx context.Context, req translate.Request, runtimeTarget store.RuntimeTarget, state *attemptState) router.AttemptOutcome {
	*state = attemptState{target: runtimeTarget}
	body, err := translate.BuildUpstreamRequest(runtimeTarget.APISchema, req, runtimeTarget.UpstreamModel)
	if err != nil {
		return router.AttemptOutcome{Retryable: false, StatusCode: http.StatusBadGateway, Err: err}
	}
	resp, fail := a.sendUpstream(ctx, runtimeTarget, body, "application/json")
	if resp == nil {
		return fail
	}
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

func (a *App) streamResponse(w http.ResponseWriter, r *http.Request, apiSchema string, req translate.Request, state *attemptState, start time.Time) int {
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
		if len(events) > 0 && !state.ttftSeen {
			// First downstream event of this stream: that is the caller's
			// time to first token.
			state.ttftSeen = true
			state.ttftMS = int(time.Since(start).Milliseconds())
		}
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
			a.log.Warn("stream conversion failed", "error", err, "request_id", r.Header.Get("X-Request-ID"), "api_schema", apiSchema, "model", req.Model, "provider", state.target.ProviderName, "upstream_model", state.target.UpstreamModel)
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
			a.log.Warn("read upstream stream", "error", err, "request_id", r.Header.Get("X-Request-ID"), "api_schema", apiSchema, "model", req.Model, "provider", state.target.ProviderName, "upstream_model", state.target.UpstreamModel)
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
	case apischema.Messages:
		_ = w.WriteEvent("error", map[string]any{
			"type": "error", "error": map[string]any{"type": "api_error", "message": msg},
		})
	case apischema.Responses:
		_ = w.WriteEvent("error", map[string]any{"type": "error", "message": msg, "code": "upstream_error"})
	case apischema.Interactions:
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
	// Token prices are per 1M tokens; audio prices are per second or per
	// character and are charged as-is.
	return (freshInput*price.Input+
		float64(usage.CompletionTokens)*price.Output+
		cacheRead*price.CacheRead+
		cacheWrite*price.CacheWrite)/1e6 +
		usage.AudioSeconds*target.Cost.InputCostPerSecond +
		float64(usage.Characters)*target.Cost.InputCostPerCharacter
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
	if apiSchema == apischema.Messages {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":  "error",
			"error": map[string]any{"type": code, "message": message},
		})
		return
	}
	if apiSchema == apischema.Interactions {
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
