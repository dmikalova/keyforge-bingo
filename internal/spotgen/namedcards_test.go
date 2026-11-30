package spotgen

import (
	"testing"

	"github.com/dmikalova/keyforge-data/card"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

func printings(rarity string, sets ...string) []card.Printing {
	out := make([]card.Printing, 0, len(sets))
	for _, s := range sets {
		out = append(out, card.Printing{Set: s, Rarity: rarity})
	}

	return out
}

func TestNamedCardDifficulty(t *testing.T) {
	cases := []struct {
		name string
		c    card.Card
		want spots.Difficulty
	}{
		{"common in 3 sets", card.Card{Printings: printings(common, "a", "b", "c")}, spots.Easy},
		{"common in 2 sets", card.Card{Printings: printings(common, "a", "b")}, spots.Medium},
		{"uncommon in 2 sets", card.Card{Printings: printings(uncommon, "a", "b")}, spots.Medium},
		{"uncommon in 1 set", card.Card{Printings: printings(uncommon, "a")}, spots.Hard},
		{"rare in 4 sets", card.Card{Printings: printings(rare, "a", "b", "c", "d")}, spots.Hard},
		{"special", card.Card{Printings: printings("Special", "a")}, spots.Impossible},
		{"anomaly", card.Card{Printings: printings("Anomaly", "a")}, spots.Impossible},
		{
			"rare and common",
			card.Card{Printings: append(printings(rare, "a"), printings(common, "b")...)},
			spots.Medium,
		},
		{
			"evil twin in 1 set",
			card.Card{Flags: []string{"eviltwin"}, Printings: printings(common, "a")},
			spots.Impossible,
		},
		{
			"evil twin in 2 sets",
			card.Card{Flags: []string{"eviltwin"}, Printings: printings(common, "a", "b")},
			spots.Medium,
		},
	}

	for _, tc := range cases {
		if got := namedCardDifficulty([]*card.Card{&tc.c}); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestNamedCards(t *testing.T) {
	ds := card.Dataset{Cards: []card.Card{
		{
			ID:        "bad-penny-shadows",
			Folded:    "bad penny",
			Title:     "Bad Penny",
			Type:      "creature",
			Printings: printings(common, "a", "b", "c"),
		},
		{
			ID:        "punch-brobnar",
			Title:     "Punch",
			Folded:    "punch",
			Type:      "action",
			Printings: printings(rare, "a"),
		},
		{
			ID:        "punch-brobnar-eviltwin",
			Title:     "Punch",
			Folded:    "punch",
			Type:      "action",
			Flags:     []string{"eviltwin"},
			Printings: printings(rare, "a"),
		},
		{ID: "tide", Title: "The Tide", Type: "reference", Printings: printings("Special", "a")},
		{
			ID:        "grumpus",
			Title:     "Grumpus",
			Type:      "creature",
			Flags:     []string{"tokencreature"},
			Printings: printings(common, "a"),
		},
	}}

	got := namedCards(ds)
	if len(got) != 3 {
		t.Fatalf("got %d spots, want 3: %+v", len(got), got)
	}

	want := []Candidate{
		{
			Key:        "card:bad-penny",
			Difficulty: spots.Easy,
			Category:   spots.NamedCardEasy,
			Text:       "Bad Penny in play",
		},
		{
			Key:        "card:punch",
			Difficulty: spots.Hard,
			Category:   spots.NamedCardHard,
			Text:       "Punch played",
		},
		{
			Key:        "card:punch-eviltwin",
			Difficulty: spots.Impossible,
			Category:   spots.NamedCardImpossible,
			Text:       "evil twin Punch played",
		},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("spot %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestNamedCardsMergesOneName(t *testing.T) {
	ds := card.Dataset{Cards: []card.Card{
		{
			ID:        "volax-saurian",
			Title:     "Volax",
			Folded:    "volax",
			Type:      "creature",
			Printings: printings("Special", "x"),
		},
		{
			ID:        "volax-none",
			Title:     "Volax",
			Folded:    "volax",
			Type:      "creature",
			Printings: printings(common, "a", "b", "c"),
		},
	}}

	got := namedCards(ds)
	if len(got) != 1 || got[0].Key != "card:volax" || got[0].Difficulty != spots.Easy {
		t.Fatalf("got %+v, want one easy card:volax", got)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"bad penny":             "bad-penny",
		"special agent fingers": "special-agent-fingers",
		"1 2 punch":             "1-2-punch",
		"zavel  archaeologist ": "zavel-archaeologist",
		"ant1 10ny":             "ant1-10ny",
		"alaka's brew":          "alakas-brew",
		"1-2 punch":             "1-2-punch",
		" leading space":        "leading-space",
	} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
}
