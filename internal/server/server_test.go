package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/feedback"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
	"github.com/dmikalova/keyforge-bingo/internal/store"
)

// fakeStore keeps boards and suggestions in memory.
type fakeStore struct {
	mu          sync.Mutex
	boards      map[string]board.Board
	suggestions []string
	sent        []int64
	claims      int
	fail        error
	taken       int // CreateRandoms reports a taken ID this many times.
}

func newFakeStore() *fakeStore { return &fakeStore{boards: map[string]board.Board{}} }

func (f *fakeStore) Board(_ context.Context, id string) (board.Board, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail != nil {
		return board.Board{}, f.fail
	}

	b, ok := f.boards[id]
	if !ok {
		return board.Board{}, store.ErrNotFound
	}

	return b, nil
}

func (f *fakeStore) ClaimWeek(_ context.Context, week int, l board.Layout) (board.Board, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.claims++

	id := board.WeekID(week)
	if _, ok := f.boards[id]; !ok {
		f.boards[id] = board.Board{ID: id, Week: week, Layout: l}
	}

	return f.boards[id], nil
}

func (f *fakeStore) CreateRandoms(_ context.Context, boards []board.Board) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail != nil {
		return f.fail
	}

	if f.taken > 0 {
		f.taken--

		return store.ErrIDTaken
	}

	for _, b := range boards {
		f.boards[b.ID] = b
	}

	return nil
}

func (f *fakeStore) AddSuggestion(_ context.Context, text, boardID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail != nil {
		return 0, f.fail
	}

	f.suggestions = append(f.suggestions, text+"|"+boardID)

	return int64(len(f.suggestions)), nil
}

func (f *fakeStore) MarkSuggestionSent(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.sent = append(f.sent, id)

	return nil
}

type fakeSender struct {
	enabled bool
	err     error
	got     []feedback.Message
}

func (s *fakeSender) Enabled() bool { return s.enabled }

func (s *fakeSender) Send(_ context.Context, m feedback.Message) error {
	s.got = append(s.got, m)

	return s.err
}

// now is a Wednesday in week 420.
var now = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

func newTest(t *testing.T) (*fakeStore, *fakeSender, http.Handler) {
	t.Helper()

	return newTestAt(t, now)
}

// newTestAt is newTest with the clock stopped at at.
func newTestAt(t *testing.T, at time.Time) (*fakeStore, *fakeSender, http.Handler) {
	t.Helper()

	fs := newFakeStore()
	sender := &fakeSender{enabled: true}
	s := New(Options{
		Store:  fs,
		Sender: sender,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    func() time.Time { return at },
		PreviewImages: func(context.Context, string) (image.Image, error) {
			return image.NewRGBA(image.Rect(0, 0, 40, 40)), nil
		},
	})

	return fs, sender, s.Handler()
}

func do(
	h http.Handler,
	method, target string,
	body io.Reader,
	headers ...string,
) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, body)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	return rec
}

