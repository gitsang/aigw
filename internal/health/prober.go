package health

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gitsang/aigw/internal/store"
	"github.com/gitsang/aigw/internal/upstream"
)

type Prober struct {
	store       *store.Store
	client      *http.Client
	mu          sync.Mutex
	proxied     map[string]*http.Client
	interval    time.Duration
	timeout     time.Duration
	concurrency int
	logf        func(format string, args ...any)
}

func New(store *store.Store, interval, timeout time.Duration, concurrency int, logf func(string, ...any)) *Prober {
	if interval <= 0 {
		interval = time.Minute
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if concurrency <= 0 {
		concurrency = 8
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Prober{
		store: store,
		client: &http.Client{Transport: &http.Transport{
			MaxIdleConns: 100, MaxIdleConnsPerHost: 20, IdleConnTimeout: 60 * time.Second,
		}},
		proxied:  make(map[string]*http.Client),
		interval: interval, timeout: timeout, concurrency: concurrency, logf: logf,
	}
}

func (p *Prober) Run(ctx context.Context) {
	p.CheckOnce(ctx)
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.CheckOnce(ctx)
		}
	}
}

type probeResult struct {
	targetID   string
	healthy    bool
	latencyMS  int
	statusCode int
	errText    string
}

func (p *Prober) CheckOnce(ctx context.Context) {
	targets, err := p.store.ListHealthProbeTargets(ctx)
	if err != nil {
		p.logf("health: list targets: %v", err)
		return
	}
	p.probeAll(ctx, targets)
}

func (p *Prober) probeAll(ctx context.Context, targets []store.HealthProbeTarget) {
	sem := make(chan struct{}, p.concurrency)
	var wg sync.WaitGroup
	results := make(chan probeResult, len(targets))
	for _, target := range targets {
		target := target
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			results <- p.probe(ctx, target)
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	for result := range results {
		if err := p.store.UpdateTargetHealth(ctx, result.targetID, result.healthy, result.latencyMS, result.statusCode, result.errText); err != nil {
			p.logf("health: update %s: %v", result.targetID, err)
			continue
		}
		if !result.healthy {
			p.logf("health: target %s unhealthy: status=%d error=%s", result.targetID, result.statusCode, result.errText)
		}
	}
}

func (p *Prober) probe(ctx context.Context, t store.HealthProbeTarget) probeResult {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	result := probeResult{targetID: t.TargetID}
	start := time.Now()

	endpoint, err := upstream.BuildURL(t.BaseURL, t.Endpoint)
	if err != nil {
		result.errText = err.Error()
		result.latencyMS = int(time.Since(start).Milliseconds())
		return result
	}
	payload, _ := json.Marshal(probeBody(t))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		result.errText = err.Error()
		result.latencyMS = int(time.Since(start).Milliseconds())
		return result
	}
	req.Header.Set("Content-Type", "application/json")
	upstream.ApplyAuth(req.Header, store.RuntimeTarget{
		AuthType: t.AuthType, APIKey: t.APIKey, APIType: t.APIType,
	})
	for k, v := range t.Headers {
		req.Header.Set(k, v)
	}
	client := p.client
	if t.Proxy.Enabled() {
		proxied, err := p.proxiedClient(t.Proxy)
		if err != nil {
			result.errText = err.Error()
			return result
		}
		client = proxied
	}
	resp, err := client.Do(req)
	result.latencyMS = int(time.Since(start).Milliseconds())
	if err != nil {
		result.errText = err.Error()
		return result
	}
	defer resp.Body.Close()
	result.statusCode = resp.StatusCode
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		result.errText = fmt.Sprintf("health check status %d: %s", resp.StatusCode, truncate(string(raw), 300))
		return result
	}
	if looksLikeError(raw) {
		result.errText = "health check response contains error: " + truncate(string(raw), 300)
		return result
	}
	result.healthy = true
	return result
}

func probeBody(t store.HealthProbeTarget) map[string]any {
	switch t.APIType {
	case store.APIResponses:
		return map[string]any{
			"model": t.UpstreamModel, "input": "ping", "max_output_tokens": 1, "stream": false,
		}
	case store.APIMessages:
		return map[string]any{
			"model": t.UpstreamModel, "max_tokens": 1, "stream": false,
			"messages": []map[string]any{{"role": "user", "content": "ping"}},
		}
	case store.APIInteractions:
		return map[string]any{
			"model":             t.UpstreamModel,
			"input":             "ping",
			"generation_config": map[string]any{"max_output_tokens": 1},
			"stream":            false,
		}
	default:
		return map[string]any{
			"model": t.UpstreamModel, "max_tokens": 1, "stream": false,
			"messages": []map[string]any{{"role": "user", "content": "ping"}},
		}
	}
}

// looksLikeError reports whether a 2xx probe body actually carries an error.
// OpenAI's Responses API (and Chat Completions) include an "error" field with
// a null value on success, so the field being present says nothing: only a
// non-null value is an error. A failed Responses object sets status instead.
func looksLikeError(raw []byte) bool {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}
	if e, ok := m["error"]; ok && e != nil {
		return true
	}
	if status, ok := m["status"].(string); ok {
		switch status {
		case "failed", "invalid", "cancelled":
			return true
		}
	}
	if success, ok := m["success"].(bool); ok && !success {
		return true
	}
	return false
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func (p *Prober) proxiedClient(proxy store.ProxySettings) (*http.Client, error) {
	key := proxy.Type + "|" + proxy.URL + "|" + proxy.Username + "|" + proxy.Password
	p.mu.Lock()
	defer p.mu.Unlock()
	if client, ok := p.proxied[key]; ok {
		return client, nil
	}
	proxyURL, err := upstream.ProxyURL(proxy)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{
		Proxy:               http.ProxyURL(proxyURL),
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     60 * time.Second,
	}
	client := &http.Client{Transport: transport}
	p.proxied[key] = client
	return client, nil
}
