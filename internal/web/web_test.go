package web

import (
	"bytes"
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

func TestEveryBackgroundExists(t *testing.T) {
	for _, s := range spots.All() {
		if _, ok := BackgroundURL(s.Background); s.Background != "" && !ok {
			t.Errorf("spot %d names background %q, which has no file", s.ID, s.Background)
		}
	}

	for _, l := range board.Logos {
		if _, ok := LogoURL(l); !ok {
			t.Errorf("logo %q has no file", l)
		}
	}

	for _, c := range []board.KeyColor{board.Yellow, board.Red, board.Blue} {
		for _, forged := range []bool{true, false} {
			want := "-unforged.webp"
			if forged {
				want = "-forged.webp"
			}

			if u := KeyURL(c, forged); u != assetBase+"icons/token/key-"+string(c)+want {
				t.Errorf("key %s forged=%v is %s", c, forged, u)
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
	if n.Prev() != "" || n.Next() != "/week/2" || n.Label() != "Week 1 · Nov 12, 2018" {
		t.Errorf("week 1: prev %q next %q label %q", n.Prev(), n.Next(), n.Label())
	}

	n = WeekNav{Week: 420, Current: 420, Start: board.WeekStart(420)}
	if n.Prev() != "/week/419" || n.Next() != "" {
		t.Errorf("week 420: prev %q next %q", n.Prev(), n.Next())
	}
}

func TestCalendar(t *testing.T) {
	// November 2018: Nov 1 is a Thursday, so the first row starts Oct 29 and
	// is week 0. Week 1 starts Monday Nov 12.
	c := NewCalendar(2018, time.November, 1, 420)
	if c.Prev != "" || c.Next != "/calendar?month=2018-12&week=1" {
		t.Errorf("Nov 2018: prev %q next %q", c.Prev, c.Next)
	}

	if len(c.Rows) != 5 || !c.Rows[0].Disabled || c.Rows[0].Days[0] != (CalendarDay{Day: 29}) ||
		c.Rows[2].Week != 1 || c.Rows[2].Disabled {
		t.Errorf("Nov 2018 rows: %+v", c.Rows)
	}

	if c.Years[0] != 2018 || c.Years[len(c.Years)-1] != 2026 {
		t.Errorf("years %v", c.Years)
	}

	// The current week (420) starts Nov 23, 2026 and ends Nov 29, so November
	// is the last month, and its last row (from Nov 30) is week 421: disabled.
	c = CalendarFor(0, 420)
	if c.Year != 2026 || c.Month != time.November || c.Next != "" || c.Prev == "" {
		t.Errorf("current month: %d %s next %q prev %q", c.Year, c.Month, c.Next, c.Prev)
	}

	last := c.Rows[len(c.Rows)-1]
	if last.Week != 421 || !last.Disabled || c.Rows[len(c.Rows)-2].Week != 420 {
		t.Errorf("last rows: %+v", c.Rows[len(c.Rows)-2:])
	}

	// Out of range months clamp.
	if c := NewCalendar(2010, time.May, 0, 420); c.Year != 2018 || c.Month != time.November {
		t.Errorf("clamped early month: %d %s", c.Year, c.Month)
	}

	if c := NewCalendar(2030, time.May, 0, 420); c.Year != 2026 || c.Month != time.November {
		t.Errorf("clamped late month: %d %s", c.Year, c.Month)
	}

	if c := CalendarFor(1, 420); c.Year != 2018 || c.Month != time.November || c.Selected != 1 {
		t.Errorf("week 1 month: %+v", c)
	}

	if y, m, ok := ParseMonth("2020-02"); !ok || y != 2020 || m != time.February {
		t.Errorf("ParseMonth = %d %s %v", y, m, ok)
	}

	if _, _, ok := ParseMonth("nope"); ok {
		t.Error("ParseMonth accepted nope")
	}

	if CalendarURL(2026, 13, 5) != "/calendar?month=2027-01&week=5" {
		t.Errorf("CalendarURL wraps the year: %q", CalendarURL(2026, 13, 5))
	}
}

func TestPagesRender(t *testing.T) {
	v := NewBoardView(testBoard(), "https://bingo.keyforge.cards")

	var buf bytes.Buffer

	nav := WeekNav{Week: 420, Current: 421, Start: board.WeekStart(420)}
	if err := BoardPage(
		v,
		nav,
		CalendarFor(420, 421),
		"https://bingo.keyforge.cards",
		Canonical("/week/420", nil),
	).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	page := buf.String()
	for _, want := range []string{
		"Week 420 · Nov 23, 2026",
		`href="/week/421"`,
		`class="button primary" href="/">This week`,
		`<span>The Abyssal</span>`,
		`<img class="logo"`,
		`<span>Bingo</span>`,
		`bingo.state(&#34;w420&#34;`,
		`<svg class="qr"`,
		`class="print-keys"`,
		"@dmikalova",
		`id="calendar"`,
		`class="cal-row selected"`,
		`href="/favicon.svg"`,
		`max="100"`,
		`<link rel="canonical" href="https://bingo.keyforge.cards/week/420">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("board page lacks %q", want)
		}
	}

	buf.Reset()

	if err := BoardPage(
		v,
		WeekNav{Current: 421},
		CalendarFor(0, 421),
		"",
		"",
	).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("Pick a week</span>")) {
		t.Error("random board page lacks its week picker label")
	}

	buf.Reset()

	if err := PrintPage(7, "portrait", "", "").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("size: portrait")) ||
		!bytes.Contains(buf.Bytes(), []byte("Making 7 boards")) ||
		!bytes.Contains(buf.Bytes(), []byte(`data-init="@post('/print')"`)) {
		t.Errorf("print page is wrong: %s", buf.String())
	}

	buf.Reset()

	if err := PrintSheets(
		[][]BoardView{{v, v}, {v}},
	).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	if bytes.Count(buf.Bytes(), []byte(`class="print-board"`)) != 3 ||
		bytes.Contains(buf.Bytes(), []byte("Track this board")) ||
		bytes.Contains(buf.Bytes(), []byte(`loading="lazy"`)) {
		t.Error("print sheets are wrong")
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

// TestSpotTextIsNotDatastarCode pins the fixes for the console errors on every
// board. data-text is a Datastar attribute that runs its value as code, so a
// cell keeps its spot in data-spot-* attributes, which Datastar ignores. And
// templ must not replace the sheet image expression as an unsafe URL.
func TestSpotTextIsNotDatastarCode(t *testing.T) {
	v := NewBoardView(testBoard(), "https://bingo.keyforge.cards")

	var buf bytes.Buffer

	nav := WeekNav{Week: 420, Current: 421, Start: board.WeekStart(420)}
	if err := BoardPage(v, nav, CalendarFor(420, 421), "https://bingo.keyforge.cards", "").
		Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	page := buf.String()

	if strings.Contains(page, "TemplFailedSanitizationURL") {
		t.Error("templ replaced a Datastar expression as an unsafe URL")
	}

	for _, c := range v.Cells {
		if c.Text == "" {
			continue
		}

		attr := `="` + template.HTMLEscapeString(c.Text) + `"`
		if strings.Contains(page, "data-text"+attr) ||
			strings.Contains(page, "data-bg"+attr) {
			t.Errorf("cell %d puts its text in a Datastar attribute", c.Index)
		}

		if !strings.Contains(page, "data-spot-text"+attr) {
			t.Errorf("cell %d has no data-spot-text", c.Index)
		}
	}
}
