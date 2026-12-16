package server

import (
	"context"
	"image"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/preview"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
	"github.com/dmikalova/keyforge-bingo/internal/web"
)

const (
	// ogCacheSize is how many week previews the server keeps.
	ogCacheSize = 32
	// ogTimeout bounds one render, the image fetch included.
	ogTimeout = 15 * time.Second
	// cacheImmutable is the header of a week preview: a stored board never
	// changes.
	cacheImmutable = "public, max-age=31536000, immutable"
	// cacheShort is the header of the fallback, so a crawler tries again.
	cacheShort = "public, max-age=300"
)

// weekPreviews draws the link preview of each week and keeps it.
type weekPreviews struct {
	images kfpreview.Images
	cache  *preview.Cache

	mu   sync.Mutex
	last tileLayer
}

func newWeekPreviews(images kfpreview.Images) *weekPreviews {
	if images == nil {
		images = kfpreview.BucketImages(&http.Client{Timeout: ogTimeout})
	}

	return &weekPreviews{
		images: kfpreview.CachedImages(images),
		cache:  preview.NewCache(ogCacheSize),
	}
}

// cells returns the spots of a board, row by row, marked one spot away from
// a bingo. The marks depend only on the week.
func cells(b board.Board) []kfpreview.BoardCell {
	out := make([]kfpreview.BoardCell, len(b.Layout.Spots))
	for i, id := range b.Layout.Spots {
		if s, ok := spots.ByID(id); ok {
			out[i].Text = s.Text
			out[i].Free = s.Category == ""
		}
	}

	return kfpreview.OneAway(out, board.Size, uint64(b.Week))
}

// spec returns the spec of the preview of a week: the board of the week as
// the page shows it, one spot away from a bingo.
func (p *weekPreviews) spec(ctx context.Context, b board.Board) (preview.Spec, error) {
	app, _ := kfui.AppByID(kfui.Bingo)
	look := kfpreview.Looks[kfui.Bingo]
	look.Title = "Week " + strconv.Itoa(b.Week)
	look.Subtitle = web.WeekNav{Week: b.Week, Start: board.WeekStart(b.Week)}.Dates() +
		". " + b.Layout.Title() + "."

	st, err := kfpreview.PageBoardStyle()
	if err != nil {
		return preview.Spec{}, err
	}

	marked := cells(b)
	look.Draw = func([]image.Image) preview.Art { return kfpreview.Board(marked, board.Size, st) }

	return kfpreview.Spec(ctx, app, look, p.images)
}

// draw returns the JPEG of week n's board.
func (p *weekPreviews) draw(ctx context.Context, b board.Board) ([]byte, bool, error) {
	return p.cache.Get(strconv.Itoa(b.Week), func() ([]byte, bool, error) {
		spec, err := p.spec(ctx, b)
		if err != nil {
			return nil, false, err
		}

		img, err := preview.Render(spec, preview.OG)
		if err != nil {
			return nil, false, err
		}

		jpg, err := preview.JPEG(img, kfui.PreviewLimit)

		return jpg, err == nil, err
	})
}

// handleOGWeek serves the link preview of a week: /og/w/<n>.jpg, the board
// of the week one spot away from a bingo. A later week is refused, as its
// page is. If the image cannot be drawn, the site preview goes out with a
// short cache. A preview never answers 500.
func (s *Server) handleOGWeek(w http.ResponseWriter, r *http.Request) {
	num, ok := strings.CutSuffix(r.PathValue("file"), ".jpg")
	n, err := strconv.Atoi(num)

	if !ok || err != nil || n < 1 || n > s.latestWeek() {
		http.NotFound(w, r)

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), ogTimeout)
	defer cancel()

	var jpg []byte

	b, err := s.weekBoard(ctx, n)
	if err == nil {
		jpg, _, err = s.og.draw(ctx, b)
	}

	if err != nil {
		s.log.Warn("draw a week preview", "error", err, "week", n)
		s.ogFallback(w)

		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", cacheImmutable)
	_, _ = w.Write(jpg)
}

// ogFallback serves the Bingo preview of keyforge-ui with a short cache.
func (s *Server) ogFallback(w http.ResponseWriter) {
	b, err := fs.ReadFile(kfui.Previews(), "previews/"+kfui.Bingo+".jpg")
	if err != nil {
		http.Error(w, "no image", http.StatusServiceUnavailable)

		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", cacheShort)
	_, _ = w.Write(b)
}

// tileMaxAge returns the Cache-Control value of the live tile. The tile
// changes only with the board of the week, so it stays cached until the next
// week starts. The minimum keeps a request at the boundary from caching nothing.
func tileMaxAge(now time.Time) string {
	now = now.UTC()
	next := board.WeekStart(board.WeekOf(now) + 1)
	secs := max(int(next.Sub(now)/time.Second), minTileMaxAge)

	return "public, max-age=" + strconv.Itoa(secs)
}

const minTileMaxAge = 60

// tile returns the tile layer of week b: the picture and its mask. It keeps
// the layer of the last week that it drew.
func (p *weekPreviews) tile(ctx context.Context, b board.Board) (jpg, mask []byte, err error) {
	p.mu.Lock()
	t := p.last
	p.mu.Unlock()

	if t.week == b.Week && t.jpg != nil {
		return t.jpg, t.mask, nil
	}

	spec, err := p.spec(ctx, b)
	if err != nil {
		return nil, nil, err
	}

	jpg, mask, err = kfpreview.TileLayer(spec)
	if err != nil {
		return nil, nil, err
	}

	p.mu.Lock()
	p.last = tileLayer{week: b.Week, jpg: jpg, mask: mask}
	p.mu.Unlock()

	return jpg, mask, nil
}

// tileLayer is the tile picture and mask of a week.
type tileLayer struct {
	week      int
	jpg, mask []byte
}

// handleTile serves the live tile of the landing page: the board of the
// current week, /og/tile.jpg, and its mask, /og/tile.png. The landing page
// is on another host and uses the mask in CSS, so the answer allows any
// origin.
func (s *Server) handleTile(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), ogTimeout)
	defer cancel()

	var jpg, mask []byte

	now := s.now()

	b, err := s.weekBoard(ctx, board.WeekOf(now.UTC()))
	if err == nil {
		jpg, mask, err = s.og.tile(ctx, b)
	}

	if err != nil {
		s.log.Warn("draw the live tile", "error", err)
		http.Error(w, "no tile", http.StatusServiceUnavailable)

		return
	}

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", tileMaxAge(now))

	if strings.HasSuffix(r.URL.Path, ".png") {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(mask)

		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(jpg)
}
