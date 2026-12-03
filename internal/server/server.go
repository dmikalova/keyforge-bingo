// Package server holds the HTTP routes of keyforge-bingo.
package server

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/discord"
	"github.com/dmikalova/keyforge-bingo/internal/localday"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
	"github.com/dmikalova/keyforge-bingo/internal/store"
	"github.com/dmikalova/keyforge-bingo/internal/web"
)

// Store is the part of store.Store the server uses.
type Store interface {
	Board(ctx context.Context, id string) (board.Board, error)
	ClaimWeek(ctx context.Context, week int, l board.Layout) (board.Board, error)
	CreateRandoms(ctx context.Context, boards []board.Board) error
	AddSuggestion(ctx context.Context, text, boardID string) (int64, error)
	MarkSuggestionSent(ctx context.Context, id int64) error
}

// Sender posts a message to Discord.
type Sender interface {
	Enabled() bool
	Send(ctx context.Context, m discord.Message) error
}

// Options configure a Server.
type Options struct {
	Store   Store
	Discord Sender
	Logger  *slog.Logger
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
}

// Limits on what one client can make. Each instance counts on its own.
const (
	// Random boards: a burst of 20, then one every 6 seconds.
	randomEvery = 6 * time.Second
	randomBurst = 20
	// Printed boards share the random-board bucket's rate but allow a full
	// print run in one burst.
	printBurst = web.MaxPrint * 2
	// Suggestions: a burst of 5, then one every 12 minutes.
	suggestEvery = 12 * time.Minute
	suggestBurst = 5

	maxSuggestion = 1000
	// idAttempts is how often a random board redraws a taken ID.
	idAttempts   = 3
	sendTimeout  = 15 * time.Second
	queryTimeout = 10 * time.Second
)

// Server serves the board pages.
type Server struct {
	store   Store
	discord Sender
	log     *slog.Logger
	now     func() time.Time

	random  *limiter
	print   *limiter
	suggest *limiter

	// weeks caches stored week boards. A stored board never changes.
	mu    sync.RWMutex
	weeks map[int]board.Board
}

// New returns a Server.
func New(o Options) *Server {
	s := &Server{
		store:   o.Store,
		discord: o.Discord,
		log:     o.Logger,
		now:     o.Now,
		random:  newLimiter(randomEvery, randomBurst),
		print:   newLimiter(randomEvery, printBurst),
		suggest: newLimiter(suggestEvery, suggestBurst),
		weeks:   map[int]board.Board{},
	}

	if s.now == nil {
		s.now = time.Now
	}

	if s.log == nil {
		s.log = slog.Default()
	}

	return s
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.thisWeek)
	mux.HandleFunc("GET /week", s.weekOfDate)
	mux.HandleFunc("GET /week/{n}", s.week)
	mux.HandleFunc("GET /b/{id}", s.randomBoard)
	mux.HandleFunc("POST /random", s.newRandom)
	mux.HandleFunc("GET /print", s.printPage)
	mux.HandleFunc("POST /print", s.printBoards)
	mux.HandleFunc("GET /calendar", s.calendar)
	mux.HandleFunc("GET /favicon.svg", favicon)
	mux.Handle("GET /robots.txt", robots.Handler(robots.Sitemap(web.Origin+sitemap.Path)))

	maps := sitemap.Handler(sitemap.Static(sitemap.URL{Loc: web.Canonical("/", nil)}))
	mux.Handle("GET "+sitemap.Path, maps)
	mux.Handle("GET "+sitemap.PartPattern, maps)
	mux.HandleFunc("POST /suggest", s.suggestion)
	mux.Handle("GET /static/", web.StaticHandler())
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok")
	})

	return limit(compress.Wrap(securityHeaders(mux), compress.Default))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// thisWeek serves the player's current week.
func (s *Server) thisWeek(w http.ResponseWriter, r *http.Request) {
	s.serveWeek(w, r, s.currentWeek(r))
}

// currentWeek is the player's week: the week that holds the date in the zone
// that the tz cookie names, or the UTC date without the cookie. The week still
// runs Monday to Sunday by date, so it changes at the player's Monday
// midnight.
func (s *Server) currentWeek(r *http.Request) int {
	return board.WeekOf(localday.Today(s.now(), localday.Zone(r)))
}

