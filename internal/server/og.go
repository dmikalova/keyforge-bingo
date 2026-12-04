package server

import (
	"context"
	"image"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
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
		}
	}

	return kfpreview.OneAway(out, board.Size, uint64(b.Week))
}

// draw returns the JPEG of week n's board.
func (p *weekPreviews) draw(ctx context.Context, b board.Board) ([]byte, bool, error) {
	return p.cache.Get(strconv.Itoa(b.Week), func() ([]byte, bool, error) {
		app, _ := kfui.AppByID(kfui.Bingo)
		look := kfpreview.Looks[kfui.Bingo]
		start := board.WeekStart(b.Week)
		look.Title = "Week " + strconv.Itoa(b.Week)
		look.Subtitle = web.WeekNav{
			Week:  b.Week,
			Start: start,
		}.Dates() + ". " + b.Layout.Title() + "."
		marked := cells(b)
		look.Draw = func(imgs []image.Image) preview.Art {
			return kfpreview.Board(marked, board.Size, imgs[0])
		}

		spec, err := kfpreview.Spec(ctx, app, look, p.images)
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
