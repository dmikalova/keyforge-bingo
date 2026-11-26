package spots

import (
	"slices"
	"testing"
)

// highestID is the largest ID ever given out. Raise it when you add spots.
// The test fails if a spot below it is missing, so an ID cannot be deleted
// or reused by accident.
const highestID = 574

func TestIDsArePermanent(t *testing.T) {
	seen := map[int]bool{}

	for _, s := range All() {
		if s.ID < 1 || s.ID > highestID {
			t.Errorf("spot %q has ID %d, outside 1..%d: raise highestID", s.Text, s.ID, highestID)
		}

		if seen[s.ID] {
			t.Errorf("ID %d is used twice", s.ID)
		}

		seen[s.ID] = true
	}

	for id := 1; id <= highestID; id++ {
		if !seen[id] {
			t.Errorf("ID %d is missing: set Retired instead of deleting a spot", id)
		}
	}
}

func TestFieldsAreValid(t *testing.T) {
	difficulties := []Difficulty{Free, Easy, Medium, Hard, Impossible}

	for _, s := range All() {
		if !slices.Contains(difficulties, s.Difficulty) {
			t.Errorf("spot %d has difficulty %q", s.ID, s.Difficulty)
		}

		if s.Text == "" {
			t.Errorf("spot %d has no text", s.ID)
		}

		if s.Difficulty == Free && s.Category != "" {
			t.Errorf("free spot %d has a category", s.ID)
		}

		if s.Difficulty != Free && !slices.Contains(Categories, s.Category) {
			t.Errorf("spot %d has category %q", s.ID, s.Category)
		}
	}
}

func TestActiveSkipsRetired(t *testing.T) {
	saved := all

	t.Cleanup(func() { all = saved })

	all = []Spot{{ID: 1, Text: "a"}, {ID: 2, Text: "b", Retired: true}}

	got := Active()
	if len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("Active() = %v, want only spot 1", got)
	}
}

func TestByID(t *testing.T) {
	s, ok := ByID(1)
	if !ok || s.ID != 1 {
		t.Fatalf("ByID(1) = %v, %v", s, ok)
	}

	if _, ok := ByID(0); ok {
		t.Fatal("ByID(0) found a spot")
	}
}

func TestTitles(t *testing.T) {
	if len(TitlePrefixes) == 0 || len(TitleSuffixes) == 0 {
		t.Fatal("a title list is empty")
	}
}
