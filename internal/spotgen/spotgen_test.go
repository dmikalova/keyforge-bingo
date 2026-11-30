package spotgen

import (
	"bytes"
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"

	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

func cand(key, text string) Candidate {
	return Candidate{Key: key, Difficulty: spots.Medium, Category: spots.HouseCombo, Text: text}
}

func TestBuildKeepsIDs(t *testing.T) {
	existing := []spots.Spot{
		{ID: 1, Difficulty: spots.Easy, Category: spots.Social, Text: "hand"},
		{ID: 2, Difficulty: spots.Medium, Category: spots.HouseCombo, Text: "adopt me"},
		{
			ID:         3,
			Key:        "kept",
			Difficulty: spots.Medium,
			Category:   spots.HouseCombo,
			Text:       "old text",
		},
		{ID: 4, Key: "gone", Difficulty: spots.Medium, Category: spots.HouseCombo, Text: "gone"},
		{
			ID:         5,
			Key:        "back",
			Difficulty: spots.Medium,
			Category:   spots.HouseCombo,
			Text:       "back",
			Retired:    true,
		},
	}

	res, err := Build([]Candidate{
		cand("kept", "new text"),
		cand("adopted", "adopt me"),
		cand("back", "back"),
		cand("new", "new"),
	}, existing)
	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]int{}
	retired := map[string]bool{}

	for _, s := range res.Spots {
		ids[s.Key] = s.ID
		retired[s.Key] = s.Retired
	}

	want := map[string]int{"adopted": 2, "kept": 3, "gone": 4, "back": 5, "new": 6}
	for key, id := range want {
		if ids[key] != id {
			t.Errorf("%s: ID %d, want %d", key, ids[key], id)
		}
	}

	if !retired["gone"] || retired["back"] || retired["kept"] {
		t.Errorf("retired = %v", retired)
	}

	if !slices.Equal(res.Adopted, []int{2}) || !slices.Equal(res.Added, []string{"new"}) ||
		!slices.Equal(
			res.Changed,
			[]string{"kept"},
		) || !slices.Equal(res.Retired, []string{"gone"}) ||
		!slices.Equal(res.Revived, []string{"back"}) {
		t.Errorf("result = %+v", res)
	}

	if !slices.IsSortedFunc(res.Spots, func(a, b spots.Spot) int { return a.ID - b.ID }) {
		t.Error("spots are not sorted by ID")
	}
}

func TestBuildRejectsDuplicateKeys(t *testing.T) {
	if _, err := Build([]Candidate{cand("a", "x"), cand("a", "y")}, nil); err == nil {
		t.Fatal("no error for a duplicate key")
	}
}

func TestBuildReportsAnAdoptedSpotThatDiffers(t *testing.T) {
	existing := []spots.Spot{
		{ID: 1, Difficulty: spots.Impossible, Category: spots.HouseCombo, Text: "x"},
	}

	res, err := Build([]Candidate{cand("a", "x")}, existing)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(res.Adopted, []int{1}) || !slices.Equal(res.Changed, []string{"a"}) {
		t.Errorf("result = %+v", res)
	}
}

func TestBuildIsStable(t *testing.T) {
	cands := []Candidate{cand("a", "a"), cand("b", "b")}

	first, err := Build(cands, nil)
	if err != nil {
		t.Fatal(err)
	}

	second, err := Build(cands, first.Spots)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(first.Spots, second.Spots) || len(second.Added)+len(second.Changed) > 0 {
		t.Errorf("a second run changed the spots: %+v", second)
	}
}

// setOverrides sets the house overrides for one test.
func setOverrides(t *testing.T, excluded, rare []string) {
	t.Helper()

	savedExcluded, savedRare := ExcludedHouses, RareHouses

	t.Cleanup(func() { ExcludedHouses, RareHouses = savedExcluded, savedRare })

	ExcludedHouses, RareHouses = excluded, rare
}

