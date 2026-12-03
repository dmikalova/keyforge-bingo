package server

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// pageWeek returns the week number on the calendar button of a board page.
var pageWeek = regexp.MustCompile(`<span>Week (\d+)</span>`)

// currentRow finds the week of the calendar day marked as the player's today.
// selectedRow finds the week of the days that the calendar marks as the week
// of the page.
var selectedRow = regexp.MustCompile(`class="mk-day[^"]*\bmk-selected\b[^"]*" href="/week/(\d+)"`)

var currentRow = regexp.MustCompile(`class="mk-day[^"]*\bmk-today\b[^"]*" href="/week/(\d+)"`)

func cookie(tz string) []string {
	if tz == "" {
		return nil
	}

	return []string{"Cookie", "tz=" + tz}
}

// TestLocalWeek pins the player's week: the week that holds the date in the
// zone of the tz cookie, or the UTC date without a valid cookie.
func TestLocalWeek(t *testing.T) {
	// 11:00 UTC on Sunday 2026-11-29 is 01:00 on Monday in Kiritimati
	// (UTC+14), week 421, and 00:00 on Sunday in Pago Pago (UTC-11), week
	// 420.
	sunday := time.Date(2026, 11, 29, 11, 0, 0, 0, time.UTC)
	// 10:59 UTC on Monday is still Sunday in Pago Pago.
	monday := time.Date(2026, 11, 30, 10, 59, 0, 0, time.UTC)

	cases := []struct {
		name string
		at   time.Time
		tz   string
		want string
	}{
		{"no cookie, Sunday", sunday, "", "420"},
		{"zone ahead, Sunday", sunday, "Pacific/Kiritimati", "421"},
		{"zone behind, Sunday", sunday, "Pacific/Pago_Pago", "420"},
		{"invalid zone, Sunday", sunday, "Nowhere/Atlantis", "420"},
		{"zone name too long", sunday, "Pacific/" + strings.Repeat("K", 60), "420"},
		{"no cookie, Monday", monday, "", "421"},
		{"zone behind, Monday", monday, "Pacific/Pago_Pago", "420"},
		{"zone ahead, Monday", monday, "Pacific/Kiritimati", "421"},
	}

	for _, c := range cases {
		_, _, h := newTestAt(t, c.at)

		rec := do(h, http.MethodGet, "/", nil, cookie(c.tz)...)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: GET / = %d", c.name, rec.Code)
		}

		body := rec.Body.String()
		if m := pageWeek.FindStringSubmatch(body); m == nil || m[1] != c.want {
			t.Errorf("%s: GET / shows week %v, want %s", c.name, m, c.want)
		}

		if m := selectedRow.FindStringSubmatch(body); m == nil || m[1] != c.want {
			t.Errorf("%s: the calendar marks week %v, want %s", c.name, m, c.want)
		}

		if !strings.Contains(strings.Join(rec.Header().Values("Vary"), ", "), "Cookie") {
			t.Errorf(
				"%s: GET / Vary = %q, want Cookie",
				c.name,
				strings.Join(rec.Header().Values("Vary"), ", "),
			)
		}

		// The current week has no next link.
		if strings.Contains(body, `<a class="mk-icon-btn mk-next"`) {
			t.Errorf("%s: GET / has a next arrow", c.name)
		}

		// The month of the local day of the player shows today.
		loc, err := time.LoadLocation(c.tz)
		if err != nil || len(c.tz) > 64 {
			loc = time.UTC
		}

		month := c.at.In(loc).Format("2006-01")

		rec = do(h, http.MethodGet, "/calendar?month="+month, nil, cookie(c.tz)...)
		if m := currentRow.FindStringSubmatch(rec.Body.String()); m == nil || m[1] != c.want {
			t.Errorf("%s: /calendar marks week %v, want %s", c.name, m, c.want)
		}

		if !strings.Contains(strings.Join(rec.Header().Values("Vary"), ", "), "Cookie") {
			t.Errorf(
				"%s: /calendar Vary = %q, want Cookie",
				c.name,
				strings.Join(rec.Header().Values("Vary"), ", "),
			)
		}

		rec = do(h, http.MethodGet, "/week?date=2027-01-01", nil, cookie(c.tz)...)
		if got := rec.Header().Get("Location"); got != "/week/"+c.want {
			t.Errorf("%s: a future date redirects to %q, want /week/%s", c.name, got, c.want)
		}
	}
}

// TestLocalWeekKeepsTheBoard pins that a week's board does not depend on the
// zone that asks for it.
func TestLocalWeekKeepsTheBoard(t *testing.T) {
	sunday := time.Date(2026, 11, 29, 11, 0, 0, 0, time.UTC)
	fs, _, h := newTestAt(t, sunday)

	ahead := do(h, http.MethodGet, "/", nil, cookie("Pacific/Kiritimati")...)
	byNumber := do(h, http.MethodGet, "/week/421", nil)

	if ahead.Code != http.StatusOK || byNumber.Code != http.StatusOK {
		t.Fatalf("GET / = %d, GET /week/421 = %d", ahead.Code, byNumber.Code)
	}

	if fs.claims != 1 {
		t.Errorf("%d claims for week 421, want 1", fs.claims)
	}
}

// TestFutureWeekBoundary pins the future rule: a week opens when its Monday
// starts at UTC+14, at 10:00 UTC on Sunday. Every zone may then open it by
// number, and a later week stays refused.
func TestFutureWeekBoundary(t *testing.T) {
	cases := []struct {
		at   time.Time
		code int
	}{
		{time.Date(2026, 11, 29, 9, 59, 59, 0, time.UTC), http.StatusNotFound},
		{time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC), http.StatusOK},
	}

	for _, c := range cases {
		_, _, h := newTestAt(t, c.at)

		for _, tz := range []string{"", "Pacific/Pago_Pago", "Pacific/Kiritimati"} {
			if rec := do(h, http.MethodGet, "/week/421", nil, cookie(tz)...); rec.Code != c.code {
				t.Errorf("at %s with tz %q: /week/421 = %d, want %d", c.at, tz, rec.Code, c.code)
			}

			if rec := do(
				h,
				http.MethodGet,
				"/week/422",
				nil,
				cookie(tz)...); rec.Code != http.StatusNotFound {
				t.Errorf("at %s with tz %q: /week/422 = %d, want 404", c.at, tz, rec.Code)
			}
		}
	}
}
