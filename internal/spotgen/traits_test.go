package spotgen

import (
	"math"
	"testing"

	"github.com/dmikalova/keyforge-data/card"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

func TestTraitWeights(t *testing.T) {
	ds := card.Dataset{Cards: []card.Card{
		{
			Traits:    []string{"giant"},
			Printings: append(printings(common, "a", "b"), printings(rare, "c")...),
		},
		{Traits: []string{"giant", "beast"}, House: "untamed", Printings: printings(uncommon, "a")},
		{
			Traits:    []string{"giant"},
			Flags:     []string{"tokencreature"},
			Printings: printings(common, "a"),
		},
		{Traits: []string{"giant"}, Type: "reference", Printings: printings(common, "a")},
	}}

	weights, cards, houses := traitWeights(ds)
	if math.Abs(weights["giant"]-2.7) > 1e-9 || cards["giant"] != 2 ||
		math.Abs(weights["beast"]-0.5) > 1e-9 || cards["beast"] != 1 {
		t.Errorf("weights %v, cards %v", weights, cards)
	}

	// The first card has no house, so only the second card counts.
	if houses["giant"]["untamed"] != 0.5 || len(houses["giant"]) != 1 {
		t.Errorf("houses %v", houses)
	}
}

func TestBestCount(t *testing.T) {
	cases := []struct {
		weight float64
		cards  int
		band   int
		want   int
	}{
		// 121/9 = 13.4 is nearest 20 of the easy scores 121, 30, 13.4.
		{121, 6, 0, 3},
		// 121/25 = 4.8 is nearest 5.5 of the medium scores 7.6, 4.8, 3.4.
		{121, 6, 1, 5},
		// No N up to 6 scores under 3.
		{121, 6, 2, 0},
		// Only 2 cards have the trait.
		{121, 2, 1, 0},
		// 0.8 is hard at N = 1.
		{0.8, 1, 2, 1},
		{0.05, 1, 3, 0},
	}

	for _, tc := range cases {
		if got := bestCount(tc.weight, tc.cards, tc.band); got != tc.want {
			t.Errorf(
				"bestCount(%v, %d, %d) = %d, want %d",
				tc.weight,
				tc.cards,
				tc.band,
				got,
				tc.want,
			)
		}
	}
}

func TestTraitCounts(t *testing.T) {
	var cs []card.Card
	for range 6 {
		cs = append(
			cs,
			card.Card{Traits: []string{"j'reen"}, Printings: printings(common, "a", "b", "c", "d")},
		)
	}

	// The weight is 24: N = 1 scores 24 (easy), N = 2 scores 6 (medium), N = 3
	// to 5 score 2.7, 1.5, 0.96 (hard), N = 6 scores 0.67 (impossible).
	got := traitCounts(card.Dataset{Cards: cs}, func(string) bool { return false })

	want := []Candidate{
		{
			Key:        "trait:jreen:1",
			Difficulty: spots.Easy,
			Category:   spots.TraitEasy,
			Text:       "1 J'reen trait card in play",
		},
		{
			Key:        "trait:jreen:2",
			Difficulty: spots.Medium,
			Category:   spots.TraitMedium,
			Text:       "2 J'reen trait cards in play",
		},
		{
			Key:        "trait:jreen:4",
			Difficulty: spots.Hard,
			Category:   spots.TraitHard,
			Text:       "4 J'reen trait cards in play",
		},
		{
			Key:        "trait:jreen:6",
			Difficulty: spots.Impossible,
			Category:   spots.TraitImpossible,
			Text:       "6 J'reen trait cards in play",
		},
	}

	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("spot %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTraitBackground(t *testing.T) {
	names := map[string]string{"staralliance": "Star Alliance", "ouboros": "Ouboros"}
	has := func(name string) bool { return name == "star-alliance" }

	if got := traitBackground(
		map[string]float64{"staralliance": 3, "ouboros": 1},
		names,
		has,
	); got != "star-alliance" {
		t.Errorf("got %q, want star-alliance", got)
	}

	if got := traitBackground(
		map[string]float64{"staralliance": 1, "ouboros": 3},
		names,
		has,
	); got != "" {
		t.Errorf("got %q, want none: Ouboros has no image", got)
	}

	if got := traitBackground(nil, names, has); got != "" {
		t.Errorf("got %q for a trait with no house", got)
	}
}
