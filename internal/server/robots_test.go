package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/robots"
)

func TestRobots(t *testing.T) {
	want := strings.TrimRight(robots.Public, "\n") +
		"\n\nSitemap: https://bingo.keyforge.cards/sitemap.xml\n"

	_, _, h := newTest(t)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("GET /robots.txt = %d, want 200", rec.Code)
	}

	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}

	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want the public policy and the Sitemap line", got)
	}
}
