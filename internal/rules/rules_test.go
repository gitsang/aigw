package rules

import (
	"strings"
	"sync"
	"testing"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		expr    string
		wantErr string // substring; "" means valid
	}{
		{name: "empty matches all", expr: ""},
		{name: "literal true", expr: "true"},
		{name: "literal false", expr: "false"},
		{name: "provider equality", expr: `provider == "openai"`},
		{name: "model prefix", expr: `provider == "openai" && model.startsWith("gpt")`},
		{name: "api_schema equality", expr: `api_schema == "chat.completions"`},
		{name: "logical combination", expr: `(provider == "" || provider == "azure") && model.contains("4o") && api_schema != "messages"`},
		{name: "membership list", expr: `provider in ["openai", "azure"]`},
		{name: "regex match", expr: `model.matches("^gpt-[0-9]+")`},
		{name: "ternary", expr: `provider == "openai" ? true : model.endsWith("-mini")`},
		{name: "size comparison", expr: `model.size() > 3`},
		{name: "non-bool string result", expr: `"yes"`, wantErr: "bool"},
		{name: "non-bool int result", expr: `model.size()`, wantErr: "bool"},
		{name: "unknown identifier", expr: `route == "x"`, wantErr: "undeclared"},
		{name: "typo in variable", expr: `provder == "openai"`, wantErr: "undeclared"},
		{name: "syntax error", expr: `provider ==`, wantErr: "invalid rule"},
		{name: "type mismatch", expr: `provider == 1`, wantErr: "invalid rule"},
		{name: "unknown function", expr: `no_such_fn(model)`, wantErr: "undeclared"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.expr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate(%q) = %v, want nil", tt.expr, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate(%q) = nil, want error containing %q", tt.expr, tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate(%q) = %v, want error containing %q", tt.expr, err, tt.wantErr)
			}
		})
	}
}

func TestMatch(t *testing.T) {
	tests := []struct {
		name      string
		expr      string
		provider  string
		model     string
		apiSchema string
		want      bool
	}{
		{name: "empty matches everything", expr: "", provider: "openai", model: "gpt-4o", apiSchema: "chat.completions", want: true},
		{name: "empty matches bare model", expr: "", provider: "", model: "claude", apiSchema: "messages", want: true},
		{name: "provider hit", expr: `provider == "openai"`, provider: "openai", model: "gpt-4o", want: true},
		{name: "provider miss", expr: `provider == "openai"`, provider: "azure", model: "gpt-4o", want: false},
		{name: "empty provider is a plain string", expr: `provider == ""`, provider: "", model: "gpt-4o", want: true},
		{name: "model prefix and provider", expr: `provider == "openai" && model.startsWith("gpt")`, provider: "openai", model: "gpt-4o", want: true},
		{name: "model prefix miss", expr: `provider == "openai" && model.startsWith("gpt")`, provider: "openai", model: "o3", want: false},
		{name: "api_schema hit", expr: `api_schema == "responses"`, model: "gpt-4o", apiSchema: "responses", want: true},
		{name: "api_schema miss", expr: `api_schema == "responses"`, model: "gpt-4o", apiSchema: "chat.completions", want: false},
		{name: "literal true", expr: "true", want: true},
		{name: "literal false", expr: "false", want: false},
		{name: "regex", expr: `model.matches("^claude-.*")`, model: "claude-sonnet-4", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Match(tt.expr, tt.provider, tt.model, tt.apiSchema)
			if err != nil {
				t.Fatalf("Match(%q) error: %v", tt.expr, err)
			}
			if got != tt.want {
				t.Fatalf("Match(%q, %q, %q, %q) = %v, want %v", tt.expr, tt.provider, tt.model, tt.apiSchema, got, tt.want)
			}
		})
	}
}

func TestMatchInvalidExprReturnsError(t *testing.T) {
	for _, expr := range []string{`unknown == "x"`, `"not a bool"`, `provider ==`} {
		got, err := Match(expr, "openai", "gpt-4o", "chat.completions")
		if err == nil {
			t.Fatalf("Match(%q) should fail for an invalid expression", expr)
		}
		if got {
			t.Fatalf("Match(%q) must report non-match on error", expr)
		}
	}
}

func TestMatchWithoutValidateWarmsCache(t *testing.T) {
	// Match must compile lazily when Validate was never called (e.g. a rule
	// loaded straight from the database after a restart).
	expr := `model == "lazy-warmup"`
	got, err := Match(expr, "", "lazy-warmup", "")
	if err != nil || !got {
		t.Fatalf("Match(%q) = %v, %v; want true, nil", expr, got, err)
	}
	if _, ok := programs.Load(expr); !ok {
		t.Fatalf("compiled program for %q should be cached", expr)
	}
}

func TestConcurrentMatch(t *testing.T) {
	// The cache and compiled programs must be safe under concurrent evaluation.
	exprs := []string{
		"",
		`provider == "openai"`,
		`model.startsWith("gpt") && api_schema == "chat.completions"`,
		`provider in ["azure", "openai"]`,
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				expr := exprs[(i+j)%len(exprs)]
				if _, err := Match(expr, "openai", "gpt-4o", "chat.completions"); err != nil {
					t.Errorf("Match(%q): %v", expr, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}
