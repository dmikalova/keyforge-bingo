package server

import (
	"net/http"
	"testing"
)

// TestLimit checks that the routes are behind the per-IP request limits of
// mklv-ui: one IP gets 429 after the burst, and the static files and another
// IP still get through.
func TestLimit(t *testing.T) {
	_, _, h := newTest(t)

	send := func(path, ip string) int {
		return do(h, http.MethodGet, path, nil, "X-Forwarded-For", ip).Code
	}

	got := http.StatusOK
	for range 1000 {
		if got = send("/nope", "203.0.113.1"); got == http.StatusTooManyRequests {
			break
		}
	}

	if got != http.StatusTooManyRequests {
		t.Fatalf("1000 requests: %d, want 429", got)
	}

	for _, p := range []string{"/static/js/bingo.js", "/favicon.svg", "/og.jpg", "/robots.txt"} {
		if got := send(p, "203.0.113.1"); got != http.StatusOK {
			t.Errorf("exempt %s: %d", p, got)
		}
	}

	if got := send("/nope", "203.0.113.2"); got == http.StatusTooManyRequests {
		t.Errorf("another IP: %d", got)
	}
}