func TestWeekPages(t *testing.T) {
	fs, _, h := newTest(t)

	rec := do(h, http.MethodGet, "/", nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("Week 420")) {
		t.Fatalf("GET / = %d", rec.Code)
	}

	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("security headers are missing")
	}

	// The second request reads the cache, not the store.
	_ = do(h, http.MethodGet, "/week/420", nil)

	if fs.claims != 1 {
		t.Errorf("%d claims for one week, want 1", fs.claims)
	}

	if rec := do(h, http.MethodGet, "/week/1", nil); rec.Code != http.StatusOK ||
		!bytes.Contains(rec.Body.Bytes(), []byte("Nov 12 to Nov 18, 2018")) {
		t.Errorf("GET /week/1 = %d", rec.Code)
	}

	for _, path := range []string{"/week/0", "/week/421", "/week/x"} {
		if rec := do(h, http.MethodGet, path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestWeekStoreFailure(t *testing.T) {
	fs, _, h := newTest(t)
	fs.fail = errors.New("down")

	if rec := do(h, http.MethodGet, "/", nil); rec.Code != http.StatusInternalServerError {
		t.Errorf("GET / with a broken store = %d", rec.Code)
	}
}

func TestWeekOfDate(t *testing.T) {
	_, _, h := newTest(t)

	cases := map[string]string{
		"/week?date=2018-11-15": "/week/1",
		"/week?date=2026-11-23": "/week/420",
		"/week?date=2030-01-01": "/week/420",
		"/week?date=2010-01-01": "/",
		"/week?date=nope":       "/",
	}

	for target, want := range cases {
		rec := do(h, http.MethodGet, target, nil)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
			t.Errorf(
				"GET %s = %d to %q, want %q",
				target,
				rec.Code,
				rec.Header().Get("Location"),
				want,
			)
		}
	}
}

// TestRandomWeek checks that "Random board" goes to the board of a week from
// week 1 to the player's week, and stores no new random board.
func TestRandomWeek(t *testing.T) {
	fs, _, h := newTest(t)
	current := board.WeekOf(now)

	for i := range randomBurst {
		rec := do(h, http.MethodPost, "/random", nil)
		loc := rec.Header().Get("Location")

		n, err := strconv.Atoi(strings.TrimPrefix(loc, "/week/"))
		if rec.Code != http.StatusSeeOther || err != nil || n < 1 || n > current {
			t.Fatalf(
				"POST /random %d = %d to %q, want a week from 1 to %d",
				i,
				rec.Code,
				loc,
				current,
			)
		}

		if rec := do(h, http.MethodGet, loc, nil); rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d", loc, rec.Code)
		}
	}

	for id, b := range fs.boards {
		if b.Week == 0 {
			t.Errorf("POST /random stored the random board %s", id)
		}
	}
}

func TestRandomWeekRange(t *testing.T) {
	seen := map[int]bool{}

	for range 2000 {
		n := randomWeek(4)
		if n < 1 || n > 4 {
			t.Fatalf("randomWeek(4) = %d", n)
		}

		seen[n] = true
	}

	if len(seen) != 4 {
		t.Errorf("randomWeek(4) gave only %v", seen)
	}

	// Before week 1 there is no board, so week 1 is the only choice.
	for _, current := range []int{-1, 0, 1} {
		if n := randomWeek(current); n != 1 {
			t.Errorf("randomWeek(%d) = %d, want 1", current, n)
		}
	}
}

