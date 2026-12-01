// Package spots holds every bingo spot and the board title words.
//
// The data is a Go literal, so the compiler checks each difficulty and
// category. Stored boards refer to spots by ID, so an ID is permanent: never
// reuse or remove one. Set Retired to take a spot out of new boards.
//
// A person writes the spots in data.go. `mage spots:generate` writes the spots
// in generated.go from the keyforge-data card dataset.
package spots

import "slices"

// Difficulty is how hard a spot is to get in one event.
type Difficulty string

// The difficulties. A board row has two easy, two medium, one hard (or, on
// rare boards, impossible) and one free spot.
const (
	Free       Difficulty = "free"
	Easy       Difficulty = "easy"
	Medium     Difficulty = "medium"
	Hard       Difficulty = "hard"
	Impossible Difficulty = "impossible"
)

// Spot is one bingo square.
type Spot struct {
	// ID is permanent. Stored boards refer to it.
	ID         int
	Difficulty Difficulty
	// Category is empty only for free spots.
	Category Category
	// Background names a faded image (web.BackgroundURL): a shared
	// keyforge-data image, or an image only bingo has under
	// internal/web/static/img/bg. Empty means no image.
	Background string
	Text       string
	// Retired spots stay so old boards still render, but new boards never
	// pick them.
	Retired bool
	// Key names a generated spot, for example "house-matchup:brobnar:dis".
	// The generator keeps the ID of a key for all time. It is empty for a
	// hand-written spot.
	Key string
}

// all is every spot: the hand-written ones, then the generated ones.
var all = slices.Concat(handWritten, generated)

// byID indexes all once at start-up.
var byID = func() map[int]Spot {
	m := make(map[int]Spot, len(all))
	for _, s := range all {
		m[s.ID] = s
	}

	return m
}()

// All returns every spot, retired ones included. The caller must not modify
// the result.
func All() []Spot { return all }

// Active returns the spots that new boards may pick.
func Active() []Spot {
	out := make([]Spot, 0, len(all))

	for _, s := range all {
		if !s.Retired {
			out = append(out, s)
		}
	}

	return out
}

// ByID returns the spot with id, retired or not.
func ByID(id int) (Spot, bool) {
	s, ok := byID[id]

	return s, ok
}
