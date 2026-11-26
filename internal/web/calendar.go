package web

import (
	"fmt"
	"time"

	"github.com/dmikalova/keyforge-bingo/internal/board"
)

// CalendarView is one month of the week picker. Each row is a week, Monday to
// Sunday, and picking a row opens that week's board.
type CalendarView struct {
	Year  int
	Month time.Month
	// Selected is the week of the board on the page, or 0.
	Selected int
	Current  int
	Rows     []CalendarRow
	// Prev and Next are the URLs of the months either side, or empty at the
	// ends of the range.
	Prev, Next string
	Years      []int
}

// CalendarRow is one week of the month.
type CalendarRow struct {
	Week int
	Days [7]CalendarDay
	// Disabled weeks are before week 1 or after the current week.
	Disabled bool
}

// CalendarDay is one day in a row.
type CalendarDay struct {
	Day     int
	InMonth bool
}

// Months names the months for the month picker.
var Months = []time.Month{
	time.January, time.February, time.March, time.April, time.May, time.June,
	time.July, time.August, time.September, time.October, time.November, time.December,
}

// monthIndex counts months from year 0, so two months compare as integers.
func monthIndex(year int, month time.Month) int { return year*12 + int(month) - 1 }

// calendarRange is the first and last month the picker shows: the month of
// week 1, and the month of the current week's Sunday.
func calendarRange(current int) (first, last int) {
	end := board.WeekStart(current).AddDate(0, 0, 6)

	return monthIndex(board.Epoch.Year(), board.Epoch.Month()), monthIndex(end.Year(), end.Month())
}

// NewCalendar returns the picker for a month, clamped to the weeks that have
// boards.
func NewCalendar(year int, month time.Month, selected, current int) CalendarView {
	first, last := calendarRange(current)
	i := min(last, max(first, monthIndex(year, month)))
	year, month = i/12, time.Month(i%12+1)

	v := CalendarView{Year: year, Month: month, Selected: selected, Current: current}

	if i > first {
		v.Prev = CalendarURL(year, month-1, selected)
	}

	if i < last {
		v.Next = CalendarURL(year, month+1, selected)
	}

	for y := first / 12; y <= last/12; y++ {
		v.Years = append(v.Years, y)
	}

	firstDay := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	lastDay := firstDay.AddDate(0, 1, -1)
	// Back up to the Monday on or before the 1st.
	start := firstDay.AddDate(0, 0, -((int(firstDay.Weekday()) + 6) % 7))

	for ; !start.After(lastDay); start = start.AddDate(0, 0, 7) {
		week := board.WeekOf(start)
		row := CalendarRow{Week: week, Disabled: week < 1 || week > current}

		for d := range row.Days {
			day := start.AddDate(0, 0, d)
			row.Days[d] = CalendarDay{Day: day.Day(), InMonth: day.Month() == month}
		}

		v.Rows = append(v.Rows, row)
	}

	return v
}

// CalendarFor returns the picker for the month that holds week's Monday, or
// the current week's month when week is 0.
func CalendarFor(week, current int) CalendarView {
	start := board.WeekStart(current)
	if week > 0 {
		start = board.WeekStart(week)
	}

	return NewCalendar(start.Year(), start.Month(), week, current)
}

// CalendarURL is the address that returns a month of the picker. month may be
// 0 or 13; time.Date normalizes it.
func CalendarURL(year int, month time.Month, selected int) string {
	t := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)

	return fmt.Sprintf("/calendar?month=%s&week=%d", t.Format("2006-01"), selected)
}

// ParseMonth reads a "2006-01" month. ok is false for anything else.
func ParseMonth(s string) (year int, month time.Month, ok bool) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return 0, 0, false
	}

	return t.Year(), t.Month(), true
}

// Calendar expressions.

func calendarGetExpr(url string) string { return "@get(" + js(url) + ")" }

// calendarPickExpr fetches the month that the month and year pickers name.
func calendarPickExpr(selected int) string {
	return fmt.Sprintf(
		"@get('/calendar?month=' + document.getElementById('cal-year').value + '-' + "+
			"document.getElementById('cal-month').value + '&week=%d')",
		selected,
	)
}

func weekStatusExpr(week int, status string) string {
	return fmt.Sprintf("bingo.status(%s) === %s", js(board.WeekID(week)), js(status))
}

// monthValue is a month as the month picker sends it: "01" to "12".
func monthValue(m time.Month) string { return fmt.Sprintf("%02d", int(m)) }
