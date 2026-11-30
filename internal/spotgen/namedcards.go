package spotgen

import (
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/card"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

// The Master Vault rarities of a printing.
const (
	common   = "Common"
	uncommon = "Uncommon"
	rare     = "Rare"
)

// namedCardCategories gives each difficulty its own category, so a board can
// have one named card of each difficulty.
var namedCardCategories = map[spots.Difficulty]spots.Category{
	spots.Easy:       spots.NamedCardEasy,
	spots.Medium:     spots.NamedCardMedium,
	spots.Hard:       spots.NamedCardHard,
	spots.Impossible: spots.NamedCardImpossible,
}

// namedCards makes "{card} in play", or "{card} played" for an action, for
// each card that a deck can have. Reference cards and token creatures have
// no spot.
//
// The key is the folded name, so cards with the same name in different
// houses are one spot: Volax the skybeast and Volax the Saurian reprint. The
// difficulty uses the printings of all of them. An evil twin is a separate
// spot, "evil twin {card} in play", with the key suffix "-eviltwin".
func namedCards(ds card.Dataset) []Candidate {
	var keys []string

	groups := map[string][]*card.Card{}

	for i := range ds.Cards {
		c := &ds.Cards[i]
		if c.Type == "reference" || c.HasFlag("reference") || c.HasFlag("tokencreature") ||
			len(c.Printings) == 0 {
			continue
		}

		key := "card:" + slug(c.Folded)
		if c.HasFlag("eviltwin") {
			key += "-eviltwin"
		}

		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}

		groups[key] = append(groups[key], c)
	}

	out := make([]Candidate, 0, len(keys))

	for _, key := range keys {
		cards := groups[key]
		first := cards[0]

		name := first.Title
		if first.HasFlag("eviltwin") {
			name = "evil twin " + name
		}

		text := name + " in play"
		if first.Type == "action" {
			text = name + " played"
		}

		d := namedCardDifficulty(cards)

		out = append(out, Candidate{
			Key:        key,
			Difficulty: d,
			Category:   namedCardCategories[d],
			Text:       text,
		})
	}

	return out
}

// slug turns a folded name into a key part: runs of other characters than
// letters and digits become one "-". An apostrophe is dropped:
// "alaka's brew" becomes "alakas-brew".
func slug(folded string) string {
	var b strings.Builder

	dash := false

	for _, r := range folded {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)

			dash = false
		case r == '\'' || r == '’':
		case !dash && b.Len() > 0:
			b.WriteByte('-')

			dash = true
		}
	}

	return strings.TrimSuffix(b.String(), "-")
}

// namedCardDifficulty comes from the rarity of the printings and the number
// of sets that print the card:
//
//   - Easy: common in 3 or more sets.
//   - Medium: common in fewer sets, or uncommon in 2 or more sets.
//   - Hard: rare, or uncommon in 1 set.
//   - Impossible: only special or anomaly printings, or an evil twin in 1 set.
func namedCardDifficulty(cards []*card.Card) spots.Difficulty {
	sets := map[string][]string{}
	allSets := map[string]bool{}

	for _, c := range cards {
		for _, p := range c.Printings {
			if !slices.Contains(sets[p.Rarity], p.Set) {
				sets[p.Rarity] = append(sets[p.Rarity], p.Set)
			}

			allSets[p.Set] = true
		}
	}

	switch {
	case cards[0].HasFlag("eviltwin") && len(allSets) == 1:
		return spots.Impossible
	case len(sets[common]) >= 3:
		return spots.Easy
	case len(sets[common]) >= 1 || len(sets[uncommon]) >= 2:
		return spots.Medium
	case len(sets[uncommon]) == 1 || len(sets[rare]) >= 1:
		return spots.Hard
	default:
		return spots.Impossible
	}
}
