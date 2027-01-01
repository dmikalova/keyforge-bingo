package web

import (
	"bytes"
	"context"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/mklv-ui/layout"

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

	v := NewBoardView(b)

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

	// The QR code of a board always has the production host.
	random := NewBoardView(board.Board{ID: "abcdefgh", Layout: b.Layout})
	if random.URL != "https://bingo.keyforge.cards/b/abcdefgh" {
		t.Errorf("random URL = %q", random.URL)
	}
}

// testNav is the week navigation of week n, with today in week current.
func testNav(n, current int) WeekNav {
	return WeekNav{
		Week:    n,
		Current: current,
		Start:   board.WeekStart(n),
		Today:   board.WeekStart(current).AddDate(0, 0, 2),
	}
}

func TestWeekNav(t *testing.T) {
	n := testNav(1, 420)
	if n.Prev() != "" || n.Next() != "/week/2" || n.Label() != "Week 1" ||
		n.Dates() != "Nov 12 to Nov 18, 2018" {
		t.Errorf(
			"week 1: prev %q next %q label %q dates %q",
			n.Prev(),
			n.Next(),
			n.Label(),
			n.Dates(),
		)
	}

	n = testNav(420, 420)
	if n.Prev() != "/week/419" || n.Next() != "" {
		t.Errorf("week 420: prev %q next %q", n.Prev(), n.Next())
	}

	d := n.DateNav()
	if !d.IsToday || d.Today != "/" || d.TodayLabel != "This week" || d.Random != "/random" ||
		d.RandomLabel != "Random week" || len(d.Legend) != 2 {
		t.Errorf("date nav %+v", d)
	}

	// A random board has no week: no steps, and This week is on.
	r := testNav(0, 420)
	if r.Prev() != "" || r.Next() != "" || r.Label() != "Pick a week" || r.DateNav().IsToday {
		t.Errorf("random board: %+v", r.DateNav())
	}

	// A week across a new year names both years.
	if got := testNav(8, 420).Dates(); got != "Dec 31, 2018 to Jan 6, 2019" {
		t.Errorf("week 8 dates %q", got)
	}
}

func TestCalendar(t *testing.T) {
	h := CalendarHooks(420)

	// Week 420 runs from Monday Nov 23 to Sunday Nov 29, 2026.
	if !h.First.Equal(board.Epoch) || h.Last.Format(layout.DateLayout) != "2026-11-29" ||
		h.WeekStart != time.Monday || h.Span != 7 {
		t.Errorf("hooks %+v", h)
	}

	// A day opens the board of its week.
	if got := h.DayURL(time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)); got != "/week/420" {
		t.Errorf("Nov 26 = %q", got)
	}

	c := CalendarFor(420, 420, board.WeekStart(420).AddDate(0, 0, 2))
	if c.Year != 2026 || c.Month != time.November || c.Next != "" ||
		c.Prev != "/calendar?month=2026-10&day=2026-11-23" {
		t.Errorf("calendar %d %s prev %q next %q", c.Year, c.Month, c.Prev, c.Next)
	}

	// November 2026 starts on a Sunday, so the first row from Monday has six
	// blank cells.
	if !c.Weeks[0][5].Blank || c.Weeks[0][6].Date.Day() != 1 {
		t.Errorf("first row %+v", c.Weeks[0])
	}

	if CalendarURL(2026, 13, time.Time{}) != "/calendar?month=2027-01" {
		t.Errorf("CalendarURL wraps the year: %q", CalendarURL(2026, 13, time.Time{}))
	}
}

func render(t *testing.T, c interface {
	Render(ctx context.Context, w io.Writer) error
},
) string {
	t.Helper()

	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	return buf.String()
}

