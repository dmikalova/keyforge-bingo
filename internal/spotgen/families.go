package spotgen

import (
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

// Backgrounds tells whether a background image exists.
type Backgrounds func(name string) bool

// Candidates runs every family on the dataset, then applies the overrides.
func Candidates(ds card.Dataset, hasBackground Backgrounds) []Candidate {
	var out []Candidate

	out = append(out, houseMatchups(ds, hasBackground)...)
	out = append(out, namedCards(ds)...)
	out = append(out, traitCounts(ds, hasBackground)...)

	return applyOverrides(out)
}

// house is a house that has cards in the dataset.
type house struct {
	Slug string
	Name string
}

// houses lists the houses that have cards, by name, without the excluded
// houses.
func houses(ds card.Dataset) []house {
	names := ds.Labels["houses"]
	seen := map[string]bool{}

	var out []house

	for _, c := range ds.Cards {
		if c.House == "" || seen[c.House] || slices.Contains(ExcludedHouses, c.House) {
			continue
		}

		seen[c.House] = true

		name := names[c.House]
		if name == "" {
			name = c.House
		}

		out = append(out, house{Slug: c.House, Name: name})
	}

	slices.SortFunc(out, func(a, b house) int { return strings.Compare(a.Name, b.Name) })

	return out
}

// houseBackground is the image of a house, or empty when it has none.
func houseBackground(h house, hasBackground Backgrounds) string {
	name := strings.ToLower(strings.ReplaceAll(h.Name, " ", "-"))
	if hasBackground(name) {
		return name
	}

	return ""
}

// houseMatchups makes "A vs B matchup" for each ordered pair of houses. The
// order has flavor, so "Brobnar vs Dis" and "Dis vs Brobnar" are two spots.
func houseMatchups(ds card.Dataset, hasBackground Backgrounds) []Candidate {
	hs := houses(ds)
	out := make([]Candidate, 0, len(hs)*len(hs))

	for _, a := range hs {
		for _, b := range hs {
			d := spots.Medium
			if slices.Contains(RareHouses, a.Slug) || slices.Contains(RareHouses, b.Slug) {
				d = spots.Impossible
			}

			out = append(out, Candidate{
				Key:        "house-matchup:" + a.Slug + ":" + b.Slug,
				Difficulty: d,
				Category:   spots.HouseCombo,
				Background: houseBackground(a, hasBackground),
				Text:       a.Name + " vs " + b.Name + " matchup",
			})
		}
	}

	return out
}
