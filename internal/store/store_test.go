package store_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"sync"
	"testing"

	"github.com/dmikalova/keyforge-bingo/internal/board"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
	"github.com/dmikalova/keyforge-bingo/internal/store"
)

// The store tests need a Postgres with db/schema.hcl applied. They run when
// KEYFORGE_BINGO_TEST_DATABASE_URL names one; README.md says how to start one.
func open(t *testing.T) *store.Store {
	t.Helper()

	url := os.Getenv("KEYFORGE_BINGO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KEYFORGE_BINGO_TEST_DATABASE_URL is not set")
	}

	s, err := store.Open(context.Background(), url)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	t.Cleanup(s.Close)

	return s
}

func layout(t *testing.T, seed uint64) board.Layout {
	t.Helper()

	l, err := board.Generate(rand.New(rand.NewPCG(seed, seed)), spots.Active())
	if err != nil {
		t.Fatal(err)
	}

	return l
}

func TestClaimWeekKeepsTheFirstBoard(t *testing.T) {
	s := open(t)
	ctx := context.Background()

	// A week far in the future, so a real week's board is never touched.
	week := 100_000 + rand.IntN(1_000_000)

	var wg sync.WaitGroup

	got := make([]board.Board, 8)

	for i := range got {
		wg.Go(func() {
			b, err := s.ClaimWeek(ctx, week, layout(t, uint64(i)))
			if err != nil {
				t.Errorf("ClaimWeek: %v", err)
			}

			got[i] = b
		})
	}

	wg.Wait()

	for _, b := range got {
		if b.Layout != got[0].Layout || b.Week != week || b.ID != board.WeekID(week) {
			t.Fatalf("concurrent claims read different boards: %+v vs %+v", b, got[0])
		}
	}
}

func TestRandomBoards(t *testing.T) {
	s := open(t)
	ctx := context.Background()

	id, other, fresh := board.NewID(), board.NewID(), board.NewID()
	l := layout(t, 42)

	if err := s.CreateRandoms(
		ctx,
		[]board.Board{{ID: id, Layout: l}, {ID: other, Layout: l}},
	); err != nil {
		t.Fatal(err)
	}

	// One taken ID fails the whole batch, so fresh must not be stored.
	err := s.CreateRandoms(ctx, []board.Board{{ID: fresh, Layout: l}, {ID: id, Layout: l}})
	if !errors.Is(err, store.ErrIDTaken) {
		t.Fatalf("batch with a taken ID: %v, want ErrIDTaken", err)
	}

	if _, err := s.Board(ctx, fresh); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a failed batch stored %s: %v", fresh, err)
	}

	b, err := s.Board(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if b.Layout != l || b.Week != 0 || b.CreatedAt.IsZero() {
		t.Fatalf("read back %+v, want layout %+v", b, l)
	}

	if _, err := s.Board(ctx, board.NewID()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown board: %v, want ErrNotFound", err)
	}
}

func TestSuggestions(t *testing.T) {
	s := open(t)
	ctx := context.Background()

	id, err := s.AddSuggestion(ctx, "store test suggestion", "")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.MarkSuggestionSent(ctx, id); err != nil {
		t.Fatal(err)
	}

	if _, err := s.AddSuggestion(ctx, "", "w1"); err == nil {
		t.Fatal("an empty suggestion was stored")
	}
}