func TestPagesRender(t *testing.T) {
	v := NewBoardView(testBoard())

	page := render(t, BoardPage(v, testNav(420, 421), "/week/420"))
	for _, want := range []string{
		"<title>Week 420 (Nov 23 to Nov 29, 2026) · KeyForge Bingo</title>",
		"The KeyForge bingo board of week 420, Nov 23 to Nov 29, 2026: The Abyssal Bingo.",
		`<a class="mk-icon-btn mk-next" href="/week/421"`,
		`<a class="mk-datenav-today" href="/" aria-label="This week">`,
		`<span>Week 420</span>`,
		`<span>The Abyssal</span>`,
		`<img class="logo"`,
		`width="640" height="315"`,
		`<span>Bingo</span>`,
		`bingo.state(&#34;w420&#34;`,
		`<svg class="qr"`,
		`class="print-keys"`,
		`Not endorsed by Ghost Galaxy.`,
		`<p class="mk-cal-legend">`,
		`data-mk-open="print"`,
		`data-board="w420"`,
		`max="100"`,
		`<link rel="canonical" href="https://bingo.keyforge.cards/week/420">`,
		`<meta property="og:url" content="https://bingo.keyforge.cards/week/420">`,
		`<meta property="og:image" content="https://bingo.keyforge.cards/og/w/420.jpg">`,
		`<meta name="twitter:image" content="https://bingo.keyforge.cards/og/w/420.jpg">`,
		`tz.js?v=`,
		`data-domain="keyforge.cards"`,
		`href="https://keyforge.cards/credits"`,
		`<script src="/static/js/bingo.js?v=`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("board page lacks %q", want)
		}
	}

	// One h1: the printed copies have the title as a div.
	if n := strings.Count(page, "<h1"); n != 1 {
		t.Errorf("board page has %d h1", n)
	}

	// bingo.js is deferred, and every image has its size.
	if !strings.Contains(page, `bingo.js?v=`) || strings.Contains(page, "<footer") {
		t.Error("board page has a footer or no bingo.js")
	}

	if i := strings.Index(
		page,
		"bingo.js?v=",
	); !strings.HasPrefix(
		page[i+len("bingo.js?v=")+10:],
		`" defer>`,
	) {
		t.Errorf("bingo.js is not deferred: %.40s", page[i:])
	}

	for _, img := range strings.Split(page, "<img")[1:] {
		tag, _, _ := strings.Cut(img, ">")
		if !strings.Contains(tag, "width=") || !strings.Contains(tag, "height=") {
			t.Errorf("an image has no size: <img%s>", tag)
		}
	}

	// The rules list has no notice: the About dialog has it.
	if strings.Contains(page, "Unofficial and not endorsed") {
		t.Error("the rules still have the Ghost Galaxy notice")
	}

	home := render(t, BoardPage(v, testNav(420, 420), "/"))
	if !strings.Contains(home, "<title>KeyForge Bingo</title>") ||
		!strings.Contains(home, `<button type="button" class="mk-datenav-today" disabled`) {
		t.Error("the home page has another title or an active This week button")
	}

	random := render(t, BoardPage(v, testNav(0, 421), "/b/abcdefgh"))
	if !strings.Contains(random, "<span>Pick a week</span>") ||
		!strings.Contains(random, "<title>The Abyssal Bingo · KeyForge Bingo</title>") {
		t.Error("random board page lacks its week picker label or title")
	}

	printPage := render(t, PrintPage(7, "portrait"))
	for _, want := range []string{
		"size: portrait",
		"Making 7 boards",
		`<main class="print-main" data-init="@post('/print')">`,
		`<link rel="canonical" href="https://bingo.keyforge.cards/print?count=7&amp;layout=portrait">`,
		"<h1>Print boards</h1>",
	} {
		if !strings.Contains(printPage, want) {
			t.Errorf("print page lacks %q", want)
		}
	}

	sheets := render(t, PrintSheets([][]BoardView{{v, v}, {v}}))
	if strings.Count(sheets, `class="print-board"`) != 3 ||
		strings.Contains(sheets, "<h1") ||
		strings.Contains(sheets, `loading="lazy"`) {
		t.Error("print sheets are wrong")
	}
}

func TestStaticHandler(t *testing.T) {
	h := StaticHandler()

	cases := []struct {
		url    string
		status int
		cache  string
	}{
		{Asset("css/app.css"), http.StatusOK, "public, max-age=31536000, immutable"},
		{"/static/css/app.css", http.StatusOK, "public, max-age=3600"},
		{"/static/css/app.css?v=old", http.StatusOK, "public, max-age=3600"},
		{"/static/nope.css", http.StatusNotFound, ""},
		{"/static/../site.go", http.StatusNotFound, ""},
		{Asset("mklv-ui/js/calendar.js"), http.StatusOK, "public, max-age=31536000, immutable"},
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

func TestQR(t *testing.T) {
	svg := qrSVG("https://bingo.keyforge.cards/b/abcdefgh")
	if !strings.HasPrefix(svg, `<svg class="qr"`) || !strings.Contains(svg, "M") {
		t.Errorf("qrSVG = %.80s", svg)
	}

	if qrSVG(strings.Repeat("x", 5000)) != "" {
		t.Error("qrSVG drew text too long for a QR code")
	}
}

// TestSpotTextIsNotDatastarCode pins the fixes for the console errors on every
// board. data-text is a Datastar attribute that runs its value as code, so a
// cell keeps its spot in data-spot-* attributes, which Datastar ignores. And
// templ must not replace the sheet image expression as an unsafe URL.
func TestSpotTextIsNotDatastarCode(t *testing.T) {
	v := NewBoardView(testBoard())

	var buf bytes.Buffer

	if err := BoardPage(v, testNav(420, 421), "/week/420").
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