// latestWeek is the last week that has started somewhere on Earth: the week
// of the date at UTC+14. A later week is refused, so no one sees its board
// early.
func (s *Server) latestWeek() int { return board.WeekOf(localday.Latest(s.now())) }

// varyByZone marks a response that depends on the tz cookie, so no cache
// gives one player's week to another.
func varyByZone(w http.ResponseWriter) { w.Header().Add("Vary", "Cookie") }

func (s *Server) week(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 || n > s.latestWeek() {
		http.NotFound(w, r)

		return
	}

	s.serveWeek(w, r, n)
}

// weekOfDate redirects the date picker's ?date=YYYY-MM-DD to that week.
func (s *Server) weekOfDate(w http.ResponseWriter, r *http.Request) {
	d, err := time.Parse(time.DateOnly, r.URL.Query().Get("date"))
	n := board.WeekOf(d)

	if err != nil || n < 1 {
		http.Redirect(w, r, "/", http.StatusSeeOther)

		return
	}

	n = min(n, s.currentWeek(r))
	http.Redirect(w, r, web.WeekURL(n), http.StatusSeeOther)
}

func (s *Server) serveWeek(w http.ResponseWriter, r *http.Request, n int) {
	b, err := s.weekBoard(r.Context(), n)
	if err != nil {
		s.fail(w, "load a week's board", err, "week", n)

		return
	}

	nav := web.WeekNav{Week: n, Current: s.currentWeek(r), Start: board.WeekStart(n)}

	// The current week's page changes at the week's end, so it is not cached.
	// Each page marks the player's week, so it varies with the tz cookie.
	w.Header().Set("Cache-Control", "no-cache")
	varyByZone(w)
	s.render(
		w,
		r,
		web.BoardPage(
			web.NewBoardView(b, baseURL(r)),
			nav,
			web.CalendarFor(n, nav.Current),
			baseURL(r),
			web.Canonical(r.URL.Path, nil),
		),
	)
}

// weekBoard returns week n's board. The first request for a week lays out
// a board and stores it; every later request reads the stored one.
func (s *Server) weekBoard(ctx context.Context, n int) (board.Board, error) {
	s.mu.RLock()
	b, ok := s.weeks[n]
	s.mu.RUnlock()

	if ok {
		return b, nil
	}

	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	b, err := s.store.Board(ctx, board.WeekID(n))
	if errors.Is(err, store.ErrNotFound) {
		var l board.Layout

		l, err = board.Generate(newRNG(), spots.Active())
		if err != nil {
			return board.Board{}, err
		}

		b, err = s.store.ClaimWeek(ctx, n, l)
	}

	if err != nil {
		return board.Board{}, err
	}

	s.mu.Lock()
	s.weeks[n] = b
	s.mu.Unlock()

	return b, nil
}

func (s *Server) randomBoard(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !board.ValidRandomID(id) {
		http.NotFound(w, r)

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()

	b, err := s.store.Board(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)

		return
	}

	if err != nil {
		s.fail(w, "load a random board", err, "id", id)

		return
	}

	current := s.currentWeek(r)
	nav := web.WeekNav{Current: current}

	varyByZone(w)
	s.render(
		w,
		r,
		web.BoardPage(
			web.NewBoardView(b, baseURL(r)),
			nav,
			web.CalendarFor(0, current),
			baseURL(r),
			web.Canonical(r.URL.Path, nil),
		),
	)
}

// calendar answers the week picker's month buttons with that month.
func (s *Server) calendar(w http.ResponseWriter, r *http.Request) {
	current := s.currentWeek(r)
	varyByZone(w)

	cal := web.CalendarFor(0, current)
	if year, month, ok := web.ParseMonth(r.URL.Query().Get("month")); ok {
		selected, _ := strconv.Atoi(r.URL.Query().Get("week"))
		cal = web.NewCalendar(year, month, max(selected, 0), current)
	}

	s.patch(datastar.NewSSE(w, r), web.Calendar(cal))
}

