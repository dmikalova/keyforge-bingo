package board

import "time"

// Epoch is the start of week 1: Monday 2018-11-12 00:00 UTC, the week that
// KeyForge released (2018-11-15).
var Epoch = time.Date(2018, time.November, 12, 0, 0, 0, 0, time.UTC)

const weekLength = 7 * 24 * time.Hour

// WeekOf returns the week number that t falls in. Weeks start on Monday at
// 00:00 UTC. A time before Epoch is week 0, which has no board. To find the
// week of a calendar date, pass 00:00 UTC on that date: the server passes the
// player's local date, so a player's week starts at their Monday midnight.
func WeekOf(t time.Time) int {
	if t.Before(Epoch) {
		return 0
	}

	return int(t.Sub(Epoch)/weekLength) + 1
}

// WeekStart returns the Monday that starts week n.
func WeekStart(n int) time.Time {
	return Epoch.AddDate(0, 0, (n-1)*7)
}
