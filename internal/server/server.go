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
	"strconv"
	"sync"
	"time"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/feedback"
	"github.com/dmikalova/mklv-ui/httpx"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/dmikalova/mklv-ui/localday"
	"github.com/dmikalova/mklv-ui/ratelimit"
	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/dmikalova/keyforge-bingo/internal/board"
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

// Options configure a Server.
type Options struct {
	Store Store
	// Sender sends the feedback messages: on Cloud Run to the admin inbox,
	// with Discord as the fallback (feedback.NewSender). Nil or not enabled:
	// the messages are only stored.
	Sender feedback.Sender
	Logger *slog.Logger
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
	// PreviewImages loads the images of the week previews. Nil gets them
	// from the public bucket; tests set it.
	PreviewImages kfpreview.Images
}

// Limits on what one client can make. Each instance counts on its own.
const (
	// Random weeks: a burst of 20, then one every 6 seconds.
	randomEvery = 6 * time.Second
	randomBurst = 20
	// Printed boards share the random rate but allow a full print run in one
	// burst.
	printBurst = web.MaxPrint * 2
	// Feedback: a burst of 5, then one every 12 minutes.
	suggestEvery = 12 * time.Minute
	suggestBurst = 5
	// maxSuggestion is the longest message that the database takes.
	maxSuggestion = 1000

	// idAttempts is how often a random board redraws a taken ID.
	idAttempts   = 3
	queryTimeout = 10 * time.Second
)

// Server serves the board pages.
type Server struct {
	store    Store
	log      *slog.Logger
	now      func() time.Time
	feedback *feedback.Handler

	random *ratelimit.Bucket
	print  *ratelimit.Bucket

	// weeks caches stored week boards. A stored board never changes.
	mu    sync.RWMutex
	weeks map[int]board.Board

	// og draws the link preview of each week.
	og *weekPreviews
}

// New returns a Server.
func New(o Options) *Server {
	s := &Server{
		store:  o.Store,
		log:    o.Logger,
		now:    o.Now,
		random: ratelimit.NewBucket(randomEvery, randomBurst),
		print:  ratelimit.NewBucket(randomEvery, printBurst),
		weeks:  map[int]board.Board{},
		og:     newWeekPreviews(o.PreviewImages),
	}

	if s.now == nil {
		s.now = time.Now
	}

	if s.log == nil {
		s.log = slog.Default()
	}

	s.feedback = feedback.New(feedback.Config{
		Site:       "bingo.keyforge.cards",
		Identify:   signedIn(),
		Title:      "Bingo suggestion",
		Sender:     o.Sender,
		Store:      suggestions{o.Store},
		Describe:   describeBoard,
		MaxMessage: maxSuggestion,
		Every:      suggestEvery,
		Burst:      suggestBurst,
		Logger:     s.log,
		Now:        s.now,
	})

	return s
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.thisWeek)
	mux.HandleFunc("GET /week", s.weekOfDate)
	mux.HandleFunc("GET /week/{n}", s.week)
	mux.HandleFunc("GET /b/{id}", s.randomBoard)
	mux.HandleFunc("GET /random", s.newRandom)
	// Old pages post the Random board form.
	mux.HandleFunc("POST /random", s.newRandom)
	mux.HandleFunc("GET /print", s.printPage)
	mux.HandleFunc("POST /print", s.printBoards)
	// The calendar marks the local day of the player, so it varies with the tz
	// cookie.
	calendar := layout.MonthHandler(s.calendarHooks, s.today)
	mux.HandleFunc("GET /calendar", func(w http.ResponseWriter, r *http.Request) {
		localday.Vary(w)
		calendar.ServeHTTP(w, r)
	})
	mux.Handle("POST /api/feedback", s.feedback)
	mux.Handle("GET /favicon.svg", web.FaviconHandler())
	mux.Handle("GET /og.jpg", web.OGHandler())
	for _, p := range kfui.LiveTilePaths {
		mux.HandleFunc("GET "+p, s.handleTile)
	}
	mux.HandleFunc("GET /og/w/{file}", s.handleOGWeek)
	mux.Handle("GET /robots.txt", robots.Handler(robots.Sitemap(web.Origin+sitemap.Path)))

	maps := sitemap.Handler(sitemap.Static(sitemap.URL{Loc: web.Origin + "/"}))
	mux.Handle("GET "+sitemap.Path, maps)
	mux.Handle("GET "+sitemap.PartPattern, maps)
	mux.Handle("GET /static/", web.StaticHandler())
	// The site opts into the scope of the one installed app of keyforge.cards.
	// The landing page serves the only manifest. A bad app ID is a build error,
	// as in web.Site.
	if err := kfui.MountPWA(mux, kfui.Bingo); err != nil {
		panic(err)
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok")
	})

	// Every other path gets the 404 page: the board of this week with a notice.
	mux.HandleFunc("GET /", s.notFound)

	return ratelimit.Wrap(compress.Wrap(httpx.Headers(httpx.TrimSlash(mux)), compress.Default))
}