// newRandom sends the player to the board of a random week, from the first
// week to the player's week.
func (s *Server) newRandom(w http.ResponseWriter, r *http.Request) {
	if !s.random.allow(clientIP(r), 1, s.now()) {
		http.Error(
			w,
			"Too many random boards. Wait a minute and try again.",
			http.StatusTooManyRequests,
		)

		return
	}

	http.Redirect(w, r, web.WeekURL(randomWeek(s.currentWeek(r))), http.StatusSeeOther)
}

// randomWeek picks a week from week 1, the first week with a board, to
// current, the player's week. Each week has the same chance.
func randomWeek(current int) int {
	return 1 + newRNG().IntN(max(current, 1))
}

// makeRandoms lays out and stores n new random boards in one batch. If an ID
// is taken, the batch stores nothing, so it draws new IDs and tries again.
func (s *Server) makeRandoms(ctx context.Context, n int) ([]board.Board, error) {
	boards := make([]board.Board, n)

	for i := range boards {
		l, err := board.Generate(newRNG(), spots.Active())
		if err != nil {
			return nil, err
		}

		boards[i].Layout = l
	}

	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var err error

	for range idAttempts {
		for i := range boards {
			boards[i].ID = board.NewID()
		}

		err = s.store.CreateRandoms(ctx, boards)
		if err == nil {
			return boards, nil
		}

		if !errors.Is(err, store.ErrIDTaken) {
			return nil, err
		}
	}

	return nil, err
}

// printPage opens the print tab with a spinner. It makes no boards: the page
// asks for them with a POST once it loads.
func (s *Server) printPage(w http.ResponseWriter, r *http.Request) {
	count, err := strconv.Atoi(r.URL.Query().Get("count"))
	if err != nil || count < 1 || count > web.MaxPrint {
		http.Error(
			w,
			fmt.Sprintf("Choose from 1 to %d boards.", web.MaxPrint),
			http.StatusBadRequest,
		)

		return
	}

	layout := printLayout(r.URL.Query().Get("layout"))

	// The count and the layout pick the page content, so the canonical link
	// keeps them.
	canonical := web.Canonical(r.URL.Path, url.Values{
		"count":  {strconv.Itoa(count)},
		"layout": {layout},
	})

	s.render(w, r, web.PrintPage(count, layout, baseURL(r), canonical))
}

func printLayout(s string) string {
	if s == "portrait" {
		return s
	}

	return "landscape"
}

// printSignals are the Datastar signals the print page sends.
type printSignals struct {
	Count  int    `json:"count"`
	Layout string `json:"layout"`
}

// printBoards makes the print page's boards and patches them in place of the
// spinner, then prints once their images load.
func (s *Server) printBoards(w http.ResponseWriter, r *http.Request) {
	var in printSignals
	if err := datastar.ReadSignals(r, &in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)

		return
	}

	sse := datastar.NewSSE(w, r)

	if in.Count < 1 || in.Count > web.MaxPrint {
		s.patch(sse, web.PrintError(fmt.Sprintf("Choose from 1 to %d boards.", web.MaxPrint)))

		return
	}

	if !s.print.allow(clientIP(r), in.Count, s.now()) {
		s.patch(sse, web.PrintError("Too many boards. Wait a few minutes and try again."))

		return
	}

	boards, err := s.makeRandoms(r.Context(), in.Count)
	if err != nil {
		s.log.Error("make boards to print", "error", err, "count", in.Count)
		s.patch(sse, web.PrintError("Something went wrong. Try again in a moment."))

		return
	}

	perPage := 2
	if printLayout(in.Layout) == "portrait" {
		perPage = 1
	}

	base := baseURL(r)
	pages := make([][]web.BoardView, 0, (len(boards)+perPage-1)/perPage)

	for i, b := range boards {
		if i%perPage == 0 {
			pages = append(pages, nil)
		}

		pages[len(pages)-1] = append(pages[len(pages)-1], web.NewBoardView(b, base))
	}

	s.patch(sse, web.PrintSheets(pages))

	if err := sse.ExecuteScript("bingo.printWhenLoaded()"); err != nil {
		s.log.Warn("start the print", "error", err)
	}
}

// suggestSignals are the Datastar signals the suggestion form sends.
type suggestSignals struct {
	Suggestion string `json:"suggestion"`
	// Website is the honeypot. People never see it, so only bots fill it.
	Website string `json:"website"`
	Board   string `json:"board"`
}

