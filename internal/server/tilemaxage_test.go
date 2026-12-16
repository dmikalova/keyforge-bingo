package server

import (
	"testing"
	"time"
)

func TestTileMaxAge(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{"one hour left", time.Date(2026, 12, 20, 23, 0, 0, 0, time.UTC), "public, max-age=3600"},
		{"start of week", time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), "public, max-age=604800"},
		{
			"just before Monday",
			time.Date(2026, 12, 20, 23, 59, 59, 0, time.UTC),
			"public, max-age=60",
		},
		{"midweek", time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC), "public, max-age=388800"},
		{
			"before the epoch",
			time.Date(2018, 11, 11, 23, 0, 0, 0, time.UTC),
			"public, max-age=3600",
		},
	}

	for _, c := range cases {
		if got := tileMaxAge(c.now); got != c.want {
			t.Errorf("%s: tileMaxAge = %q, want %q", c.name, got, c.want)
		}
	}
}
