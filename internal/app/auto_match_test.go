package app

import (
	"context"
	"testing"

	"github.com/gitsang/aigw/internal/router"
	"github.com/gitsang/aigw/internal/store"
)

func TestSplitRequestedModel(t *testing.T) {
	for _, tt := range []struct{ in, provider, model string }{
		{"openai/gpt-4o", "openai", "gpt-4o"},
		{"yllm/deepseek/deepseek-flash", "yllm", "deepseek/deepseek-flash"},
		{"deepseek-flash", "", "deepseek-flash"},
		{" gpt-4o ", "", "gpt-4o"},
		{"/bare", "", "bare"},
		{"openai/", "openai", ""},
		{"", "", ""},
	} {
		provider, model := splitRequestedModel(tt.in)
		if provider != tt.provider || model != tt.model {
			t.Fatalf("splitRequestedModel(%q)=(%q,%q) want (%q,%q)",
				tt.in, provider, model, tt.provider, tt.model)
		}
	}
}

func TestAutoMatchRoutingExecutesSingleTarget(t *testing.T) {
	target := store.RuntimeTarget{
		TargetID: "pm-1", ProviderID: "p-1", ProviderName: "yllm",
		UpstreamModel: "deepseek/deepseek-flash",
	}
	routing := autoMatchRouting(target)

	if routing.Name != autoMatchModelName {
		t.Fatalf("unexpected routing identity: %+v", routing)
	}
	if len(routing.Targets) != 1 {
		t.Fatalf("expected one target, got %d", len(routing.Targets))
	}
	only := routing.Targets[0]
	if only.ProviderID != "p-1" || only.ProviderName != "yllm" ||
		only.UpstreamModel != "deepseek/deepseek-flash" || !only.Enabled {
		t.Fatalf("unexpected target: %+v", only)
	}

	// The runner must attempt exactly the auto-matched target once: a single
	// LB target, one pass, no routing-level retry.
	runner := router.NewRunner()
	var seen []string
	result := runner.Execute(t.Context(), routing, func(_ context.Context, rt store.RoutingTarget) router.AttemptOutcome {
		seen = append(seen, rt.ProviderName)
		return router.AttemptOutcome{Success: true, StatusCode: 200}
	})
	if result.Err != nil || len(seen) != 1 || seen[0] != "yllm" {
		t.Fatalf("runner result = %+v, seen = %v", result, seen)
	}
}
