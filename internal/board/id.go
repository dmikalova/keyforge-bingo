package board

import (
	"crypto/rand"
	"strconv"
	"strings"
	"time"
)

// Board is a stored board: its ID, its week (0 for a random board) and its
// layout.
type Board struct {
	ID        string
	Week      int
	Layout    Layout
	CreatedAt time.Time
}

// WeekID is the ID of week n's board.
func WeekID(n int) string { return "w" + strconv.Itoa(n) }

// idAlphabet leaves out 0, 1, i, l and o, which read alike on a phone and in
// print.
const idAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"

// idLength gives 31^8, about 850 billion IDs.
const idLength = 8

// NewID returns a random board ID. It never starts with "w", so it cannot
// collide with a week's ID.
func NewID() string {
	// Bytes at or above limit are dropped, so every letter is equally likely.
	limit := byte(256 / len(idAlphabet) * len(idAlphabet))

	var b strings.Builder

	buf := make([]byte, 1)

	for b.Len() < idLength {
		_, _ = rand.Read(buf) // crypto/rand.Read never fails.
		if buf[0] >= limit {
			continue
		}

		c := idAlphabet[int(buf[0])%len(idAlphabet)]
		if b.Len() == 0 && c == 'w' {
			continue
		}

		b.WriteByte(c)
	}

	return b.String()
}

// ValidRandomID reports whether id could be a random board ID.
func ValidRandomID(id string) bool {
	if len(id) != idLength || id[0] == 'w' {
		return false
	}

	for _, c := range id {
		if !strings.ContainsRune(idAlphabet, c) {
			return false
		}
	}

	return true
}
