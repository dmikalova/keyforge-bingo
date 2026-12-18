package server

import (
	"encoding/xml"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

var canonicalTag = regexp.MustCompile(`<link rel="canonical" href="([^"]*)">`)

// canonicalOf returns the canonical links of a page, with the HTML escapes
// removed.
func canonicalOf(body string) []string {
	var out []string
	for _, m := range canonicalTag.FindAllStringSubmatch(body, -1) {
		out = append(out, html.UnescapeString(m[1]))
	}

	return out
}

func TestCanonical(t *testing.T) {
	fs, _, h := newTest(t)

	l, err := board.Generate(newRNG(), spots.Active())
	if err != nil {
		t.Fatal(err)
	}

	id := board.NewID()
	fs.boards[id] = board.Board{ID: id, Layout: l}

	const origin = "https://bingo.keyforge.cards"

	cases := map[string]string{
		"/":                          origin + "/",
		"/?utm_source=x":             origin + "/",
		"/week/420":                  origin + "/week/420",
		"/week/1?fbclid=y&theme=z":   origin + "/week/1",
		"/b/" + id:                   origin + "/b/" + id,
		"/b/" + id + "?utm_source=x": origin + "/b/" + id,
		"/print?utm_source=x&layout=portrait&count=3": origin +
			"/print?count=3&layout=portrait",
		"/print?count=2": origin + "/print?count=2&layout=landscape",
	}

	for target, want := range cases {
		rec := do(h, http.MethodGet, target, nil)

		got := canonicalOf(rec.Body.String())
		if rec.Code != http.StatusOK || !slices.Equal(got, []string{want}) {
			t.Errorf("GET %s = %d, canonical %q, want %q", target, rec.Code, got, want)
		}
	}

	// An error page has no canonical link.
	if rec := do(h, http.MethodGet, "/week/0", nil); rec.Code != http.StatusNotFound ||
		len(canonicalOf(rec.Body.String())) != 0 {
		t.Errorf("GET /week/0 = %d with a canonical link", rec.Code)
	}
}

// TestCanonicalIgnoresHost checks that a Cloud Run host does not show in the
// canonical link.
func TestCanonicalIgnoresHost(t *testing.T) {
	_, _, h := newTest(t)

	req := httptest.NewRequest(http.MethodGet, "/week/420", nil)
	req.Host = "keyforge-bingo-abc.a.run.app"

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := canonicalOf(rec.Body.String()); !slices.Equal(
		got,
		[]string{"https://bingo.keyforge.cards/week/420"},
	) {
		t.Errorf("canonical on a Cloud Run host = %q", got)
	}
}

func TestSitemap(t *testing.T) {
	_, _, h := newTest(t)

	rec := do(h, http.MethodGet, "/sitemap.xml", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /sitemap.xml = %d", rec.Code)
	}

	if got := rec.Header().Get("Content-Type"); got != "application/xml; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}

	var set struct {
		XMLName xml.Name `xml:"urlset"`
		URLs    []struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
		} `xml:"url"`
	}

	if err := xml.Unmarshal(rec.Body.Bytes(), &set); err != nil {
		t.Fatalf("sitemap is not XML: %v", err)
	}

	locs := make([]string, 0, len(set.URLs))
	for _, u := range set.URLs {
		locs = append(locs, u.Loc)
	}

	if want := []string{"https://bingo.keyforge.cards/"}; !slices.Equal(locs, want) {
		t.Errorf("sitemap URLs = %q, want %q", locs, want)
	}
}

// TestJSONLD checks that the home page has the WebSite structured data.
func TestJSONLD(t *testing.T) {
	_, _, h := newTest(t)
	body := do(h, http.MethodGet, "/", nil).Body.String()
	if !strings.Contains(body, `<script type="application/ld+json">`) ||
		!strings.Contains(body, `"@type":"WebSite"`) ||
		!strings.Contains(body, `"url":"https://bingo.keyforge.cards/"`) {
		t.Errorf("no WebSite JSON-LD in the home page")
	}
}
