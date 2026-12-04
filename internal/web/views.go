package web

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

// maxKeys is the number of lines on a board, so the most keys a board can
// forge.
const maxKeys = 2*board.Size + 2

// MaxPrint is the most boards one print request makes.
const MaxPrint = 100

// Cell is one square of a rendered board.
type Cell struct {
	Index      int
	Text       string
	Difficulty spots.Difficulty
	// Background is the image URL, or empty.
	Background string
	// Size is the text size class: "l" for short text, "m", or "s" for long
	// text.
	Size string
	// Peek is the URL of the card view of the card that a named card spot
	// names, from the gallery, or empty.
	Peek string
}

// PeekSections are the sections of the card view of a named card spot: the
// image, the name, the line and the gallery link.
const PeekSections = kfui.Compact

// peekAttrs are the attributes of a cell that names a card: a hover shows
// the card. A tap marks the cell, so the touch gesture is off, and the spot
// sheet has a Card button.
func (c Cell) peekAttrs() templ.Attributes {
	if c.Peek == "" {
		return nil
	}

	return templ.Attributes{"data-mk-peek": c.Peek, "data-mk-peek-touch": "none"}
}

// Free reports whether the cell is a free spot, which starts marked.
func (c Cell) Free() bool { return c.Difficulty == spots.Free }

// Key is one key slot under the board.
type Key struct {
	Index    int
	Forged   string
	Unforged string
}

// BoardView is everything the board page and the print page show for one
// board.
type BoardView struct {
	ID     string
	Title  string
	Prefix string
	Suffix string
	Logo   string
	Cells  []Cell
	Keys   []Key
	// Initial has a "1" for each free cell and a "0" for the others.
	Initial string
	// URL is the board's full address, for the QR code.
	URL string
}

// WeekNav is the week navigation on the board page. Week is 0 for a random
// board. Today is the local date of the player.
type WeekNav struct {
	Week    int
	Current int
	Start   time.Time
	Today   time.Time
}

// Label names the week on the calendar button, for example "Week 420".
func (n WeekNav) Label() string {
	if n.Week == 0 {
		return "Pick a week"
	}

	return fmt.Sprintf("Week %d", n.Week)
}

// Dates are the days of the week, for example "Nov 23 to Nov 29, 2026".
func (n WeekNav) Dates() string {
	end := n.Start.AddDate(0, 0, 6)
	if end.Year() != n.Start.Year() {
		return n.Start.Format("Jan 2, 2006") + " to " + end.Format("Jan 2, 2006")
	}

	return n.Start.Format("Jan 2") + " to " + end.Format("Jan 2, 2006")
}

// DateNav is the date navigation in the header: the weeks either side, the
// calendar, This week and Random week.
func (n WeekNav) DateNav() layout.DateNav {
	return layout.DateNav{
		Label:       n.Label(),
		Prev:        n.Prev(),
		Next:        n.Next(),
		Today:       "/",
		IsToday:     n.Week == n.Current,
		TodayLabel:  "This week",
		Random:      "/random",
		RandomLabel: "Random week",
		Calendar:    CalendarFor(n.Week, n.Current, n.Today),
		Legend:      legend,
	}
}

// Prev is the previous week's URL, or empty in week 1.
func (n WeekNav) Prev() string {
	if n.Week <= 1 {
		return ""
	}

	return WeekURL(n.Week - 1)
}

// Next is the next week's URL, or empty in the current week.
func (n WeekNav) Next() string {
	if n.Week == 0 || n.Week >= n.Current {
		return ""
	}

	return WeekURL(n.Week + 1)
}

// WeekURL is the address of week n's board.
func WeekURL(n int) string { return "/week/" + strconv.Itoa(n) }

// BoardURL is the path of a board.
func BoardURL(b board.Board) string {
	if b.Week > 0 {
		return WeekURL(b.Week)
	}

	return "/b/" + b.ID
}

