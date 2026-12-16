package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitsang/aigw/internal/apischema"
	"github.com/go-chi/chi/v5"
)

func TestListAPISchemas(t *testing.T) {
	r := chi.NewRouter()
	h := &Handler{token: "secret"}
	h.Routes(r)

	req := httptest.NewRequest(http.MethodGet, "/api/admin/api-schemas", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var specs []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &specs); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(specs) != len(apischema.All()) {
		t.Fatalf("len(specs) = %d, want %d", len(specs), len(apischema.All()))
	}
	for _, key := range []string{
		"id", "label", "kind", "default_endpoint", "default_enabled", "billing_unit",
	} {
		if _, ok := specs[0][key]; !ok {
			t.Errorf("spec %v is missing key %q", specs[0], key)
		}
	}
	if specs[0]["id"] != apischema.ChatCompletions {
		t.Errorf("specs[0][id] = %v, want %q", specs[0]["id"], apischema.ChatCompletions)
	}
}

func TestParseTimeWindow(t *testing.T) {
	from := "2026-01-02T03:04:05Z"
	to := "2026-01-02T12:05:06+08:00"

	window, msg := parseTimeWindow(from, to)
	if msg != "" {
		t.Fatalf("unexpected error: %s", msg)
	}
	if window.From.IsZero() || window.From.UTC().Format(time.RFC3339) != from {
		t.Fatalf("unexpected from: %v", window.From)
	}
	if window.To == nil || window.To.UTC().Format(time.RFC3339) != "2026-01-02T04:05:06Z" {
		t.Fatalf("unexpected to: %v", window.To)
	}

	window, msg = parseTimeWindow("", "")
	if msg != "" || !window.From.IsZero() || window.To != nil {
		t.Fatalf("empty bounds should be allowed, got window=%+v msg=%q", window, msg)
	}

	if _, msg = parseTimeWindow("not-a-time", ""); msg == "" {
		t.Fatal("expected error for bad from")
	}
	if _, msg = parseTimeWindow("", "2026-01-02"); msg == "" {
		t.Fatal("expected error for bad to")
	}
	if _, msg = parseTimeWindow(to, from); msg == "" {
		t.Fatal("expected error for inverted window")
	}
	if _, msg = parseTimeWindow(from, from); msg != "" {
		t.Fatalf("equal bounds should be allowed, got %q", msg)
	}
}

func TestStatsRangeStart(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		preset string
		want   time.Time
	}{
		{"1h", now.Add(-time.Hour)},
		{"24h", now.Add(-24 * time.Hour)},
		{"", now.Add(-24 * time.Hour)},
		{"bogus", now.Add(-24 * time.Hour)},
		{"7d", now.Add(-7 * 24 * time.Hour)},
		{"30d", now.Add(-30 * 24 * time.Hour)},
	}
	for _, tc := range cases {
		if got := statsRangeStart(tc.preset, now); !got.Equal(tc.want) {
			t.Errorf("statsRangeStart(%q) = %v, want %v", tc.preset, got, tc.want)
		}
	}
}
