//go:build mage

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/project-standards/ci"
	"github.com/magefile/mage/mg"

	"github.com/dmikalova/keyforge-bingo/internal/spotgen"
	"github.com/dmikalova/keyforge-bingo/internal/spots"
)

const (
	spotsDir = "internal/spots"
	bgDir    = "internal/web/static/img/bg"
)

// Spots makes spots from the keyforge-data card dataset.
type Spots mg.Namespace

// Generate reads the current card dataset and writes
// internal/spots/generated.go. A hand-written spot that a family now makes
// moves from data.go to generated.go with its ID. Set SPOTS_DATASET to a file
// to read a dataset from disk. Review the diff and commit it.
func (Spots) Generate(ctx context.Context) error {
	ds, err := loadDataset(ctx)
	if err != nil {
		return err
	}

	fmt.Printf("dataset %s: %d cards, %d sets\n", ds.Version, len(ds.Cards), len(ds.Sets))

	hasBackground := func(name string) bool {
		_, err := os.Stat(filepath.Join(bgDir, name+".webp"))

		return err == nil
	}

	res, err := spotgen.Build(spotgen.Candidates(ds, hasBackground), spots.All())
	if err != nil {
		return err
	}

	categories, err := os.ReadFile(filepath.Join(spotsDir, "categories.go"))
	if err != nil {
		return err
	}

	names, err := spotgen.CategoryNames(categories)
	if err != nil {
		return err
	}

	out, err := spotgen.Render(res.Spots, names)
	if err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(spotsDir, "generated.go"), out, 0o644); err != nil {
		return err
	}

	if err := raiseHighestID(res.Spots); err != nil {
		return err
	}

	if len(res.Adopted) > 0 {
		if err := adopt(res.Adopted); err != nil {
			return err
		}
	}

	report("adopted from data.go", len(res.Adopted), nil)
	report("added", len(res.Added), res.Added)
	report("changed", len(res.Changed), res.Changed)
	report("retired", len(res.Retired), res.Retired)
	report("revived", len(res.Revived), res.Revived)

	return ci.Fix()
}

func loadDataset(ctx context.Context) (card.Dataset, error) {
	if path := os.Getenv("SPOTS_DATASET"); path != "" {
		return spotgen.LoadFile(path)
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	return spotgen.Load(ctx, http.DefaultClient, spotgen.PublicBase)
}

// raiseHighestID sets highestID in ids.go to the highest generated ID.
func raiseHighestID(generated []spots.Spot) error {
	highest := 0
	for _, s := range generated {
		highest = max(highest, s.ID)
	}

	path := filepath.Join(spotsDir, "ids.go")

	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	out, err := spotgen.RaiseHighestID(src, highest)
	if err != nil {
		return err
	}

	return os.WriteFile(path, out, 0o644)
}

// adopt removes the adopted spots from data.go.
func adopt(ids []int) error {
	path := filepath.Join(spotsDir, "data.go")

	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	out, err := spotgen.RemoveHandWritten(src, ids)
	if err != nil {
		return err
	}

	return os.WriteFile(path, out, 0o644)
}

func report(what string, n int, keys []string) {
	if n == 0 {
		return
	}

	fmt.Printf("%s: %d\n", what, n)

	if len(keys) > 0 {
		fmt.Println("  " + strings.Join(keys, "\n  "))
	}
}
