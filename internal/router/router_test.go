package router

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/gitsang/aigw/internal/store"
)

func target(name, role string, weight int, healthy bool) store.RoutingTarget {
	return store.RoutingTarget{
		ID: name, Role: role, ProviderName: name, Weight: weight, Enabled: true,
		Health: &store.TargetHealth{Healthy: healthy},
	}
}

func newRouting() store.Routing {
	return store.Routing{
		Name: "deepseek-flash-lb",
		Targets: []store.RoutingTarget{
			target("provider1", "lb", 50, true),
			target("provider2", "lb", 50, true),
			target("provider3", "fallback", 100, true),
		},
	}
}

func TestSinglePassLBThenFallback(t *testing.T) {
	r := NewRunner()
	r.Rand = rand.New(rand.NewSource(1))
	var seen []string
	res := r.Execute(context.Background(), newRouting(), func(_ context.Context, t store.RoutingTarget) AttemptOutcome {
		seen = append(seen, t.ProviderName)
		return AttemptOutcome{Retryable: true, StatusCode: 500}
	})
	// One pass only: each target is tried exactly once, no retry cycles.
	if len(seen) != 3 {
		t.Fatalf("expected 3 attempts, got %d: %v", len(seen), seen)
	}
	if !res.FallbackUsed || len(res.Attempts) != 3 {
		t.Fatalf("unexpected result: %+v", res)
	}
	set := map[string]bool{}
	for _, name := range seen[:2] {
		set[name] = true
	}
	if !set["provider1"] || !set["provider2"] {
		t.Fatalf("LB targets must come first: %v", seen)
	}
	if seen[2] != "provider3" {
		t.Fatalf("fallback should be last: %v", seen)
	}
}

func TestFallbackPriorityOrder(t *testing.T) {
	r := NewRunner()
	routing := store.Routing{Targets: []store.RoutingTarget{
		target("low", "fallback", 100, true),
		target("high", "fallback", 100, true),
	}}
	routing.Targets[0].Priority = 1
	routing.Targets[1].Priority = 9
	var seen []string
	r.Execute(context.Background(), routing, func(_ context.Context, t store.RoutingTarget) AttemptOutcome {
		seen = append(seen, t.ProviderName)
		return AttemptOutcome{Retryable: true, StatusCode: 500}
	})
	if len(seen) != 2 || seen[0] != "high" || seen[1] != "low" {
		t.Fatalf("fallbacks must run in priority order: %v", seen)
	}
}

func TestAllLBUnhealthyUsesFallbackOnly(t *testing.T) {
	r := NewRunner()
	routing := newRouting()
	routing.Targets[0].Health.Healthy = false
	routing.Targets[1].Health.Healthy = false
	var seen []string
	res := r.Execute(context.Background(), routing, func(_ context.Context, t store.RoutingTarget) AttemptOutcome {
		seen = append(seen, t.ProviderName)
		return AttemptOutcome{Success: true, StatusCode: 200}
	})
	if len(seen) != 1 || seen[0] != "provider3" || !res.FallbackUsed {
		t.Fatalf("expected only fallback, got %v (%+v)", seen, res)
	}
}

func TestStopsOnNonRetryable(t *testing.T) {
	r := NewRunner()
	seen := 0
	res := r.Execute(context.Background(), newRouting(), func(_ context.Context, t store.RoutingTarget) AttemptOutcome {
		seen++
		return AttemptOutcome{StatusCode: 400}
	})
	if seen != 1 || res.StatusCode != 400 {
		t.Fatalf("expected one attempt, got %d %+v", seen, res)
	}
}

func TestSuccessOnFirstTarget(t *testing.T) {
	r := NewRunner()
	var seen []string
	res := r.Execute(context.Background(), newRouting(), func(_ context.Context, t store.RoutingTarget) AttemptOutcome {
		seen = append(seen, t.ProviderName)
		return AttemptOutcome{Success: true, StatusCode: 200}
	})
	if len(seen) != 1 || res.Err != nil || res.FallbackUsed {
		t.Fatalf("expected single successful LB attempt: %v %+v", seen, res)
	}
}

func TestNoTargets(t *testing.T) {
	r := NewRunner()
	res := r.Execute(context.Background(), store.Routing{}, func(_ context.Context, _ store.RoutingTarget) AttemptOutcome {
		return AttemptOutcome{Success: true}
	})
	if res.Err != ErrNoHealthyRoute {
		t.Fatalf("expected ErrNoHealthyRoute, got %+v", res)
	}
}

func TestRespectsContext(t *testing.T) {
	r := NewRunner()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	res := r.Execute(ctx, newRouting(), func(c context.Context, t store.RoutingTarget) AttemptOutcome {
		<-c.Done()
		return AttemptOutcome{Retryable: true, StatusCode: 500, Err: c.Err()}
	})
	if res.Err == nil {
		t.Fatalf("expected context error, got %+v", res)
	}
}
