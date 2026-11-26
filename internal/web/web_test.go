package web

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

func TestEveryBackgroundExists(t *testing.T) {
	for _, s := range spots.All() {
		if s.Background != "" && !HasAsset("img/bg/"+s.Background+".webp") {
			t.Errorf("spot %d names background %q, which has no file", s.ID, s.Background)
		}
	}

	for _, l := range board.Logos {
		if !HasAsset("img/logo/" + l + ".webp") {
			t.Errorf("logo %q has no file", l)
		}
	}

	for _, c := range []board.KeyColor{board.Yellow, board.Red, board.Blue} {
		for _, state := range []string{"forged", "unforged"} {
			if !HasAsset("img/key/" + string(c) + "-" + state + ".webp") {
				t.Errorf("key %s %s has no file", c, state)
			}
		}
	}
}

func testBoard() board.Board {
	var l board.Layout
	for i := range l.Spots {
		l.Spots[i] = i + 1 // IDs 1-6 are the free spots.
	}

	l.Prefix, l.Suffix, l.Logo = "Abyssal", "Bingo", "kf-logo"
	l.Keys = [3]board.KeyColor{board.Red, board.Blue, board.Yellow}

	return board.Board{ID: "w420", Week: 420, Layout: l}
}

func TestNewBoardView(t *testing.T) {
	b := testBoard()
	b.Layout.Spots[35] = 99999 // An unknown ID still renders.

	v := NewBoardView(b, "https://bingo.keyforge.cards/")

	if v.URL != "https://bingo.keyforge.cards/week/420" {
		t.Errorf("URL = %q", v.URL)
	}

	if v.Title != "The Abyssal Bingo" {
		t.Errorf("Title = %q", v.Title)
	}

	if want := "111111" + strings.Repeat("0", 30); v.Initial != want {
		t.Errorf("Initial = %q, want %q", v.Initial, want)
	}

	if v.Cells[35].Text != "?" {
		t.Errorf("unknown spot text = %q", v.Cells[35].Text)
	}

	if len(v.Keys) != maxKeys || !strings.Contains(v.Keys[0].Forged, "red-forged") ||
		!strings.Contains(v.Keys[4].Forged, "blue-forged") {
		t.Errorf("keys do not cycle the board's colors: %+v", v.Keys[:5])
	}

	random := NewBoardView(board.Board{ID: "abcdefgh", Layout: b.Layout}, "http://localhost:8080")
	if random.URL != "http://localhost:8080/b/abcdefgh" {
		t.Errorf("random URL = %q", random.URL)
	}
}

func TestTextSize(t *testing.T) {
	cases := map[string]string{
		"board wipe":                                               "l",
		"draw 3+ cards during main step":                           "m",
		"play or use cards from 2+ houses ok!":                     "m",
		"extended tiebreaker - chains, creatures, or first player": "s",
	}

	for text, want := range cases {
		if got := textSize(text); got != want {
			t.Errorf("textSize(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestWeekNav(t *testing.T) {
	n := WeekNav{Week: 1, Current: 420, Start: board.WeekStart(1)}
	if n.Prev() != "" || n.Next() != "/week/2" {
		t.Errorf("week 1: prev %q next %q", n.Prev(), n.Next())
	}

	if n.Label() != "Week 1 · Nov 12, 2018" || n.DateValue() != "2018-11-12" ||
		n.MinDate() != "2018-11-12" {
		t.Errorf("week 1: %q %q %q", n.Label(), n.DateValue(), n.MinDate())
	}

	n = WeekNav{Week: 420, Current: 420, Start: board.WeekStart(420)}
	if n.Prev() != "/week/419" || n.Next() != "" || n.MaxDate() != "2026-11-29" {
		t.Errorf("week 420: prev %q next %q max %q", n.Prev(), n.Next(), n.MaxDate())
	}
}

func TestPagesRender(t *testing.T) {
	v := NewBoardView(testBoard(), "https://bingo.keyforge.cards")

	var buf bytes.Buffer

	nav := WeekNav{Week: 420, Current: 421, Start: board.WeekStart(420)}
	if err := BoardPage(
		v,
		nav,
		"https://bingo.keyforge.cards",
	).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	page := buf.String()
	for _, want := range []string{
		"Week 420 · Nov 23, 2026",
		`href="/week/421"`,
		"This week",
		"The Abyssal Bingo",
		`bingo.state(&#34;w420&#34;`,
		`<svg class="qr"`,
		"@dmikalova",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("board page lacks %q", want)
		}
	}

	buf.Reset()

	if err := BoardPage(
		v,
		WeekNav{Current: 421},
		"",
	).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("Random board</span>")) {
		t.Error("random board page lacks its label")
	}

	buf.Reset()

	if err := PrintPage(
		[][]BoardView{{v, v}, {v}},
		"portrait",
		"",
	).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	if bytes.Count(buf.Bytes(), []byte(`class="print-board"`)) != 3 ||
		!bytes.Contains(buf.Bytes(), []byte("size: portrait")) {
		t.Error("print page is wrong")
	}

	buf.Reset()

	if err := SuggestForm(
		"Write a suggestion first.",
	).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("Write a suggestion first.")) {
		t.Error("suggest form lacks its message")
	}
}

func TestQR(t *testing.T) {
	svg := qrSVG("https://bingo.keyforge.cards/b/abcdefgh")
	if !strings.HasPrefix(svg, `<svg class="qr"`) || !strings.Contains(svg, "M") {
		t.Errorf("qrSVG = %.80s", svg)
	}

	if qrSVG(strings.Repeat("x", 5000)) != "" {
		t.Error("qrSVG drew text too long for a QR code")
	}
}

func TestStaticHandler(t *testing.T) {
	h := StaticHandler()

	cases := []struct {
		url    string
		status int
		cache  string
	}{
		{Asset("css/app.css"), http.StatusOK, cacheVersioned},
		{"/static/css/app.css", http.StatusOK, cacheOther},
		{"/static/css/app.css?v=old", http.StatusOK, cacheOther},
		{"/static/nope.css", http.StatusNotFound, ""},
		{"/static/../static.go", http.StatusNotFound, ""},
	}

	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.url, nil))

		if rec.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.url, rec.Code, c.status)
		}

		if got := rec.Header().Get("Cache-Control"); c.cache != "" && got != c.cache {
			t.Errorf("%s: Cache-Control %q, want %q", c.url, got, c.cache)
		}
	}
}
