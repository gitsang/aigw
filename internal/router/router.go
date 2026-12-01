package router

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"github.com/gitsang/aigw/internal/store"
)

var ErrNoHealthyRoute = errors.New("no healthy route available for model")

type AttemptOutcome struct {
	Success    bool
	Retryable  bool
	StatusCode int
	Err        error
}

type AttemptLog struct {
	Target     store.RoutingTarget
	Attempt    int
	Latency    time.Duration
	StatusCode int
	Error      string
	Fallback   bool
}

type ExecutionResult struct {
	Target       store.RoutingTarget
	Attempts     []AttemptLog
	FallbackUsed bool
	Err          error
	StatusCode   int
}

type Executor func(ctx context.Context, target store.RoutingTarget) AttemptOutcome

type Runner struct {
	Rand *rand.Rand
}

func NewRunner() *Runner {
	return &Runner{Rand: rand.New(rand.NewSource(time.Now().UnixNano()))}
}

func BuildRoutes(routing store.Routing) (lb, fallback []store.RoutingTarget) {
	for _, t := range routing.Targets {
		if !t.Enabled {
			continue
		}
		healthy := true
		if t.Health != nil {
			healthy = t.Health.Healthy
		}
		if t.Role == store.RoleFallback {
			fallback = append(fallback, t)
			continue
		}
		if healthy {
			lb = append(lb, t)
		}
	}
	sort.SliceStable(fallback, func(i, j int) bool {
		if fallback[i].Priority == fallback[j].Priority {
			return fallback[i].Weight > fallback[j].Weight
		}
		return fallback[i].Priority > fallback[j].Priority
	})
	return lb, fallback
}

func (r *Runner) WeightedOrder(targets []store.RoutingTarget) []store.RoutingTarget {
	out := append([]store.RoutingTarget(nil), targets...)
	if len(out) <= 1 {
		return out
	}
	type scored struct {
		t   store.RoutingTarget
		key float64
	}
	scoredTargets := make([]scored, 0, len(out))
	for _, t := range out {
		w := float64(t.Weight)
		if w <= 0 {
			w = 1
		}
		u := r.Rand.Float64()
		if u <= 0 {
			u = 1e-12
		}
		scoredTargets = append(scoredTargets, scored{t: t, key: -math.Log(u) / w})
	}
	sort.SliceStable(scoredTargets, func(i, j int) bool { return scoredTargets[i].key < scoredTargets[j].key })
	for i := range scoredTargets {
		out[i] = scoredTargets[i].t
	}
	return out
}

func (r *Runner) Execute(ctx context.Context, routing store.Routing, exec Executor) ExecutionResult {
	lb, fallback := BuildRoutes(routing)
	res := ExecutionResult{StatusCode: 502}
	if len(lb) == 0 && len(fallback) == 0 {
		res.Err = ErrNoHealthyRoute
		return res
	}
	order := r.WeightedOrder(lb)
	order = append(order, fallback...)

	for i, t := range order {
		if err := ctx.Err(); err != nil {
			res.Err = err
			return res
		}
		isFallback := t.Role == store.RoleFallback
		start := time.Now()
		outcome := exec(ctx, t)
		if isFallback {
			res.FallbackUsed = true
		}
		entry := AttemptLog{
			Target: t, Attempt: i + 1,
			Latency: time.Since(start), StatusCode: outcome.StatusCode, Fallback: isFallback,
		}
		if outcome.Err != nil {
			entry.Error = outcome.Err.Error()
		}
		res.Attempts = append(res.Attempts, entry)
		res.StatusCode = outcome.StatusCode
		if outcome.Success {
			res.Target = t
			res.Err = nil
			return res
		}
		res.Err = outcome.Err
		if res.Err == nil {
			res.Err = fmt.Errorf("upstream returned status %d", outcome.StatusCode)
		}
		if !outcome.Retryable {
			return res
		}
	}
	if res.Err == nil {
		res.Err = errors.New("all attempts failed")
	}
	return res
}