// today is the local date of the player: the date in the zone that the tz
// cookie names, or the UTC date without the cookie.
func (s *Server) today(r *http.Request) time.Time {
	return localday.Today(s.now(), localday.Zone(r))
}

// thisWeek serves the player's current week.
func (s *Server) thisWeek(w http.ResponseWriter, r *http.Request) {
	s.serveWeek(w, r, s.currentWeek(r))
}

// currentWeek is the player's week: the week that holds the local date of
// the player. The week runs Monday to Sunday by date, so it changes at the
// player's Monday midnight.
func (s *Server) currentWeek(r *http.Request) int { return board.WeekOf(s.today(r)) }

// latestWeek is the last week that has started somewhere on Earth: the week
// of the date at UTC+14. A later week is refused, so no one sees its board
// early.
func (s *Server) latestWeek() int { return board.WeekOf(localday.Latest(s.now())) }

// calendarHooks are the parts of the week picker for the player of r.
func (s *Server) calendarHooks(r *http.Request) layout.CalendarHooks {
	return web.CalendarHooks(s.currentWeek(r))
}

func (s *Server) week(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 || n > s.latestWeek() {
		s.notFound(w, r)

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

// nav returns the week navigation of week n, or of a random board if n is 0.
func (s *Server) nav(r *http.Request, n int) web.WeekNav {
	return web.WeekNav{
		Week:    n,
		Current: s.currentWeek(r),
		Start:   board.WeekStart(n),
		Today:   s.today(r),
	}
}

func (s *Server) serveWeek(w http.ResponseWriter, r *http.Request, n int) {
	b, err := s.weekBoard(r.Context(), n)
	if err != nil {
		s.fail(w, "load a week's board", err, "week", n)

		return
	}

	// The current week's page changes at the week's end, so it is not cached.
	// Each page marks the player's week, so it varies with the tz cookie.
	w.Header().Set("Cache-Control", "no-cache")
	localday.Vary(w)
	s.render(w, r, web.BoardPage(web.NewBoardView(b), s.nav(r, n), r.URL.Path))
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
		s.notFound(w, r)

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()

	b, err := s.store.Board(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r)

		return
	}

	if err != nil {
		s.fail(w, "load a random board", err, "id", id)

		return
	}

	localday.Vary(w)
	s.render(w, r, web.BoardPage(web.NewBoardView(b), s.nav(r, 0), r.URL.Path))
}

// newRandom sends the player to the board of a random week, from the first
// week to the player's week.
func (s *Server) newRandom(w http.ResponseWriter, r *http.Request) {
	if !s.random.Allow(ratelimit.ClientIP(r), 1, s.now()) {
		http.Error(
			w,
			"Too many random weeks. Wait a minute and try again.",
			http.StatusTooManyRequests,
		)

		return
	}

	w.Header().Set("Cache-Control", "no-store")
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

	s.render(w, r, web.PrintPage(count, layout))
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

	if !s.print.Allow(ratelimit.ClientIP(r), in.Count, s.now()) {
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

	pages := make([][]web.BoardView, 0, (len(boards)+perPage-1)/perPage)

	for i, b := range boards {
		if i%perPage == 0 {
			pages = append(pages, nil)
		}

		pages[len(pages)-1] = append(pages[len(pages)-1], web.NewBoardView(b))
	}

	s.patch(sse, web.PrintSheets(pages))

	if err := sse.ExecuteScript("bingo.printWhenLoaded()"); err != nil {
		s.log.Warn("start the print", "error", err)
	}
}

func (s *Server) patch(sse *datastar.ServerSentEventGenerator, c templ.Component) {
	if err := sse.PatchElementTempl(c); err != nil {
		s.log.Warn("patch an element", "error", err)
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

// newRNG returns a generator seeded from crypto/rand, so boards cannot be
// predicted.
func newRNG() *rand.Rand {
	var seed [16]byte

	_, _ = cryptorand.Read(seed[:]) // crypto/rand.Read never fails.

	return rand.New(
		rand.NewPCG(binary.LittleEndian.Uint64(seed[:8]), binary.LittleEndian.Uint64(seed[8:])),
	)
}

// notFound writes the 404 page: the board of this week with the "Page not
// found" notice, at the path that the reader asked for.
func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	layout.NotFoundView(http.HandlerFunc(s.thisWeek)).ServeHTTP(w, r)
}
