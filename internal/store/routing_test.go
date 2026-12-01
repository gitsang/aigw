package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/gitsang/aigw/internal/crypto"
)

// newTestStore opens a store against the database in AIGW_TEST_DATABASE_URL.
// The routing CRUD tests need a real PostgreSQL (the schema uses guarded
// migrations and JSONB); they are skipped when the variable is unset.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("AIGW_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("AIGW_TEST_DATABASE_URL not set; skipping database test")
	}
	cipher, err := crypto.New("test-secret")
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	st, err := New(context.Background(), url, 4, 0, cipher)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

func TestRoutingCRUD(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	provider, err := st.CreateProvider(ctx, ProviderInput{
		Name: "routing-crud-provider", BaseURL: "https://example.invalid",
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteProvider(ctx, provider.ID) })

	in := RoutingInput{
		Name:        "  crud routing  ",
		Description: " desc ",
		Rules:       ` provider == "openai" && model.startsWith("gpt") `,
		Targets: []RoutingTargetInput{
			{Role: RoleLB, ProviderID: provider.ID, UpstreamModel: "gpt-4o", Weight: 10},
			{Role: RoleFallback, ProviderID: provider.ID, UpstreamModel: "gpt-4o-mini", Priority: 1},
		},
	}
	r, err := st.CreateRouting(ctx, in)
	if err != nil {
		t.Fatalf("create routing: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteRouting(ctx, r.ID) })
	if r.Name != "crud routing" || r.Description != "desc" {
		t.Fatalf("text fields must be trimmed: %+v", r)
	}
	if r.Rules != `provider == "openai" && model.startsWith("gpt")` {
		t.Fatalf("rules must be trimmed: %q", r.Rules)
	}
	if r.Priority != len(r.Rules) {
		t.Fatalf("omitted priority must default to len(rules)=%d, got %d", len(r.Rules), r.Priority)
	}
	if len(r.Targets) != 2 {
		t.Fatalf("want 2 targets, got %+v", r.Targets)
	}
	for _, target := range r.Targets {
		if target.RoutingID != r.ID {
			t.Fatalf("target routing_id=%q want %q", target.RoutingID, r.ID)
		}
	}

	// Duplicate name → ErrConflict.
	if _, err := st.CreateRouting(ctx, in); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate name: want ErrConflict, got %v", err)
	}
	// Invalid CEL → ErrInvalid.
	bad := in
	bad.Name = "bad rules"
	bad.Rules = `unknown_var == "x"`
	if _, err := st.CreateRouting(ctx, bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid rules: want ErrInvalid, got %v", err)
	}
	// Non-bool CEL → ErrInvalid.
	bad.Rules = `model`
	if _, err := st.CreateRouting(ctx, bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("non-bool rules: want ErrInvalid, got %v", err)
	}
	// Missing name → ErrInvalid.
	bad.Name = "  "
	bad.Rules = ""
	if _, err := st.CreateRouting(ctx, bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("missing name: want ErrInvalid, got %v", err)
	}

	// Update: rename, clear rules, replace targets.
	in.Name = "crud renamed"
	in.Rules = ""
	in.Targets = in.Targets[:1]
	updated, err := st.UpdateRouting(ctx, r.ID, in)
	if err != nil {
		t.Fatalf("update routing: %v", err)
	}
	if updated.Name != "crud renamed" || updated.Rules != "" || len(updated.Targets) != 1 {
		t.Fatalf("update did not apply: %+v", updated)
	}
	if updated.Priority != 0 {
		t.Fatalf("cleared rules must reset the default priority to 0, got %d", updated.Priority)
	}

	// Explicit priority overrides the default and survives updates.
	explicit := 500
	in.Priority = &explicit
	updated, err = st.UpdateRouting(ctx, r.ID, in)
	if err != nil || updated.Priority != 500 {
		t.Fatalf("explicit priority did not apply: %+v %v", updated, err)
	}

	// ResolveTarget keeps the routing linkage and resolves the protocol.
	rt, err := st.ResolveTarget(ctx, updated.Targets[0].ID, APIChatCompletions)
	if err != nil {
		t.Fatalf("resolve target: %v", err)
	}
	if rt.RoutingID != r.ID || rt.UpstreamModel != "gpt-4o" || rt.APIType != APIChatCompletions {
		t.Fatalf("unexpected runtime target: %+v", rt)
	}

	// List and Get see the routing.
	list, err := st.ListRoutings(ctx)
	if err != nil {
		t.Fatalf("list routings: %v", err)
	}
	found := false
	for _, item := range list {
		if item.ID == r.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("routing missing from ListRoutings")
	}
	if _, err := st.GetRouting(ctx, r.ID); err != nil {
		t.Fatalf("get routing: %v", err)
	}

	// Delete removes the routing and cascades to its targets.
	if err := st.DeleteRouting(ctx, r.ID); err != nil {
		t.Fatalf("delete routing: %v", err)
	}
	if _, err := st.GetRouting(ctx, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted routing: want ErrNotFound, got %v", err)
	}
	if err := st.DeleteRouting(ctx, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("double delete: want ErrNotFound, got %v", err)
	}
}

func TestRoutingPriorityOrder(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	provider, err := st.CreateProvider(ctx, ProviderInput{
		Name: "routing-priority-provider", BaseURL: "https://example.invalid",
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteProvider(ctx, provider.ID) })
	target := []RoutingTargetInput{{Role: RoleLB, ProviderID: provider.ID, UpstreamModel: "m", Weight: 1}}

	mk := func(name, expr string, priority *int) Routing {
		r, err := st.CreateRouting(ctx, RoutingInput{Name: name, Rules: expr, Priority: priority, Targets: target})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		t.Cleanup(func() { _ = st.DeleteRouting(ctx, r.ID) })
		return r
	}
	// Created first but must match last: empty catch-all defaults to 0.
	catchAll := mk("prio-catch-all", "", nil)
	short := mk("prio-short", `model == "x"`, nil)
	long := mk("prio-long", `provider == "p" && model == "x" && api_schema == "responses"`, nil)
	// Explicit low priority sorts below the catch-all despite a long rule.
	low := -5
	explicit := mk("prio-explicit", `model == "explicit-long-expression"`, &low)

	list, err := st.ListRoutings(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var order []string
	for _, r := range list {
		switch r.ID {
		case catchAll.ID, short.ID, long.ID, explicit.ID:
			order = append(order, r.Name)
		}
	}
	want := []string{"prio-long", "prio-short", "prio-catch-all", "prio-explicit"}
	if len(order) != len(want) {
		t.Fatalf("missing routings in list: %v", order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("matching order = %v, want %v", order, want)
		}
	}
}

func TestRequestLogRoutingName(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	err := st.InsertRequestLog(ctx, RequestLog{
		RequestID: "routing-log-test", APIType: APIChatCompletions, Model: "gpt-4o",
		RoutingName: "log routing", StatusCode: 200,
	})
	if err != nil {
		t.Fatalf("insert log: %v", err)
	}
	logs, _, err := st.ListLogs(ctx, LogFilter{Search: "routing-log-test"})
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if len(logs) == 0 || logs[0].RoutingName != "log routing" {
		t.Fatalf("routing_name did not round-trip: %+v", logs)
	}
}
