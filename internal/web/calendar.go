package web

import (
	"time"

	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-bingo/internal/board"
)

// CalendarHooks are the parts of the week picker for a player whose week is
// current: the days from week 1 to the end of the current week. A day opens
// the board of its week. A row runs Monday to Sunday, as a week does, and
// the selected week is marked whole.
func CalendarHooks(current int) layout.CalendarHooks {
	return layout.CalendarHooks{
		First:     board.Epoch,
		Last:      board.WeekStart(current).AddDate(0, 0, 6),
		DayURL:    func(d time.Time) string { return WeekURL(board.WeekOf(d)) },
		MonthURL:  CalendarURL,
		WeekStart: time.Monday,
		Span:      7,
	}
}

// CalendarURL is the address that gives a month of the picker as HTML.
// month may be 0 or 13: it is normalized.
func CalendarURL(year int, month time.Month, selected time.Time) string {
	u := "/calendar?month=" + layout.MonthParam(year, month)
	if !selected.IsZero() {
		u += "&day=" + selected.Format(layout.DateLayout)
	}

	return u
}

// CalendarFor returns the picker for the month that holds the Monday of
// week, or the month of today when week is 0.
func CalendarFor(week, current int, today time.Time) layout.Calendar {
	var selected time.Time
	if week > 0 {
		selected = board.WeekStart(week)
	}

	return layout.CalendarFor(selected, today, CalendarHooks(current))
}

// legend tells what the status colors of the calendar mean.
var legend = []layout.Legend{
	{Status: "won", Label: "3+ keys"},
	{Status: "playing", Label: "In progress"},
}
