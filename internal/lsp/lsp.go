package lsp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

type Handler struct {
	binary     string
	adminToken string
	log        *slog.Logger
	upgrader   websocket.Upgrader

	mu       sync.Mutex
	sessions int
}

const maxSessions = 4

func New(binary, adminToken string, log *slog.Logger) *Handler {
	return &Handler{
		binary:     binary,
		adminToken: adminToken,
		log:        log,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.authorized(r) {
		http.Error(w, "invalid admin token", http.StatusUnauthorized)
		return
	}
	if _, err := exec.LookPath(h.binary); err != nil {
		http.Error(w, "CEL language server is not installed", http.StatusServiceUnavailable)
		return
	}
	h.mu.Lock()
	full := h.sessions >= maxSessions
	if !full {
		h.sessions++
	}
	h.mu.Unlock()
	if full {
		http.Error(w, "too many editor sessions", http.StatusServiceUnavailable)
		return
	}
	defer func() {
		h.mu.Lock()
		h.sessions--
		h.mu.Unlock()
	}()

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	workspace, err := os.MkdirTemp("", "aigw-cel-")
	if err != nil {
		h.log.Error("lsp workspace", "error", err)
		return
	}
	defer os.RemoveAll(workspace)
	if err := os.WriteFile(filepath.Join(workspace, "cel.yaml"), []byte(environmentFor(r.URL.Query().Get("env"))), 0o600); err != nil {
		h.log.Error("lsp environment", "error", err)
		return
	}
	// Also expose the active environment under a per-env name so the editor's
	// language client can pass {"config": "cel-<env>.yaml"} in
	// initializationOptions and get the same variables for hover/completion.
	if envName := r.URL.Query().Get("env"); envName != "" {
		if content, ok := environments[envName]; ok {
			if err := os.WriteFile(filepath.Join(workspace, "cel-"+envName+".yaml"), []byte(content), 0o600); err != nil {
				h.log.Error("lsp environment", "error", err)
				return
			}
		}
	}

	cmd := exec.CommandContext(ctx, h.binary, "serve",
		"--config="+filepath.Join(workspace, "cel.yaml"))
	cmd.Dir = workspace
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		h.log.Error("start CEL language server", "error", err)
		return
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()

	var writeMu sync.Mutex
	writeFrame := func(payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteMessage(websocket.TextMessage, payload)
	}

	go func() {
		defer cancel()
		header := make([]byte, 0, 128)
		buf := make([]byte, 1)
		for {
			header = header[:0]
			for {
				if _, err := io.ReadFull(stdout, buf); err != nil {
					return
				}
				header = append(header, buf[0])
				if len(header) >= 4 && string(header[len(header)-4:]) == "\r\n\r\n" {
					break
				}
				if len(header) > 1024 {
					return
				}
			}
			length := -1
			for _, line := range strings.Split(string(header), "\r\n") {
				if v, ok := strings.CutPrefix(line, "Content-Length:"); ok {
					fmt.Sscanf(strings.TrimSpace(v), "%d", &length)
				}
			}
			if length <= 0 || length > 8<<20 {
				return
			}
			payload := make([]byte, length)
			if _, err := io.ReadFull(stdout, payload); err != nil {
				return
			}
			if err := writeFrame(payload); err != nil {
				return
			}
		}
	}()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	conn.SetReadLimit(8 << 20)
	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if !json.Valid(payload) {
			continue
		}
		frame := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(payload), payload)
		if _, err := io.WriteString(stdin, frame); err != nil {
			return
		}
	}
}

func (h *Handler) authorized(r *http.Request) bool {
	if h.adminToken == "" {
		return false
	}
	provided := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if provided == "" {
		provided = strings.TrimSpace(r.Header.Get("X-Admin-Token"))
	}
	if provided == "" {
		provided = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(h.adminToken)) == 1
}

const celEnvironment = `name: aigw-routing
variables:
  - name: provider
    type: string
    description: Provider prefix of the requested model (before the first "/").
  - name: model
    type: string
    description: Model id (after the first "/", or the whole string).
  - name: api_schema
    type: string
    description: Inbound api_schema (chat.completions, responses, messages, interactions, audio.transcriptions, audio.speech).
`

// logsEnvironment declares the request_logs fields understood by
// internal/logfilter for the Request logs search editor (?env=logs).
const logsEnvironment = `name: aigw-logs
variables:
  - name: model
    type: string
    description: Requested model id.
  - name: upstream_model
    type: string
    description: Model id sent upstream (empty when unchanged).
  - name: provider
    type: string
    description: Provider name.
  - name: routing
    type: string
    description: Routing name.
  - name: api_key
    type: string
    description: API key name.
  - name: api_key_id
    type: string
    description: API key id (empty when the row predates the id columns).
  - name: routing_id
    type: string
    description: Routing id (empty when the row predates the id columns or was auto-matched without a routing).
  - name: provider_id
    type: string
    description: Provider id (empty when the row predates the id columns).
  - name: api_schema
    type: string
    description: Inbound api_schema (chat.completions, responses, messages, interactions, audio.transcriptions, audio.speech).
  - name: request_id
    type: string
    description: Gateway request id.
  - name: client_ip
    type: string
    description: Caller IP address.
  - name: error
    type: string
    description: Error message (empty on success).
  - name: status
    type: int
    description: HTTP status code returned to the caller.
  - name: stream
    type: bool
    description: Whether the request streamed the response.
  - name: fallback
    type: bool
    description: Whether a fallback target was used.
  - name: latency_ms
    type: int
    description: End-to-end latency in milliseconds.
  - name: ttft_ms
    type: int
    description: Time to first streamed token in milliseconds (0 when not streamed).
  - name: prompt_tokens
    type: int
    description: Input tokens.
  - name: completion_tokens
    type: int
    description: Output tokens.
  - name: cache_read_tokens
    type: int
    description: Prompt tokens served from the upstream prompt cache.
  - name: total_tokens
    type: int
    description: Total tokens.
  - name: attempt_count
    type: int
    description: Number of upstream attempts.
  - name: audio_seconds
    type: double
    description: Audio duration in seconds (ASR speech recognition).
  - name: audio_characters
    type: int
    description: Input characters billed for speech synthesis (TTS).
  - name: cost
    type: double
    description: Estimated request cost.
  - name: time
    type: timestamp
    description: Log time; compare with timestamp("2026-01-02T15:04:05Z").
`

// environments maps the ?env= query parameter to the cel.yaml written into the
// language server workspace. Unknown or missing values fall back to routing so
// existing editors keep working unchanged.
var environments = map[string]string{
	"":        celEnvironment,
	"routing": celEnvironment,
	"logs":    logsEnvironment,
}

func environmentFor(name string) string {
	if env, ok := environments[name]; ok {
		return env
	}
	return celEnvironment
}
