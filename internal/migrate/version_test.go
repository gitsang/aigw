package migrate

import "testing"

func TestNormalizeVersion(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"dev", ""},
		{"v0.6.0", "v0.6.0"},
		{"0.6.0", "v0.6.0"},
		{"v0.6.0-dirty", "v0.6.0"},
		{"v0.6.0-10-gcc39438", "v0.6.0"},
		{"v0.6.0-10-gcc39438-dirty", "v0.6.0"},
		{"0.6.0-10-gcc39438", "v0.6.0"},
		{" v1.2.3 ", "v1.2.3"},
		{"v1.2.3-rc1", "v1.2.3-rc1"},
		{"v1.2", "v1.2.0"},
		{"707156a", ""},
	}
	for _, tc := range cases {
		if got := normalizeVersion(tc.in); got != tc.want {
			t.Errorf("normalizeVersion(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEvaluateUpgradePath(t *testing.T) {
	cases := []struct {
		name     string
		recorded string
		schema   string
		current  string
		floor    string
		wantErr  bool
	}{
		{"disabled without floor", "v0.5.0", "v0.5.0", "v0.7.0", "", false},
		{"disabled with dev build", "v0.5.0", "v0.5.0", "dev", "v0.6.0", false},
		{"unparseable recorded", "dev", "", "v0.7.0", "v0.6.0", false},
		{"same version", "v0.7.0", "v0.7.0", "v0.7.0", "v0.6.0", false},
		{"upgrade within path", "v0.6.0", "v0.6.0", "v0.7.0", "v0.6.0", false},
		{"downgrade refused", "v0.8.0", "v0.8.0", "v0.7.0", "v0.6.0", true},
		{"older than floor refused", "v0.5.0", "v0.5.0", "v0.7.0", "v0.6.0", true},
		{"at floor and current has no second hop", "v0.5.0", "v0.5.0", "v0.6.0", "v0.6.0", true},
	}
	for _, tc := range cases {
		err := evaluateUpgradePath(tc.recorded, tc.schema, tc.current, tc.floor)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: evaluateUpgradePath(%q,%q,%q,%q) err = %v, wantErr %v",
				tc.name, tc.recorded, tc.schema, tc.current, tc.floor, err, tc.wantErr)
		}
	}
}