func (s *Server) suggestion(w http.ResponseWriter, r *http.Request) {
	var in suggestSignals
	if err := datastar.ReadSignals(r, &in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)

		return
	}

	sse := datastar.NewSSE(w, r)
	text := strings.TrimSpace(in.Suggestion)

	switch {
	case in.Website != "":
		// Answer a bot as if it worked, so it learns nothing.
		s.patch(sse, web.SuggestThanks())

		return
	case text == "":
		s.patch(sse, web.SuggestForm("Write a suggestion first."))

		return
	case len([]rune(text)) > maxSuggestion:
		s.patch(sse, web.SuggestForm(fmt.Sprintf("Keep it under %d characters.", maxSuggestion)))

		return
	case !s.suggest.allow(clientIP(r), 1, s.now()):
		s.patch(sse, web.SuggestForm("That's a lot of suggestions! Try again later."))

		return
	}

	boardID := in.Board
	if boardID != "" && !board.ValidRandomID(boardID) && !strings.HasPrefix(boardID, "w") {
		boardID = ""
	}

	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()

	id, err := s.store.AddSuggestion(ctx, text, boardID)
	if err != nil {
		s.log.Error("store a suggestion", "error", err)
		s.patch(sse, web.SuggestForm("Something went wrong. Try again later."))

		return
	}

	s.sendSuggestion(r.Context(), id, text, boardID, baseURL(r))
	s.patch(sse, web.SuggestThanks())
}

// sendSuggestion posts a stored suggestion to Discord. A failure is logged
// and nothing more: the suggestion is already safe in the database.
func (s *Server) sendSuggestion(ctx context.Context, id int64, text, boardID, base string) {
	if s.discord == nil || !s.discord.Enabled() {
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()

	boardLink := ""
	if boardID != "" {
		boardLink = base + boardPath(boardID)
	}

	err := s.discord.Send(ctx, discord.Message{
		Title:  "Bingo suggestion #" + strconv.FormatInt(id, 10),
		Body:   text,
		Fields: []discord.Field{{Name: "Board", Value: boardLink}},
	})
	if err != nil {
		s.log.Error("send a suggestion to Discord", "error", err, "suggestion", id)

		return
	}

	if err := s.store.MarkSuggestionSent(ctx, id); err != nil {
		s.log.Error("mark a suggestion sent", "error", err, "suggestion", id)
	}
}

func boardPath(id string) string {
	if n, ok := strings.CutPrefix(id, "w"); ok {
		return "/week/" + n
	}

	return "/b/" + id
}

func (s *Server) patch(sse *datastar.ServerSentEventGenerator, c templ.Component) {
	if err := sse.PatchElementTempl(c); err != nil {
		s.log.Warn("patch the suggestion form", "error", err)
	}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error("render a page", "error", err, "path", r.URL.Path)
	}
}

func (s *Server) fail(w http.ResponseWriter, what string, err error, attrs ...any) {
	s.log.Error(what, append([]any{"error", err}, attrs...)...)
	http.Error(w, "Something went wrong. Try again in a moment.", http.StatusInternalServerError)
}

// baseURL is the scheme and host the client used. Cloud Run ends TLS in
// front of the service and says so in X-Forwarded-Proto.
func baseURL(r *http.Request) string {
	scheme := "https"
	if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
		scheme = p
	} else if r.TLS == nil && isLocal(r.Host) {
		scheme = "http"
	}

	return scheme + "://" + r.Host
}

func isLocal(host string) bool {
	return strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.0.0.1") ||
		strings.HasPrefix(host, "[::1]")
}

// newRNG returns a generator seeded from crypto/rand, so boards cannot be
// predicted.
func newRNG() *rand.Rand {
	var seed [16]byte

	_, _ = cryptorand.Read(seed[:]) // crypto/rand.Read never fails.

	return rand.New(
		rand.NewPCG(binary.LittleEndian.Uint64(seed[:8]), binary.LittleEndian.Uint64(seed[8:])),
	)
}

// favicon serves the key logo that every keyforge.cards site shares.
func favicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFileFS(w, r, web.Static, "img/favicon.svg")
}
