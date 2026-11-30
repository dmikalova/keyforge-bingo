package spotgen

import "github.com/dmikalova/keyforge-bingo/internal/spots"

// The overrides are the choices of a person that the data cannot make.

// ExcludedHouses have no spots. Elders and Ironyx Rebels have 8 cards each in
// the dataset. Keyraken is not a house of a player's deck.
var ExcludedHouses = []string{"elders", "ironyxrebels", "keyraken"}

// RareHouses make a matchup impossible: few decks have them. None now.
var RareHouses = []string{}

// Dropped keys have no spot. A dropped key that had a spot becomes retired.
var Dropped = map[string]bool{}

// Texts replace the text of a key.
var Texts = map[string]string{}

// Difficulties replace the difficulty of a key.
var Difficulties = map[string]spots.Difficulty{}

func applyOverrides(in []Candidate) []Candidate {
	out := make([]Candidate, 0, len(in))

	for _, c := range in {
		if Dropped[c.Key] {
			continue
		}

		if t, ok := Texts[c.Key]; ok {
			c.Text = t
		}

		if d, ok := Difficulties[c.Key]; ok {
			c.Difficulty = d
		}

		out = append(out, c)
	}

	return out
}
