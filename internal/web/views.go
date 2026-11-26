package web

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

// maxKeys is the number of lines on a board, so the most keys a board can
// forge.
const maxKeys = 2*board.Size + 2

// MaxPrint is the most boards one print request makes.
const MaxPrint = 40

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
	ID    string
	Title string
	Logo  string
	Cells []Cell
	Keys  []Key
	// Initial has a "1" for each free cell and a "0" for the others.
	Initial string
	// URL is the board's full address, for the QR code.
	URL string
}

// WeekNav is the week navigation on the board page. Week is 0 for a random
// board.
type WeekNav struct {
	Week    int
	Current int
	Start   time.Time
}

// Label names the week, for example "Week 420 · Nov 23, 2026".
func (n WeekNav) Label() string {
	return fmt.Sprintf("Week %d · %s", n.Week, n.Start.Format("Jan 2, 2006"))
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
	if n.Week >= n.Current {
		return ""
	}

	return WeekURL(n.Week + 1)
}

// DateValue is the week's Monday, for the date picker.
func (n WeekNav) DateValue() string { return n.Start.Format(time.DateOnly) }

// MinDate is the first date the picker allows.
func (n WeekNav) MinDate() string { return board.Epoch.Format(time.DateOnly) }

// MaxDate is the last date the picker allows: the end of the current week.
func (n WeekNav) MaxDate() string {
	return board.WeekStart(n.Current).AddDate(0, 0, 6).Format(time.DateOnly)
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

// NewBoardView prepares b for rendering. base is the site's scheme and host.
func NewBoardView(b board.Board, base string) BoardView {
	v := BoardView{
		ID:    b.ID,
		Title: b.Layout.Title(),
		Logo:  Asset("img/logo/" + b.Layout.Logo + ".webp"),
		Cells: make([]Cell, board.Cells),
		Keys:  make([]Key, maxKeys),
		URL:   strings.TrimSuffix(base, "/") + BoardURL(b),
	}

	initial := make([]byte, board.Cells)

	for i, id := range b.Layout.Spots {
		s, ok := spots.ByID(id)
		if !ok {
			s = spots.Spot{Text: "?", Difficulty: spots.Medium}
		}

		c := Cell{Index: i, Text: s.Text, Difficulty: s.Difficulty, Size: textSize(s.Text)}
		if s.Background != "" {
			c.Background = Asset("img/bg/" + s.Background + ".webp")
		}

		v.Cells[i] = c

		initial[i] = '0'
		if c.Free() {
			initial[i] = '1'
		}
	}

	v.Initial = string(initial)

	for i := range v.Keys {
		color := string(b.Layout.Keys[i%len(b.Layout.Keys)])
		v.Keys[i] = Key{
			Index:    i,
			Forged:   Asset("img/key/" + color + "-forged.webp"),
			Unforged: Asset("img/key/" + color + "-unforged.webp"),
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
	sheetBgExpr   = "$_sheet >= 0 ? (bingo.cell($_sheet).bg || '') : ''"
	sheetHasBg    = "$_sheet >= 0 && !!bingo.cell($_sheet).bg"
	sheetFreeExpr = "$_sheet >= 0 && $_initial[$_sheet] === '1'"
	sheetMarkExpr = "$_marks = bingo.toggle($_marks, $_initial, $_sheet); $_sheet = -1"
	sheetLabel    = "$_sheet >= 0 && $_marks[$_sheet] === '1' ? 'Unmark' : 'Mark'"
	sheetClose    = "$_sheet = -1"
	keysTextExpr  = "$_lines === 1 ? '1 key forged' : $_lines + ' keys forged'"
	vaultClose    = "$_vault = false"
	resetExpr     = "confirm('Clear every mark on this board?') && ($_marks = $_initial, $_celebrated = false)"
)

// dialogOpen returns an expression that opens the dialog with id.
func dialogOpen(id string) string {
	return "document.getElementById(" + js(id) + ").showModal()"
}

// dialogClose returns an expression that closes the dialog with id.
func dialogClose(id string) string {
	return "document.getElementById(" + js(id) + ").close()"
}
