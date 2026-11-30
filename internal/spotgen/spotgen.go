// Package spotgen makes spots from the keyforge-data card dataset.
//
// A family turns the dataset into candidates. Build gives each candidate an
// ID: the ID of the spot with the same key, or the ID of a hand-written spot
// with the same text and category, or the next free ID. A spot keeps its old
// background when the family gives none. A generated spot that no family
// makes any more stays, retired, because stored boards refer to it.
// `mage spots:generate` writes the result to internal/spots/generated.go.
package spotgen

import (
	"errors"
	"fmt"
	"slices"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

// Candidate is a spot that a family makes, before it has an ID.
type Candidate struct {
	// Key names the spot for all time, for example
	// "house-matchup:brobnar:dis".
	Key        string
	Difficulty spots.Difficulty
	Category   spots.Category
	Background string
	Text       string
}

// Result is the generated spots and what changed.
type Result struct {
	// Spots are every generated spot, retired ones included, by ID.
	Spots []spots.Spot
	// Adopted are the hand-written spots that are now generated. Remove them
	// from data.go.
	Adopted []int
	// Added, Changed, Retired and Revived are keys.
	Added   []string
	Changed []string
	Retired []string
	Revived []string
}

// ErrDuplicateKey means two candidates have the same key.
var ErrDuplicateKey = errors.New("two candidates have the same key")

// Build gives IDs to the candidates. existing is every spot now in the
// spots package.
func Build(candidates []Candidate, existing []spots.Spot) (Result, error) {
	var res Result

	byKey := map[string]spots.Spot{}
	handWritten := map[string]spots.Spot{}
	next := 1

	for _, s := range existing {
		next = max(next, s.ID+1)

		switch {
		case s.Key != "":
			byKey[s.Key] = s
		case !s.Retired:
			handWritten[matchKey(s.Category, s.Text)] = s
		}
	}

	made := map[string]bool{}

	for _, c := range candidates {
		if made[c.Key] {
			return Result{}, fmt.Errorf("%w: %s", ErrDuplicateKey, c.Key)
		}

		made[c.Key] = true

		s := spots.Spot{
			Key:        c.Key,
			Difficulty: c.Difficulty,
			Category:   c.Category,
			Background: c.Background,
			Text:       c.Text,
		}

		if old, ok := byKey[c.Key]; ok {
			s.ID = old.ID
			keepBackground(&s, old)

			switch {
			case old.Retired:
				res.Revived = append(res.Revived, c.Key)
			case old != s:
				res.Changed = append(res.Changed, c.Key)
			}
		} else if hw, ok := handWritten[matchKey(c.Category, c.Text)]; ok {
			s.ID = hw.ID
			res.Adopted = append(res.Adopted, hw.ID)
			keepBackground(&s, hw)

			// The family can differ from the person in the difficulty or the
			// background. Show it.
			if hw.Difficulty != s.Difficulty || hw.Background != s.Background {
				res.Changed = append(res.Changed, c.Key)
			}
			delete(handWritten, matchKey(c.Category, c.Text))
		} else {
			s.ID = next
			next++
			res.Added = append(res.Added, c.Key)
		}

		res.Spots = append(res.Spots, s)
	}

	for key, old := range byKey {
		if made[key] {
			continue
		}

		if !old.Retired {
			res.Retired = append(res.Retired, key)
		}

		old.Retired = true
		res.Spots = append(res.Spots, old)
	}

	slices.SortFunc(res.Spots, func(a, b spots.Spot) int { return a.ID - b.ID })

	for _, keys := range [][]string{res.Added, res.Changed, res.Retired, res.Revived} {
		slices.Sort(keys)
	}

	slices.Sort(res.Adopted)

	return res, nil
}

func matchKey(c spots.Category, text string) string { return string(c) + "\x00" + text }

// keepBackground keeps the background of the old spot when the family gives
// none, so an adopted hand-written spot keeps its image.
func keepBackground(s *spots.Spot, old spots.Spot) {
	if s.Background == "" {
		s.Background = old.Background
	}
}