// NewBoardView prepares b for rendering.
func NewBoardView(b board.Board) BoardView {
	v := BoardView{
		ID:     b.ID,
		Title:  b.Layout.Title(),
		Prefix: b.Layout.Prefix,
		Suffix: b.Layout.Suffix,
		Cells:  make([]Cell, board.Cells),
		Keys:   make([]Key, maxKeys),
		URL:    Origin + BoardURL(b),
	}

	v.Logo, _ = LogoURL(b.Layout.Logo)

	initial := make([]byte, board.Cells)

	for i, id := range b.Layout.Spots {
		s, ok := spots.ByID(id)
		if !ok {
			s = spots.Spot{Text: "?", Difficulty: spots.Medium}
		}

		c := Cell{Index: i, Text: s.Text, Difficulty: s.Difficulty, Size: textSize(s.Text)}
		if name, ok := strings.CutPrefix(s.Key, "card:"); ok {
			c.Peek = kfui.PeekURL(name, PeekSections)
		}

		if s.Background != "" {
			c.Background, _ = BackgroundURL(s.Background)
		}

		v.Cells[i] = c

		initial[i] = '0'
		if c.Free() {
			initial[i] = '1'
		}
	}

	v.Initial = string(initial)

	for i := range v.Keys {
		color := b.Layout.Keys[i%len(b.Layout.Keys)]
		v.Keys[i] = Key{
			Index:    i,
			Forged:   KeyURL(color, true),
			Unforged: KeyURL(color, false),
		}
	}

	return v
}

// textSize picks a text size class from the text's length.
func textSize(text string) string {
	switch n := len([]rune(text)); {
	case n <= 18:
		return "l"
	case n <= 36:
		return "m"
	default:
		return "s"
	}
}

// js quotes s as a JavaScript string literal for a Datastar expression.
func js(s string) string { return strconv.Quote(s) }

// Expressions for the board's Datastar attributes.

func stateExpr(v BoardView) string {
	return "bingo.state(" + js(v.ID) + ", " + js(v.Initial) + ")"
}

func markedExpr(i int) string { return fmt.Sprintf("$_marks[%d] === '1'", i) }

func cellClickExpr(i int) string {
	return fmt.Sprintf(
		"bingo.compact() ? $_sheet = %d : $_marks = bingo.toggle($_marks, $_initial, %d)",
		i, i,
	)
}

func openSheetExpr(i int) string { return fmt.Sprintf("$_sheet = %d", i) }

func keyShowExpr(i int) string { return fmt.Sprintf("%d < 3 || %d < $_lines", i, i) }

func keyForgedExpr(i int) string { return fmt.Sprintf("%d < $_lines", i) }

const (
	saveExpr      = "bingo.save($_id, $_marks, $_celebrated)"
	linesExpr     = "bingo.lines($_marks)"
	celebrateExpr = "if ($_lines >= 3 && !$_celebrated) { $_celebrated = true; $_vault = true }"
	sheetShowExpr = "$_sheet >= 0"
	sheetTextExpr = "$_sheet >= 0 ? bingo.cell($_sheet).text : ''"
	sheetDiffExpr = "$_sheet >= 0 ? bingo.cell($_sheet).difficulty : ''"
	// sheetBgExpr goes in data-attr:src. templ treats an attribute that ends in
	// src as a URL and replaces a value it does not trust, so the template marks
	// it with templ.SafeURL. The value is a Datastar expression, not a URL.
	sheetBgExpr   = "$_sheet >= 0 ? (bingo.cell($_sheet).bg || '') : ''"
	sheetHasBg    = "$_sheet >= 0 && !!bingo.cell($_sheet).bg"
	sheetFreeExpr = "$_sheet >= 0 && $_initial[$_sheet] === '1'"
	sheetMarkExpr = "$_marks = bingo.toggle($_marks, $_initial, $_sheet); $_sheet = -1"
	sheetLabel    = "$_sheet >= 0 && $_marks[$_sheet] === '1' ? 'Unmark' : 'Mark'"
	sheetClose    = "$_sheet = -1"
	// sheetHasCard shows the Card button of a named card spot, and
	// sheetCardExpr opens the card view (peek.js of mklv-ui).
	sheetHasCard  = "$_sheet >= 0 && !!bingo.cell($_sheet).peek"
	sheetCardExpr = "globalThis.mklvPeek?.open(bingo.cell($_sheet).peek)"
	keysTextExpr  = "$_lines === 1 ? '1 key forged' : $_lines + ' keys forged'"
	vaultClose    = "$_vault = false"
	resetExpr     = "confirm('Clear every mark on this board?') && ($_marks = $_initial, $_celebrated = false)"
)