func TestRandomBoardPage(t *testing.T) {
	fs, _, h := newTest(t)

	l, err := board.Generate(newRNG(), spots.Active())
	if err != nil {
		t.Fatal(err)
	}

	id := board.NewID()
	fs.boards[id] = board.Board{ID: id, Layout: l}
	loc := "/b/" + id

	if rec := do(h, http.MethodGet, loc, nil); rec.Code != http.StatusOK ||
		!bytes.Contains(rec.Body.Bytes(), []byte("Random board")) {
		t.Errorf("GET %s = %d", loc, rec.Code)
	}

	for _, path := range []string{"/b/abcdefgh", "/b/w420", "/b/x"} {
		if rec := do(h, http.MethodGet, path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}

	fs.fail = errors.New("down")

	if rec := do(h, http.MethodGet, loc, nil); rec.Code != http.StatusInternalServerError {
		t.Errorf("GET %s with a broken store = %d", loc, rec.Code)
	}
}

// TestRandomIDsRunOut checks the ID retry of the printed boards, which are
// the only new random boards.
func TestRandomIDsRunOut(t *testing.T) {
	fs, _, h := newTest(t)
	fs.taken = idAttempts - 1

	if out := printBoards(
		h,
		`{"count":1}`,
		"198.51.100.7",
	); !strings.Contains(
		out,
		`class="print-board"`,
	) {
		t.Errorf("print after %d taken IDs: %.300s", idAttempts-1, out)
	}

	fs.taken = idAttempts

	if out := printBoards(
		h,
		`{"count":1}`,
		"198.51.100.8",
	); !strings.Contains(
		out,
		"Something went wrong",
	) {
		t.Errorf("print with every ID taken: %.300s", out)
	}
}

func TestRandomRateLimit(t *testing.T) {
	_, _, h := newTest(t)

	for i := range randomBurst {
		if rec := do(h, http.MethodPost, "/random", nil); rec.Code != http.StatusSeeOther {
			t.Fatalf("request %d = %d", i, rec.Code)
		}
	}

	if rec := do(h, http.MethodPost, "/random", nil); rec.Code != http.StatusTooManyRequests {
		t.Errorf("request past the burst = %d, want 429", rec.Code)
	}

	// Another client has its own bucket.
	if rec := do(
		h,
		http.MethodPost,
		"/random",
		nil,
		"X-Forwarded-For",
		"203.0.113.9",
	); rec.Code != http.StatusSeeOther {
		t.Errorf("another client = %d", rec.Code)
	}
}

func printBoards(h http.Handler, body, ip string) string {
	rec := do(h, http.MethodPost, "/print", strings.NewReader(body),
		"Content-Type", "application/json", "X-Forwarded-For", ip)

	return rec.Body.String()
}

func TestPrint(t *testing.T) {
	fs, _, h := newTest(t)

	// The page opens with a spinner and stores nothing.
	rec := do(h, http.MethodGet, "/print?count=3&layout=portrait", nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("Making 3 boards")) ||
		!bytes.Contains(rec.Body.Bytes(), []byte("size: portrait")) || len(fs.boards) != 0 {
		t.Fatalf("GET /print = %d, %d boards stored", rec.Code, len(fs.boards))
	}

	if rec := do(
		h,
		http.MethodGet,
		"/print?count=2&layout=sideways",
		nil,
	); !bytes.Contains(
		rec.Body.Bytes(),
		[]byte("size: landscape"),
	) {
		t.Error("an unknown layout is not landscape")
	}

	for _, count := range []string{"0", "101", "x"} {
		if rec := do(
			h,
			http.MethodGet,
			"/print?count="+count,
			nil,
		); rec.Code != http.StatusBadRequest {
			t.Errorf("GET count %s = %d, want 400", count, rec.Code)
		}
	}

	// The page then posts for the boards.
	out := printBoards(h, `{"count":3,"layout":"landscape"}`, "198.51.100.1")
	if strings.Count(out, `class="print-board"`) != 3 ||
		strings.Count(out, `class="sheet-page"`) != 2 ||
		!strings.Contains(out, "bingo.printWhenLoaded()") ||
		len(fs.boards) != 3 {
		t.Fatalf("landscape print: %d boards stored, response %.300s", len(fs.boards), out)
	}

	out = printBoards(h, `{"count":2,"layout":"portrait"}`, "198.51.100.1")
	if strings.Count(out, `class="sheet-page"`) != 2 {
		t.Error("portrait print does not put one board on each page")
	}

	if out := printBoards(
		h,
		`{"count":101}`,
		"198.51.100.1",
	); !strings.Contains(
		out,
		"Choose from 1 to 100",
	) {
		t.Errorf("101 boards: %.200s", out)
	}

	if rec := do(
		h,
		http.MethodPost,
		"/print",
		strings.NewReader("{"),
		"Content-Type",
		"application/json",
	); rec.Code != http.StatusBadRequest {
		t.Errorf("bad JSON = %d", rec.Code)
	}

	// 5 boards so far; a burst of 200 allows one more full run, not two.
	if out := printBoards(
		h,
		`{"count":100}`,
		"198.51.100.1",
	); strings.Count(
		out,
		`class="print-board"`,
	) != 100 {
		t.Error("a full print run failed")
	}

	if out := printBoards(
		h,
		`{"count":100}`,
		"198.51.100.1",
	); !strings.Contains(
		out,
		"Too many boards",
	) {
		t.Errorf("print past the burst: %.200s", out)
	}

	fs.fail = errors.New("down")

	if out := printBoards(
		h,
		`{"count":1}`,
		"198.51.100.2",
	); !strings.Contains(
		out,
		"Something went wrong",
	) {
		t.Errorf("print with a broken store: %.200s", out)
	}
}

func TestCalendarRoute(t *testing.T) {
	_, _, h := newTest(t)

	rec := do(h, http.MethodGet, "/calendar?month=2019-02&day=2019-02-11", nil)
	body := rec.Body.String()

	for _, want := range []string{
		`<span class="mk-cal-title">February 2019</span>`,
		// Week 14 runs from Monday Feb 11 to Sunday Feb 17, 2019.
		`<a class="mk-day mk-selected" href="/week/14" data-mk-day="2019-02-17">17</a>`,
		`<a class="mk-day" href="/week/15" data-mk-day="2019-02-18">18</a>`,
	} {
		if rec.Code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("GET /calendar = %d, lacks %q", rec.Code, want)
		}
	}

	if rec := do(
		h,
		http.MethodGet,
		"/calendar?month=nope",
		nil,
	); rec.Code != http.StatusBadRequest {
		t.Errorf("GET /calendar with a bad month = %d, want 400", rec.Code)
	}
}

