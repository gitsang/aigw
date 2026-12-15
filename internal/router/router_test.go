package router

import (
	"testing"

	"github.com/gitsang/aigw/internal/store"
)

func TestBuildRoutesKeepsEveryEnabledTarget(t *testing.T) {
	routing := store.Routing{Targets: []store.RoutingTarget{
		{ID: "a", Role: store.RoleLB, Weight: 10, Enabled: true},
		{ID: "b", Role: store.RoleLB, Weight: 20, Enabled: true},
		{ID: "c", Role: store.RoleLB, Weight: 30, Enabled: false},
		{ID: "d", Role: store.RoleFallback, Priority: 1, Enabled: true},
		{ID: "e", Role: store.RoleFallback, Priority: 5, Enabled: true},
	}}
	lb, fallback := BuildRoutes(routing)
	if len(lb) != 2 || lb[0].ID != "a" || lb[1].ID != "b" {
		t.Fatalf("lb = %+v, want enabled targets a,b", lb)
	}
	if len(fallback) != 2 || fallback[0].ID != "e" || fallback[1].ID != "d" {
		t.Fatalf("fallback = %+v, want e then d", fallback)
	}
}
