package board

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

func TestGenerateFollowsTheRules(t *testing.T) {
	impossibleBoards := 0

	for seed := range uint64(500) {
		l, err := Generate(rand.New(rand.NewPCG(seed, 0)), spots.Active())
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}

		if checkLayout(t, seed, l) {
			impossibleBoards++
		}
	}

	// 500 boards at 1 in 12 gives about 42. The bounds only catch a broken
	// chance, not bad luck.
	if impossibleBoards < 15 || impossibleBoards > 80 {
		t.Errorf("%d of 500 boards have an impossible row, want about 42", impossibleBoards)
	}
}

// checkLayout checks one board and reports whether it has an impossible row.
func checkLayout(t *testing.T, seed uint64, l Layout) bool {
	t.Helper()

	categories := map[spots.Category]int{}
	freeColumns := map[int]bool{}
	impossible := 0

	for r := range Size {
		counts := map[spots.Difficulty]int{}

		for c := range Size {
			s, ok := spots.ByID(l.Spots[r*Size+c])
			if !ok {
				t.Fatalf("seed %d: unknown spot %d", seed, l.Spots[r*Size+c])
			}

			counts[s.Difficulty]++

			if s.Difficulty == spots.Free {
				freeColumns[c] = true
			} else {
				categories[s.Category]++
			}
		}

		want := map[spots.Difficulty]int{spots.Free: 1, spots.Easy: 2, spots.Medium: 2}
		if counts[spots.Impossible] == 1 {
			want[spots.Impossible] = 1
			impossible++
		} else {
			want[spots.Hard] = 1
		}

		for d, n := range want {
			if counts[d] != n {
				t.Errorf("seed %d row %d: %d %s spots, want %d", seed, r, counts[d], d, n)
			}
		}
	}

	if len(freeColumns) != Size {
		t.Errorf("seed %d: free spots in columns %v, want one in each", seed, freeColumns)
	}

	for c, n := range categories {
		if n > 1 {
			t.Errorf("seed %d: category %s is on the board %d times", seed, c, n)
		}
	}

	if impossible > 1 {
		t.Errorf("seed %d: %d impossible rows", seed, impossible)
	}

	if l.Prefix == "" || l.Suffix == "" || l.Logo == "" {
		t.Errorf("seed %d: title or logo is empty: %+v", seed, l)
	}

	seen := map[KeyColor]bool{}
	for _, k := range l.Keys {
		seen[k] = true
	}

	if len(seen) != 3 {
		t.Errorf("seed %d: keys %v are not the three colors", seed, l.Keys)
	}

	return impossible == 1
}

func TestGenerateIsRepeatable(t *testing.T) {
	a, _ := Generate(rand.New(rand.NewPCG(7, 7)), spots.Active())
	b, _ := Generate(rand.New(rand.NewPCG(7, 7)), spots.Active())

	if a != b {
		t.Fatal("the same seed gave two boards")
	}
}

func TestGenerateReportsASmallPool(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))

	if _, err := Generate(rng, nil); !errors.Is(err, ErrPoolTooSmall) {
		t.Errorf("empty pool: err = %v", err)
	}

	pool := []spots.Spot{
		{ID: 1, Difficulty: spots.Free},
		{ID: 2, Difficulty: spots.Easy, Category: "a"},
	}
	if _, err := Generate(rng, pool); !errors.Is(err, ErrPoolTooSmall) {
		t.Errorf("tiny pool: err = %v", err)
	}
}

func TestTitle(t *testing.T) {
	l := Layout{Prefix: "Abyssal", Suffix: "Bingo"}
	if got := l.Title(); got != "The Abyssal Bingo" {
		t.Errorf("Title() = %q", got)
	}
}

func TestWeeks(t *testing.T) {
	cases := []struct {
		at   time.Time
		week int
	}{
		{time.Date(2018, 11, 11, 23, 59, 59, 0, time.UTC), 0},
		{Epoch, 1},
		{time.Date(2018, 11, 15, 12, 0, 0, 0, time.UTC), 1},
		{time.Date(2018, 11, 18, 23, 59, 59, 0, time.UTC), 1},
		{time.Date(2018, 11, 19, 0, 0, 0, 0, time.UTC), 2},
		{time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC), 420},
		// Sunday night in Seattle is already Monday in UTC.
		{time.Date(2026, 11, 29, 17, 0, 0, 0, time.FixedZone("PST", -8*3600)), 421},
	}

	for _, c := range cases {
		if got := WeekOf(c.at); got != c.week {
			t.Errorf("WeekOf(%s) = %d, want %d", c.at, got, c.week)
		}

		if c.week > 0 {
			start := WeekStart(c.week)
			if start.Weekday() != time.Monday || WeekOf(start) != c.week {
				t.Errorf("WeekStart(%d) = %s", c.week, start)
			}
		}
	}
}

func TestIDs(t *testing.T) {
	if WeekID(420) != "w420" {
		t.Errorf("WeekID(420) = %q", WeekID(420))
	}

	for range 1000 {
		id := NewID()
		if !ValidRandomID(id) {
			t.Fatalf("NewID() = %q is not valid", id)
		}
	}

	for _, bad := range []string{"", "w2345678", "abc", "abcdefg1", "ABCDEFGH", "w420"} {
		if ValidRandomID(bad) {
			t.Errorf("ValidRandomID(%q) = true", bad)
		}
	}
}

// A big category gets the same share of picks as a small one: take picks a
// category first, then a spot in it.
func TestTakeGivesEachCategoryAFairShare(t *testing.T) {
	var pool []spots.Spot

	for i := range 100 {
		pool = append(pool, spots.Spot{ID: i, Difficulty: spots.Medium, Category: "big"})
	}

	pool = append(pool,
		spots.Spot{ID: 100, Difficulty: spots.Medium, Category: "small-1"},
		spots.Spot{ID: 101, Difficulty: spots.Medium, Category: "small-2"},
		spots.Spot{ID: 102, Difficulty: spots.Medium, Category: "small-3"},
	)

	const draws = 4000

	big := 0

	for seed := range uint64(draws) {
		g := generator{rng: rand.New(rand.NewPCG(seed, 1)), pool: slices.Clone(pool)}

		s, err := g.take(spots.Medium)
		if err != nil {
			t.Fatal(err)
		}

		if s.Category == "big" {
			big++
		}
	}

	// The fair share is 1 in 4.
	if share := float64(big) / draws; share < 0.2 || share > 0.3 {
		t.Errorf("the big category got %.2f of the picks, want about 0.25", share)
	}
}
