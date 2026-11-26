// Package store keeps boards and suggestions in Postgres.
//
// A week's board is claimed with an insert that does nothing on conflict,
// then read back, so two Cloud Run instances cannot store two boards for one
// week.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dmikalova/keyforge-bingo/internal/board"
)

// ErrNotFound means no board has that ID.
var ErrNotFound = errors.New("no board with that ID")

// ErrIDTaken means a new random board drew an ID that is already in use.
var ErrIDTaken = errors.New("the board ID is taken")

// Store is a connection pool plus the queries keyforge-bingo needs.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to Postgres through Supabase's transaction pooler.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse the database URL: %w", err)
	}

	// Supabase's transaction pooler hands a different backend to each
	// statement, so a prepared statement cached on one is absent on the next.
	// The simple protocol sends the whole statement every time.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.ConnConfig.StatementCacheCapacity = 0
	cfg.ConnConfig.DescriptionCacheCapacity = 0

	// Cloud Run scales to zero and the pooler charges for idle connections.
	cfg.MaxConns = 4
	cfg.MaxConnIdleTime = time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to the database: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("ping the database: %w", err)
	}

	return &Store{pool: pool}, nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

const boardColumns = `id, week, spot_ids, title_prefix, title_suffix, logo, key_colors, created_at`

// Board returns the board with id, or ErrNotFound.
func (s *Store) Board(ctx context.Context, id string) (board.Board, error) {
	query := `SELECT ` + boardColumns + ` FROM keyforge_bingo.boards WHERE id = $1`

	b, err := scanBoard(s.pool.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return board.Board{}, ErrNotFound
	}

	if err != nil {
		return board.Board{}, fmt.Errorf("read board %s: %w", id, err)
	}

	return b, nil
}

// ClaimWeek returns week's stored board. When the week has no board yet, it
// stores l first. A concurrent claim is harmless: the insert that loses does
// nothing, and both callers read the winner's board.
func (s *Store) ClaimWeek(ctx context.Context, week int, l board.Layout) (board.Board, error) {
	id := board.WeekID(week)

	if _, err := s.insert(ctx, id, week, l); err != nil {
		return board.Board{}, err
	}

	// A separate statement, so its snapshot sees a row another instance
	// committed while the insert above waited on it.
	return s.Board(ctx, id)
}

// CreateRandom stores l as a new random board under id. It returns ErrIDTaken
// if a board already has id.
func (s *Store) CreateRandom(ctx context.Context, id string, l board.Layout) error {
	inserted, err := s.insert(ctx, id, 0, l)
	if err == nil && !inserted {
		return ErrIDTaken
	}

	return err
}

// insert stores a board and reports whether the row was new.
func (s *Store) insert(ctx context.Context, id string, week int, l board.Layout) (bool, error) {
	const insert = `
		INSERT INTO keyforge_bingo.boards (id, week, spot_ids, title_prefix, title_suffix, logo, key_colors)
		VALUES ($1, NULLIF($2::integer, 0), $3::integer[], $4, $5, $6, $7::text[])
		ON CONFLICT (id) DO NOTHING`

	keys := []string{string(l.Keys[0]), string(l.Keys[1]), string(l.Keys[2])}

	tag, err := s.pool.Exec(ctx, insert, id, week, l.Spots[:], l.Prefix, l.Suffix, l.Logo, keys)
	if err != nil {
		return false, fmt.Errorf("store board %s: %w", id, err)
	}

	return tag.RowsAffected() == 1, nil
}

// AddSuggestion stores a suggestion and returns its ID. boardID may be empty.
func (s *Store) AddSuggestion(ctx context.Context, text, boardID string) (int64, error) {
	const insert = `
		INSERT INTO keyforge_bingo.suggestions (text, board_id)
		VALUES ($1, NULLIF($2, ''))
		RETURNING id`

	var id int64
	if err := s.pool.QueryRow(ctx, insert, text, boardID).Scan(&id); err != nil {
		return 0, fmt.Errorf("store a suggestion: %w", err)
	}

	return id, nil
}

// MarkSuggestionSent records that Discord accepted suggestion id.
func (s *Store) MarkSuggestionSent(ctx context.Context, id int64) error {
	const update = `UPDATE keyforge_bingo.suggestions SET discord_sent_at = now() WHERE id = $1`

	if _, err := s.pool.Exec(ctx, update, id); err != nil {
		return fmt.Errorf("mark suggestion %d sent: %w", id, err)
	}

	return nil
}

func scanBoard(row pgx.Row) (board.Board, error) {
	var (
		b    board.Board
		week *int32
		ids  []int32
		keys []string
	)

	err := row.Scan(
		&b.ID,
		&week,
		&ids,
		&b.Layout.Prefix,
		&b.Layout.Suffix,
		&b.Layout.Logo,
		&keys,
		&b.CreatedAt,
	)
	if err != nil {
		return b, err
	}

	if week != nil {
		b.Week = int(*week)
	}

	if len(ids) != board.Cells || len(keys) != len(b.Layout.Keys) {
		return b, fmt.Errorf("board %s has %d spots and %d key colors", b.ID, len(ids), len(keys))
	}

	for i, id := range ids {
		b.Layout.Spots[i] = int(id)
	}

	for i, k := range keys {
		b.Layout.Keys[i] = board.KeyColor(k)
	}

	return b, nil
}
