// Package board lays out a bingo board from the spot pool.
//
// The rules are the old bingo-generator rules. A board is 6x6. Each row has
// two easy, two medium, one hard and one free spot. Row n's free spot sits in
// column n, then the rows are shuffled. One board in twelve swaps one row's
// hard spot for an impossible one. Taking a spot removes every other spot of
// its category from the pool for that board.
//
// One change from the old rules: a pick takes a random category first, then a
// spot of that category. The old pick took any spot, so the large house
// matchup category was on every board.
package board

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

// Size is the width and height of a board.
const Size = 6

// Cells is the number of spots on a board.
const Cells = Size * Size

// impossibleOdds is the chance that a board has an impossible row: 1 in 12,
// as in the old generator.
const impossibleOdds = 12

// KeyColor is the color of a key token.
type KeyColor string

// The key colors.
const (
	Yellow KeyColor = "yellow"
	Red    KeyColor = "red"
	Blue   KeyColor = "blue"
)

// Logos are the KeyForge logo images a board title can show.
var Logos = []string{"kf-logo", "kf-logo-flat"}

// ErrPoolTooSmall means the pool ran out of a difficulty before the board was
// full. It points at spot data with too few spots, or too few categories, of
// one difficulty.
var ErrPoolTooSmall = errors.New("the spot pool is too small for a board")

// Layout is everything random about a board. A store keeps it, so a later
// change to the spot data does not change a board.
type Layout struct {
	// Spots holds spot IDs, row by row.
	Spots  [Cells]int
	Prefix string
	Suffix string
	Logo   string
	// Keys is the order in which keys take their colors. Key n has color
	// Keys[n % 3].
	Keys [3]KeyColor
}

// Title is the board's name, as the old generator printed it.
func (l Layout) Title() string { return "The " + l.Prefix + " " + l.Suffix }

// Generate lays out a new board from pool with rng.
func Generate(rng *rand.Rand, pool []spots.Spot) (Layout, error) {
	var l Layout

	g := generator{rng: rng}

	for _, s := range pool {
		if s.Difficulty == spots.Free {
			g.free = append(g.free, s)
		} else {
			g.pool = append(g.pool, s)
		}
	}

	if len(g.free) == 0 {
		return l, fmt.Errorf("%w: no free spots", ErrPoolTooSmall)
	}

	// The free spots are dealt like a deck, so a board repeats one only when
	// there are fewer free spots than rows.
	rng.Shuffle(len(g.free), func(i, j int) { g.free[i], g.free[j] = g.free[j], g.free[i] })

	impossibleRow := -1
	if rng.IntN(impossibleOdds) == 0 {
		impossibleRow = rng.IntN(Size)
	}

	rows := make([][]int, Size)

	for i := range rows {
		row, err := g.row(i, i == impossibleRow)
		if err != nil {
			return l, err
		}

		rows[i] = row
	}

	rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })

	copy(l.Spots[:], slices.Concat(rows...))

	l.Prefix = pick(rng, spots.TitlePrefixes)
	l.Suffix = pick(rng, spots.TitleSuffixes)
	l.Logo = pick(rng, Logos)
	l.Keys = [3]KeyColor{Yellow, Red, Blue}
	rng.Shuffle(len(l.Keys), func(i, j int) { l.Keys[i], l.Keys[j] = l.Keys[j], l.Keys[i] })

	return l, nil
}

type generator struct {
	rng  *rand.Rand
	pool []spots.Spot
	free []spots.Spot
	// dealt counts the free spots used so far.
	dealt int
}

// row builds row index: the five spots in a random order, with the free spot
// put in at column index.
func (g *generator) row(index int, impossible bool) ([]int, error) {
	last := spots.Hard
	if impossible {
		last = spots.Impossible
	}

	row := make([]int, 0, Size)

	for _, d := range []spots.Difficulty{spots.Easy, spots.Easy, spots.Medium, spots.Medium, last} {
		s, err := g.take(d)
		if err != nil {
			return nil, err
		}

		row = append(row, s.ID)
	}

	g.rng.Shuffle(len(row), func(i, j int) { row[i], row[j] = row[j], row[i] })

	free := g.free[g.dealt%len(g.free)]
	g.dealt++

	return slices.Insert(row, index, free.ID), nil
}

// take removes a random spot of difficulty d from the pool, along with every
// other spot of its category. It picks a category first, then a spot in that
// category, so a category with many spots is on no more boards than a
// category with few.
func (g *generator) take(d spots.Difficulty) (spots.Spot, error) {
	var categories []spots.Category

	for _, s := range g.pool {
		if s.Difficulty == d && !slices.Contains(categories, s.Category) {
			categories = append(categories, s.Category)
		}
	}

	if len(categories) == 0 {
		return spots.Spot{}, fmt.Errorf("%w: no %s spots left", ErrPoolTooSmall, d)
	}

	category := pick(g.rng, categories)

	var candidates []spots.Spot

	for _, s := range g.pool {
		if s.Difficulty == d && s.Category == category {
			candidates = append(candidates, s)
		}
	}

	s := pick(g.rng, candidates)

	g.pool = slices.DeleteFunc(g.pool, func(o spots.Spot) bool {
		return o.ID == s.ID || o.Category == s.Category
	})

	return s, nil
}

func pick[T any](rng *rand.Rand, from []T) T { return from[rng.IntN(len(from))] }
