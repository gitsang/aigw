package store

import (
	"testing"
	"time"
)

func TestSeriesBucket(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name   string
		window StatsWindow
		want   string
	}{
		{"one hour", StatsWindow{From: now.Add(-time.Hour)}, "hour"},
		{"24 hours", StatsWindow{From: now.Add(-24 * time.Hour)}, "hour"},
		{"72 hours", StatsWindow{From: now.Add(-72 * time.Hour)}, "hour"},
		{"7 days", StatsWindow{From: now.Add(-7 * 24 * time.Hour)}, "day"},
		{"30 days", StatsWindow{From: now.Add(-30 * 24 * time.Hour)}, "day"},
	}
	for _, tc := range cases {
		if got := seriesBucket(tc.window, now); got != tc.want {
			t.Errorf("%s: seriesBucket = %q, want %q", tc.name, got, tc.want)
		}
	}

	// An absolute window ending in the past is measured by its own bounds.
	to := now.Add(-10 * 24 * time.Hour)
	absolute := StatsWindow{From: to.Add(-2 * time.Hour), To: &to}
	if got := seriesBucket(absolute, now); got != "hour" {
		t.Errorf("absolute short window: seriesBucket = %q, want hour", got)
	}
	absolute = StatsWindow{From: to.Add(-10 * 24 * time.Hour), To: &to}
	if got := seriesBucket(absolute, now); got != "day" {
		t.Errorf("absolute long window: seriesBucket = %q, want day", got)
	}
}
