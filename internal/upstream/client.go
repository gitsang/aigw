package upstream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gitsang/aigw/internal/apischema"
	"github.com/gitsang/aigw/internal/store"
)

type Client struct {
	direct *http.Client

	mu       sync.Mutex
	proxied  map[string]*http.Client
	lastUsed map[string]time.Time
}

func NewClient() *Client {
	return &Client{
		direct:   &http.Client{Transport: newTransport(nil)},
		proxied:  make(map[string]*http.Client),
		lastUsed: make(map[string]time.Time),
	}
}

func newTransport(proxy func(*http.Request) (*url.URL, error)) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 200
	transport.MaxIdleConnsPerHost = 50
	transport.IdleConnTimeout = 90 * time.Second
	// No response-header timeout: the only limit on an upstream call is the
	// provider's own timeout_ms, applied as the request context in doOnce.
	// A fixed value here would cut long first-token waits (reasoning models,
	// slow proxies) even when the provider is configured to allow them.
	transport.ResponseHeaderTimeout = 0
	if proxy != nil {
		transport.Proxy = proxy
	}
	return transport
}

func (c *Client) clientFor(proxy store.ProxySettings) (*http.Client, error) {
	if !proxy.Enabled() {
		return c.direct, nil
	}
	key := fmt.Sprintf("%s|%s|%s|%s", proxy.Type, proxy.URL, proxy.Username, proxy.Password)
	c.mu.Lock()
	defer c.mu.Unlock()
	if client, ok := c.proxied[key]; ok {
		c.lastUsed[key] = time.Now()
		return client, nil
	}
	proxyURL, err := ProxyURL(proxy)
	if err != nil {
		return nil, err
	}
	transport := newTransport(http.ProxyURL(proxyURL))
	client := &http.Client{Transport: transport}
	c.proxied[key] = client
	c.lastUsed[key] = time.Now()
	return client, nil
}

func ProxyURL(proxy store.ProxySettings) (*url.URL, error) {
	raw := strings.TrimSpace(proxy.URL)
	if raw == "" {
		return nil, errors.New("proxy url is empty")
	}
	if !strings.Contains(raw, "://") {
		scheme := "http"
		if proxy.Type == store.ProxySOCKS5 {
			scheme = "socks5"
		}
		raw = scheme + "://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy url: %w", err)
	}
	switch proxy.Type {
	case store.ProxySOCKS5:
		if parsed.Scheme != "socks5" && parsed.Scheme != "socks5h" {
			return nil, fmt.Errorf("socks5 proxy must use a socks5:// url, got %q", parsed.Scheme)
		}
	case store.ProxyHTTP:
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return nil, fmt.Errorf("http proxy must use an http(s):// url, got %q", parsed.Scheme)
		}
	default:
		return nil, fmt.Errorf("unsupported proxy type %q", proxy.Type)
	}
	if parsed.Host == "" {
		return nil, errors.New("proxy url is missing a host")
	}
	if proxy.Username != "" {
		parsed.User = url.UserPassword(proxy.Username, proxy.Password)
	}
	return parsed, nil
}

// DoWithContentType sends body with an explicit request Content-Type. Audio
// transcriptions send multipart/form-data, which needs the boundary the caller
// generated.
func (c *Client) DoWithContentType(ctx context.Context, target store.RuntimeTarget, body []byte, contentType string) (*http.Response, error) {
	policy := target.Retry
	attempts := 1
	if policy.Enabled() {
		attempts = policy.Count + 1
	}
	var lastErr error
	for attempt := 1; ; attempt++ {
		resp, retryable, err := c.doOnce(ctx, target, body, contentType)
		last := attempt >= attempts
		if err != nil {
			lastErr = err
			if !retryable || last {
				return nil, err
			}
		} else {
			if !retryable || last {
				return resp, nil
			}
			drainAndClose(resp)
		}
		if last {
			return nil, lastErr
		}
		delay := policy.Delay(attempt)
		if delay <= 0 {
			continue
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func drainAndClose(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	_ = resp.Body.Close()
}

func (c *Client) doOnce(ctx context.Context, target store.RuntimeTarget, body []byte, contentType string) (*http.Response, bool, error) {
	client, err := c.clientFor(target.Proxy)
	if err != nil {
		return nil, false, err
	}
	endpoint, err := BuildURL(target.BaseURL, target.Endpoint)
	if err != nil {
		return nil, false, err
	}
	timeout := time.Duration(target.TimeoutMS) * time.Millisecond
	// The provider's timeout_ms is the single limit on an upstream call. A
	// provider row always carries a positive value (the store normalizes 0 to
	// 120000); if it somehow arrives as 0, do not invent a deadline here.
	reqCtx := ctx
	cancel := context.CancelFunc(func() {})
	if timeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, timeout)
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		cancel()
		return nil, false, err
	}
	if contentType == "" {
		contentType = "application/json"
	}
	req.Header.Set("Content-Type", contentType)
	if contentType == "application/json" {
		req.Header.Set("Accept", "application/json")
	} else {
		req.Header.Set("Accept", "*/*")
	}
	ApplyAuth(req.Header, target)
	for k, v := range target.Headers {
		if isSafeHeader(k) {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		// Read reqCtx.Err() before cancel(): calling cancel() first flips a
		// non-expired context to context.Canceled and hides the real transport
		// error (connection reset, TLS failure, EOF, ...).
		ctxErr := reqCtx.Err()
		cancel()
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return nil, false, fmt.Errorf("upstream timeout after %s: %w", timeout, ctxErr)
		}
		if ctxErr != nil {
			return nil, false, ctxErr
		}
		return nil, isRetryableNetworkError(err), err
	}
	resp.Body = &cancelReadCloser{ReadCloser: resp.Body, cancel: cancel}
	retryable := resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
	return resp, retryable, nil
}

func isRetryableNetworkError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return !errors.Is(err, context.Canceled)
}

type cancelReadCloser struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelReadCloser) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}

func BuildURL(baseURL, upstreamPath string) (string, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return "", fmt.Errorf("provider base_url is empty")
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("invalid provider base_url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("provider base_url must use http or https")
	}
	if upstreamPath == "" {
		upstreamPath = "/v1/chat/completions"
	}
	if !strings.HasPrefix(upstreamPath, "/") {
		upstreamPath = "/" + upstreamPath
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + upstreamPath
	u.RawQuery = ""
	return u.String(), nil
}

func ApplyAuth(h http.Header, target store.RuntimeTarget) {
	switch target.AuthType {
	case "x-api-key":
		if target.APIKey != "" {
			h.Set("x-api-key", target.APIKey)
		}
	case "x-goog-api-key":
		if target.APIKey != "" {
			h.Set("x-goog-api-key", target.APIKey)
		}
	case "none":
	default:
		if target.APIKey != "" {
			h.Set("Authorization", "Bearer "+target.APIKey)
		}
	}
	if target.APISchema == apischema.Messages && h.Get("anthropic-version") == "" {
		h.Set("anthropic-version", "2023-06-01")
	}
}

func isSafeHeader(k string) bool {
	switch strings.ToLower(k) {
	case "host", "content-length", "authorization", "x-api-key", "x-goog-api-key", "connection", "transfer-encoding":
		return false
	}
	return true
}
