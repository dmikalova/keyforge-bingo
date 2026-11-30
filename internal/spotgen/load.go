package spotgen

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/dmikalova/keyforge-data/card"
)

// PublicBase is the public bucket that holds the dataset.
const PublicBase = "https://storage.googleapis.com/mklv-keyforge-cards-public/"

// Load reads the dataset pointer under base, then the dataset it names.
func Load(ctx context.Context, client *http.Client, base string) (card.Dataset, error) {
	var latest card.Latest
	if err := getJSON(ctx, client, base+card.LatestPath, &latest); err != nil {
		return card.Dataset{}, err
	}

	var ds card.Dataset
	if err := getJSON(ctx, client, latest.URL, &ds); err != nil {
		return card.Dataset{}, err
	}

	return ds, nil
}

// LoadFile reads a dataset from a file.
func LoadFile(path string) (card.Dataset, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return card.Dataset{}, err
	}

	var ds card.Dataset
	if err := json.Unmarshal(b, &ds); err != nil {
		return card.Dataset{}, fmt.Errorf("read %s: %w", path, err)
	}

	return ds, nil
}

func getJSON(ctx context.Context, client *http.Client, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, res.Body)

		return fmt.Errorf("get %s: %s", url, res.Status)
	}

	if err := json.NewDecoder(res.Body).Decode(v); err != nil {
		return fmt.Errorf("read %s: %w", url, err)
	}

	return nil
}
