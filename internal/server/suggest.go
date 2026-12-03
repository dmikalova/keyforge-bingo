package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/dmikalova/mklv-ui/feedback"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/web"
)

// suggestions stores the feedback messages in the suggestions table, with
// the board that the player was on. The feedback form sends the board ID in
// its data-board attribute.
type suggestions struct{ store Store }

// Add stores one message.
func (s suggestions) Add(ctx context.Context, m feedback.Submission) (int64, error) {
	return s.store.AddSuggestion(ctx, m.Message, boardOf(m))
}

// MarkSent records that Discord took message id.
func (s suggestions) MarkSent(ctx context.Context, id int64) error {
	return s.store.MarkSuggestionSent(ctx, id)
}

// boardOf returns the board ID of a message, or "" if it is not a board ID.
func boardOf(m feedback.Submission) string {
	id := strings.TrimSpace(m.Values["board"])
	if board.ValidRandomID(id) || validWeekID(id) {
		return id
	}

	return ""
}

// validWeekID reports whether id is the ID of a week's board, such as "w420".
func validWeekID(id string) bool {
	n, ok := strings.CutPrefix(id, "w")
	if !ok || n == "" || len(n) > 6 {
		return false
	}

	for _, c := range n {
		if c < '0' || c > '9' {
			return false
		}
	}

	return n[0] != '0'
}

// describeBoard adds the link of the board to the Discord message.
func describeBoard(_ *http.Request, m feedback.Submission) []feedback.Field {
	id := boardOf(m)
	if id == "" {
		return nil
	}

	return []feedback.Field{{Name: "Board", Value: web.Origin + boardPath(id)}}
}

// boardPath returns the path of a board ID.
func boardPath(id string) string {
	if n, ok := strings.CutPrefix(id, "w"); ok {
		return "/week/" + n
	}

	return "/b/" + id
}
