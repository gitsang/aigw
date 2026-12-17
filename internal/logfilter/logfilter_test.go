package logfilter

import (
	"strings"
	"testing"
	"time"
)

func TestCompileSimpleComparison(t *testing.T) {
	f, err := Compile(`model == "gpt-4o"`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := f.Clause, "(model = $1)"; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 1 || f.Args[0] != "gpt-4o" {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileNumericAndBoolComparisons(t *testing.T) {
	f, err := Compile(`status >= 400 && latency_ms > 100`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := f.Clause, "((status_code >= $1) AND (latency_ms > $2))"; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 2 || f.Args[0] != int64(400) || f.Args[1] != int64(100) {
		t.Fatalf("Args = %#v", f.Args)
	}

	f, err = Compile(`stream && !fallback`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := f.Clause, "(stream AND (NOT fallback_used))"; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
}

func TestCompileLogicalOperatorsAndPrecedence(t *testing.T) {
	f, err := Compile(`model == "a" || status > 1 && !stream`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := f.Clause, "((model = $1) OR ((status_code > $2) AND (NOT stream)))"; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 2 {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileStringMethods(t *testing.T) {
	f, err := Compile(`model.contains("gpt") && model.startsWith("g") && model.endsWith("o") && model.matches("^gpt.*")`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	want := "(((strpos(model, $1) > 0) AND starts_with(model, $2)) AND ((right(model, char_length($3)) = $3) AND (model ~ $4)))"
	if got := f.Clause; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 4 || f.Args[0] != "gpt" || f.Args[3] != "^gpt.*" {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileInList(t *testing.T) {
	f, err := Compile(`model in ["gpt-4o", "gpt-4.1"] && status in [400, 500]`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := f.Clause, "((model IN ($1, $2)) AND (status_code IN ($3, $4)))"; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 4 || f.Args[2] != int64(400) || f.Args[3] != int64(500) {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileTimestampAndFields(t *testing.T) {
	f, err := Compile(`time >= timestamp("2026-01-02T15:04:05Z") && provider == "openai"`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := f.Clause, "((created_at >= $1) AND (provider_name = $2))"; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	wantTime := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	if len(f.Args) != 2 || !f.Args[0].(time.Time).Equal(wantTime) || f.Args[1] != "openai" {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileCostCrossTypeComparison(t *testing.T) {
	f, err := Compile(`cost > 1.5`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := f.Clause, "(cost::float8 > $1)"; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if f.Args[0] != 1.5 {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileIDFields(t *testing.T) {
	f, err := Compile(`provider_id == "11111111-1111-1111-1111-111111111111"`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := f.Clause, "(provider_id::text = $1)"; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 1 || f.Args[0] != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("Args = %#v", f.Args)
	}

	f, err = Compile(`api_key_id in ["a", "b"] && routing_id != "none"`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	want := "((api_key_id::text IN ($1, $2)) AND (routing_id::text <> $3))"
	if got := f.Clause; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 3 || f.Args[0] != "a" || f.Args[1] != "b" || f.Args[2] != "none" {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileAudioFields(t *testing.T) {
	// audio_seconds is numeric(12,3), compared through a float8 cast like cost;
	// audio_characters is a bigint (int).
	f, err := Compile(`audio_seconds > 1 && audio_seconds <= 12.5 && audio_characters >= 100`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	want := "(((audio_seconds::float8 > $1) AND (audio_seconds::float8 <= $2)) AND (audio_characters >= $3))"
	if got := f.Clause; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 3 || f.Args[0] != int64(1) || f.Args[1] != 12.5 || f.Args[2] != int64(100) {
		t.Fatalf("Args = %#v", f.Args)
	}

	f, err = Compile(`audio_characters in [100, 200] || audio_seconds > 0.0`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	want = "((audio_characters IN ($1, $2)) OR (audio_seconds::float8 > $3))"
	if got := f.Clause; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 3 || f.Args[0] != int64(100) || f.Args[1] != int64(200) || f.Args[2] != 0.0 {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileCacheReadTokens(t *testing.T) {
	// cache_read_tokens is persisted on request_logs as an int (int4), so it
	// compares as a plain numeric column like prompt_tokens.
	f, err := Compile(`cache_read_tokens > 0 && cache_read_tokens <= prompt_tokens`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	want := "((cache_read_tokens > $1) AND (cache_read_tokens <= prompt_tokens))"
	if got := f.Clause; got != want {
		t.Fatalf("Clause = %q, want %q", got, want)
	}
	if len(f.Args) != 1 || f.Args[0] != int64(0) {
		t.Fatalf("Args = %#v", f.Args)
	}
}

func TestCompileRejectsInvalidExpression(t *testing.T) {
	for _, expr := range []string{
		`model ==`,
		`model == 1`,
		`audio_seconds == 1`,
		`unknown == "x"`,
		`status`,
		`model + "x" == "ax"`,
		`has(model)`,
	} {
		if _, err := Compile(expr); err == nil {
			t.Errorf("Compile(%q) succeeded, want error", expr)
		}
	}
}

func TestCompileRejectsUnsupportedFunctions(t *testing.T) {
	for _, expr := range []string{
		`model.lowerAscii() == "gpt"`,
		`int(status) > 1`,
		`["a"].exists(x, x == model)`,
		`model.contains(model)`,
		`status in [status]`,
	} {
		_, err := Compile(expr)
		if err == nil {
			t.Errorf("Compile(%q) succeeded, want error", expr)
			continue
		}
		if !strings.Contains(err.Error(), "unsupported") && !strings.Contains(err.Error(), "invalid filter") {
			t.Errorf("Compile(%q) error = %v, want unsupported/invalid filter", expr, err)
		}
	}
}

func TestCompileParameterizesInput(t *testing.T) {
	f, err := Compile(`model == "'; DROP TABLE request_logs; --"`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if strings.Contains(f.Clause, "DROP") {
		t.Fatalf("Clause leaks literal: %q", f.Clause)
	}
	if len(f.Args) != 1 || f.Args[0] != "'; DROP TABLE request_logs; --" {
		t.Fatalf("Args = %#v", f.Args)
	}
}