func TestHouseMatchups(t *testing.T) {
	setOverrides(t, []string{"elders"}, []string{"ouboros"})

	ds := card.Dataset{
		Labels: map[string]map[string]string{"houses": {
			"staralliance": "Star Alliance", "ouboros": "Ouboros", "dis": "Dis", "elders": "Elders",
		}},
		Cards: []card.Card{
			{House: "staralliance"},
			{House: "ouboros"},
			{House: "dis"},
			{House: "dis"},
			{House: "elders"},
			{},
		},
	}

	got := houseMatchups(ds, func(name string) bool { return name != "ouboros" })
	if len(got) != 9 {
		t.Fatalf("got %d matchups, want 9", len(got))
	}

	byKey := map[string]Candidate{}
	for _, c := range got {
		byKey[c.Key] = c
	}

	sd := byKey["house-matchup:staralliance:dis"]
	if sd.Text != "Star Alliance vs Dis matchup" || sd.Difficulty != spots.Medium ||
		sd.Background != "star-alliance" {
		t.Errorf("Star Alliance vs Dis = %+v", sd)
	}

	od := byKey["house-matchup:ouboros:dis"]
	if od.Difficulty != spots.Impossible || od.Background != "" {
		t.Errorf("Ouboros vs Dis = %+v", od)
	}

	if byKey["house-matchup:dis:ouboros"].Difficulty != spots.Impossible {
		t.Error("Dis vs Ouboros is not impossible")
	}

	if got[0].Key != "house-matchup:dis:dis" {
		t.Errorf("first matchup %s, want the houses by name", got[0].Key)
	}
}

const dataSrc = `package spots

var handWritten = []Spot{
	// keep
	{ID: 1, Difficulty: Easy, Category: Social, Text: "a"},

	// all gone
	{
		ID:         2,
		Difficulty: Medium,
		Category:   HouseCombo,
		Text:       "b",
	},
	{ID: 3, Difficulty: Medium, Category: HouseCombo, Text: "c"},

	// some gone
	{ID: 4, Difficulty: Easy, Category: Social, Text: "d"},
	{ID: 5, Difficulty: Easy, Category: Social, Text: "e"},
}
`

func TestRemoveHandWritten(t *testing.T) {
	out, err := RemoveHandWritten([]byte(dataSrc), []int{2, 3, 5})
	if err != nil {
		t.Fatal(err)
	}

	want := `package spots

var handWritten = []Spot{
	// keep
	{ID: 1, Difficulty: Easy, Category: Social, Text: "a"},

	// some gone
	{ID: 4, Difficulty: Easy, Category: Social, Text: "d"},
}
`
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestRender(t *testing.T) {
	out, err := Render([]spots.Spot{
		{
			ID:         7,
			Key:        "k",
			Difficulty: spots.Medium,
			Category:   spots.HouseCombo,
			Background: "dis",
			Text:       "Dis vs Æ",
			Retired:    true,
		},
	}, map[spots.Category]string{spots.HouseCombo: "HouseCombo"})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"ID:         7,", `Key:        "k",`, "Category:   HouseCombo,", `Text:       "Dis vs Æ",`, "Retired:    true,"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("output has no %q:\n%s", want, out)
		}
	}

	if _, err := Render([]spots.Spot{{Difficulty: spots.Easy, Category: "nope"}}, nil); err == nil {
		t.Error("no error for an unknown category")
	}
}

func TestCategoryNames(t *testing.T) {
	names, err := CategoryNames(
		[]byte("package spots\n\nconst (\n\tHouseCombo Category = \"house-combo\"\n)\n"),
	)
	if err != nil {
		t.Fatal(err)
	}

	if names[spots.HouseCombo] != "HouseCombo" {
		t.Errorf("names = %v", names)
	}
}

func TestRaiseHighestID(t *testing.T) {
	src := []byte("package spots\n\n// x\nconst highestID = 574\n")

	out, err := RaiseHighestID(src, 600)
	if err != nil || !bytes.Contains(out, []byte("const highestID = 600\n")) {
		t.Errorf("raise: %q, %v", out, err)
	}

	out, err = RaiseHighestID(src, 10)
	if err != nil || !bytes.Equal(out, src) {
		t.Errorf("lower: %q, %v", out, err)
	}

	if _, err := RaiseHighestID([]byte("package spots\n"), 1); err == nil {
		t.Error("no error without the constant")
	}
}

func TestBuildKeepsABackground(t *testing.T) {
	existing := []spots.Spot{
		{
			ID:         1,
			Difficulty: spots.Medium,
			Category:   spots.HouseCombo,
			Background: "giant",
			Text:       "hand",
		},
		{
			ID:         2,
			Key:        "k",
			Difficulty: spots.Medium,
			Category:   spots.HouseCombo,
			Background: "brobnar",
			Text:       "k",
		},
	}

	res, err := Build([]Candidate{cand("adopted", "hand"), cand("k", "k")}, existing)
	if err != nil {
		t.Fatal(err)
	}

	if res.Spots[0].Background != "giant" || res.Spots[1].Background != "brobnar" ||
		len(res.Changed) != 0 {
		t.Errorf("result = %+v", res)
	}
}
