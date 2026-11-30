package spotgen

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

// RarityWeights are the share of decks that a printing of each rarity is in,
// next to a common. A deck has more commons than rares.
var RarityWeights = map[string]float64{
	common:    1,
	uncommon:  0.5,
	rare:      0.2,
	"Special": 0.1,
	"Anomaly": 0.05,
}

// traitBand is the score range of one difficulty. The score of "N cards of a
// trait in play" is the trait weight / N². Center is where a spot of the band
// sits best.
type traitBand struct {
	Difficulty spots.Difficulty
	Category   spots.Category
	Min        float64
	Center     float64
}

// TraitBands are the difficulties of the trait spots, easiest first. A score
// under the last Min gets no spot.
var TraitBands = []traitBand{
	{spots.Easy, spots.TraitEasy, 10, 20},
	{spots.Medium, spots.TraitMedium, 3, 5.5},
	{spots.Hard, spots.TraitHard, 0.75, 1.5},
	{spots.Impossible, spots.TraitImpossible, 0.1, 0.3},
}

// MaxTraitCount is the largest N of "N cards of a trait in play".
const MaxTraitCount = 6

// traitWeights sums the rarity weights of the printings of each trait, and
// counts the cards of each trait. Token creatures and reference cards do not
// count. houses holds the weight of each trait in each house.
func traitWeights(
	ds card.Dataset,
) (weights map[string]float64, cards map[string]int, houses map[string]map[string]float64) {
	weights = map[string]float64{}
	cards = map[string]int{}
	houses = map[string]map[string]float64{}

	for i := range ds.Cards {
		c := &ds.Cards[i]
		if c.Type == "reference" || c.HasFlag("reference") || c.HasFlag("tokencreature") {
			continue
		}

		var w float64
		for _, p := range c.Printings {
			w += RarityWeights[p.Rarity]
		}

		for _, t := range c.Traits {
			weights[t] += w
			cards[t]++

			if c.House != "" {
				if houses[t] == nil {
					houses[t] = map[string]float64{}
				}

				houses[t][c.House] += w
			}
		}
	}

	return weights, cards, houses
}

// traitCounts makes "N {trait} trait cards in play", with the image of the
// trait's main house. Each trait gets at most
// one spot in each band: the N whose score is nearest the band center. N is at
// most the number of cards with the trait, and at most MaxTraitCount.
func traitCounts(ds card.Dataset, hasBackground Backgrounds) []Candidate {
	weights, cards, houses := traitWeights(ds)
	names := ds.Labels["houses"]

	traits := make([]string, 0, len(weights))
	for t := range weights {
		traits = append(traits, t)
	}

	slices.Sort(traits)

	var out []Candidate

	for _, t := range traits {
		bg := traitBackground(houses[t], names, hasBackground)

		for i, band := range TraitBands {
			n := bestCount(weights[t], min(cards[t], MaxTraitCount), i)
			if n == 0 {
				continue
			}

			out = append(out, Candidate{
				Key:        "trait:" + slug(t) + ":" + strconv.Itoa(n),
				Difficulty: band.Difficulty,
				Category:   band.Category,
				Background: bg,
				Text:       traitText(t, n),
			})
		}
	}

	return out
}

// bestCount is the N for band i, or 0 when no N from 1 to maxCount has a score
// in the band.
func bestCount(weight float64, maxCount, i int) int {
	band := TraitBands[i]
	upper := math.Inf(1)

	if i > 0 {
		upper = TraitBands[i-1].Min
	}

	best, bestDistance := 0, math.Inf(1)

	for n := 1; n <= maxCount; n++ {
		score := weight / float64(n*n)
		if score < band.Min || score >= upper {
			continue
		}

		if d := math.Abs(math.Log(score / band.Center)); d < bestDistance {
			best, bestDistance = n, d
		}
	}

	return best
}

func traitText(trait string, n int) string {
	name := titleCase(trait)
	if n == 1 {
		return "1 " + name + " trait card in play"
	}

	return strconv.Itoa(n) + " " + name + " trait cards in play"
}

// titleCase capitalizes the first letter of each word: "j'reen" becomes
// "J'reen".
func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		words[i] = strings.ToUpper(string(r[0])) + string(r[1:])
	}

	return strings.Join(words, " ")
}

// traitBackground is the image of the house with the most weight of the
// trait, or empty when that house has no image.
func traitBackground(
	weights map[string]float64,
	names map[string]string,
	hasBackground Backgrounds,
) string {
	// Go through the houses in order, so a tie goes to the first house.
	hs := make([]string, 0, len(weights))
	for h := range weights {
		hs = append(hs, h)
	}

	slices.Sort(hs)

	best, bestWeight := "", 0.0

	for _, h := range hs {
		if weights[h] > bestWeight {
			best, bestWeight = h, weights[h]
		}
	}

	if best == "" {
		return ""
	}

	name := names[best]
	if name == "" {
		name = best
	}

	return houseBackground(house{Slug: best, Name: name}, hasBackground)
}