func TestFavicon(t *testing.T) {
	_, _, h := newTest(t)

	rec := do(h, http.MethodGet, "/favicon.svg", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "svg") {
		t.Errorf("GET /favicon.svg = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

// postFeedback posts the feedback form, as feedback.js of mklv-ui does.
func postFeedback(h http.Handler, body string, ip string) *httptest.ResponseRecorder {
	return do(h, http.MethodPost, "/api/feedback", strings.NewReader(body),
		"Content-Type", "application/json", "X-Forwarded-For", ip)
}

func TestSuggestions(t *testing.T) {
	fs, sender, h := newTest(t)

	rec := postFeedback(
		h,
		`{"message":"  play a deck  ","website":"","board":"w420",`+
			`"page":"https://bingo.keyforge.cards/week/420"}`,
		"198.51.100.1",
	)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("response = %d %s", rec.Code, rec.Body.String())
	}

	if len(fs.suggestions) != 1 || fs.suggestions[0] != "play a deck|w420" {
		t.Errorf("stored %v", fs.suggestions)
	}

	if len(sender.got) != 1 || sender.got[0].Title != "Bingo suggestion #1" ||
		!hasField(sender.got[0], "Board", "https://bingo.keyforge.cards/week/420") {
		t.Errorf("sent %+v", sender.got)
	}

	if len(fs.sent) != 1 {
		t.Errorf("marked sent %v", fs.sent)
	}

	// A bot that fills the honeypot gets a success, but nothing is stored.
	if rec := postFeedback(h, `{"message":"spam","website":"x"}`, "198.51.100.2"); rec.Code !=
		http.StatusNoContent || len(fs.suggestions) != 1 {
		t.Errorf("honeypot: %d, stored %v", rec.Code, fs.suggestions)
	}

	if rec := postFeedback(
		h,
		`{"message":"   "}`,
		"198.51.100.2",
	); rec.Code != http.StatusBadRequest ||
		!bytes.Contains(rec.Body.Bytes(), []byte("write 1 to 1000 characters")) {
		t.Errorf("empty: %d %s", rec.Code, rec.Body.String())
	}

	long := `{"message":"` + strings.Repeat("x", maxSuggestion+1) + `"}`
	if rec := postFeedback(h, long, "198.51.100.2"); rec.Code == http.StatusNoContent {
		t.Errorf("long: %d", rec.Code)
	}

	// A bad board ID is dropped, and a random board links to /b/.
	_ = postFeedback(h, `{"message":"a","board":"<script>"}`, "198.51.100.3")
	_ = postFeedback(h, `{"message":"b","board":"abcdefgh"}`, "198.51.100.3")

	if fs.suggestions[1] != "a|" || fs.suggestions[2] != "b|abcdefgh" ||
		!hasField(sender.got[2], "Board", "https://bingo.keyforge.cards/b/abcdefgh") {
		t.Errorf("board IDs: %v %+v", fs.suggestions, sender.got)
	}

	if rec := postFeedback(h, "{", "198.51.100.4"); rec.Code != http.StatusBadRequest {
		t.Errorf("bad JSON = %d", rec.Code)
	}
}

// hasField reports whether m has the field name with value.
func hasField(m feedback.Message, name, value string) bool {
	for _, f := range m.Fields {
		if f.Name == name && f.Value == value {
			return true
		}
	}

	return false
}

func TestSuggestionLimitsAndFailures(t *testing.T) {
	fs, sender, h := newTest(t)

	for range suggestBurst {
		_ = postFeedback(h, `{"message":"x"}`, "198.51.100.1")
	}

	if rec := postFeedback(
		h,
		`{"message":"x"}`,
		"198.51.100.1",
	); rec.Code != http.StatusTooManyRequests {
		t.Errorf("past the burst: %d", rec.Code)
	}

	// Discord fails: the suggestion is still stored, and the player gets a
	// success.
	sender.err = errors.New("discord down")
	before := len(fs.sent)
	stored := len(fs.suggestions)

	if rec := postFeedback(
		h,
		`{"message":"x"}`,
		"198.51.100.2",
	); rec.Code != http.StatusNoContent ||
		len(fs.sent) != before ||
		len(fs.suggestions) != stored+1 {
		t.Errorf("discord failure: %d, sent %v", rec.Code, fs.sent)
	}

	// Discord off: the suggestion is stored, and nothing is sent.
	sender.enabled = false
	calls := len(sender.got)

	if rec := postFeedback(
		h,
		`{"message":"x"}`,
		"198.51.100.3",
	); rec.Code != http.StatusNoContent ||
		len(sender.got) != calls {
		t.Errorf("a disabled sender: %d, %d calls", rec.Code, len(sender.got)-calls)
	}

	fs.fail = errors.New("down")

	if rec := postFeedback(h, `{"message":"x"}`, "198.51.100.4"); rec.Code < 500 {
		t.Errorf("store failure: %d", rec.Code)
	}
}

func TestHealthAndStatic(t *testing.T) {
	_, _, h := newTest(t)

	if rec := do(
		h,
		http.MethodGet,
		"/health",
		nil,
	); rec.Code != http.StatusOK ||
		rec.Body.String() != "ok" {
		t.Errorf("GET /health = %d %q", rec.Code, rec.Body.String())
	}

	if rec := do(h, http.MethodGet, "/static/js/bingo.js", nil); rec.Code != http.StatusOK {
		t.Errorf("GET bingo.js = %d", rec.Code)
	}
}

// TestWebAppOriginAssociation checks that the site joins the installed app of
// keyforge.cards and serves no manifest of its own.
func TestWebAppOriginAssociation(t *testing.T) {
	_, _, h := newTest(t)

	rec := do(h, http.MethodGet, "/.well-known/web-app-origin-association", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("association = %d", rec.Code)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("association Content-Type = %q", ct)
	}

	if c := rec.Header().Get("Set-Cookie"); c != "" {
		t.Errorf("association sets a cookie: %q", c)
	}

	var got map[string]map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("association JSON: %v", err)
	}

	want := map[string]map[string]string{"https://keyforge.cards/": {"scope": "/"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("association = %v, want %v", got, want)
	}

	if rec := do(h, http.MethodGet, "/manifest.webmanifest", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET /manifest.webmanifest = %d, want 404", rec.Code)
	}
}

// TestFrameRoutes checks the routes of the page frame: Random week as a link,
// the link preview image, the 404 page in the shell, and the security
// headers.
func TestFrameRoutes(t *testing.T) {
	_, _, h := newTest(t)

	rec := do(h, http.MethodGet, "/random", nil)
	if n, err := strconv.Atoi(
		strings.TrimPrefix(rec.Header().Get("Location"), "/week/"),
	); rec.Code !=
		http.StatusSeeOther || err != nil || n < 1 ||
		n > 420 {
		t.Errorf("GET /random = %d to %q", rec.Code, rec.Header().Get("Location"))
	}

	// The keyforge-ui preview is WebP. The old /og.jpg path still serves it.
	if rec := do(h, http.MethodGet, "/og.jpg", nil); rec.Code != http.StatusOK ||
		rec.Header().Get("Content-Type") != "image/webp" {
		t.Errorf("GET /og.jpg = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	for _, path := range []string{"/nope", "/week/0", "/b/abcdefgh"} {
		rec := do(h, http.MethodGet, path, nil)
		if rec.Code != http.StatusNotFound ||
			!bytes.Contains(rec.Body.Bytes(), []byte("Page not found")) ||
			!bytes.Contains(rec.Body.Bytes(), []byte(`id="mk-header"`)) {
			t.Errorf("GET %s = %d, no 404 page in the shell", path, rec.Code)
		}
	}

	// A trailing slash goes to the path without it.
	if rec := do(h, http.MethodGet, "/week/420/", nil); rec.Code != http.StatusMovedPermanently ||
		rec.Header().Get("Location") != "/week/420" {
		t.Errorf("GET /week/420/ = %d to %q", rec.Code, rec.Header().Get("Location"))
	}

	rec = do(h, http.MethodGet, "/", nil, "X-Forwarded-Proto", "https")
	if rec.Header().Get("Strict-Transport-Security") == "" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers %v", rec.Header())
	}

	// The board page and its QR codes name the production host, also on a
	// Cloud Run host.
	r := httptest.NewRequest(http.MethodGet, "/week/420", nil)
	r.Host = "keyforge-bingo-abc.a.run.app"

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if bytes.Contains(w.Body.Bytes(), []byte("a.run.app")) ||
		!bytes.Contains(
			w.Body.Bytes(),
			[]byte(`aria-label="QR code for https://bingo.keyforge.cards/week/420"`),
		) {
		t.Error("the board page names the request host")
	}
}

// TestWeekPreview checks the preview of a week: a JPEG with a long cache,
// and a 404 for a later week or a bad path.
func TestWeekPreview(t *testing.T) {
	_, _, h := newTest(t)
	week := board.WeekOf(now)

	for path, code := range map[string]int{
		"/og/w/1.jpg":                          http.StatusOK,
		"/og/w/" + strconv.Itoa(week) + ".jpg": http.StatusOK,
		"/og/w/0.jpg":                          http.StatusNotFound,
		"/og/w/99999.jpg":                      http.StatusNotFound,
		"/og/w/1.png":                          http.StatusNotFound,
	} {
		rec := do(h, http.MethodGet, path, nil)
		if rec.Code != code {
			t.Errorf("%s: %d, want %d", path, rec.Code, code)

			continue
		}

		if code == http.StatusOK && (rec.Header().Get("Content-Type") != "image/jpeg" ||
			!strings.Contains(rec.Header().Get("Cache-Control"), "immutable")) {
			t.Errorf(
				"%s: %s %s",
				path,
				rec.Header().Get("Content-Type"),
				rec.Header().Get("Cache-Control"),
			)
		}
	}
}

// TestLiveTile checks the live tile of the landing page: the picture and
// its mask of the current board, WebP at the new and the old paths, with
// CORS for the mask.
func TestLiveTile(t *testing.T) {
	_, _, h := newTest(t)

	for _, path := range kfui.LiveTilePaths {
		rec := do(h, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/webp" ||
			rec.Header().Get("Access-Control-Allow-Origin") != "*" || rec.Body.Len() < 100 {
			t.Errorf("%s: %d %s %q %d bytes", path, rec.Code, rec.Header().Get("Content-Type"),
				rec.Header().Get("Access-Control-Allow-Origin"), rec.Body.Len())
		}
	}
}
