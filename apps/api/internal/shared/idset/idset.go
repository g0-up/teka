// Package idset compares id lists as sets, for reorder endpoints that must
// name every child of a parent exactly once, and parses comma-separated id
// filters for list endpoints.
package idset

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// ErrTooMany reports a list holding more distinct ids than the caller allows.
var ErrTooMany = errors.New("too many ids")

// ParseList reads a comma-separated id list such as a list endpoint's ids
// query parameter. Blank items are skipped and repeats collapse to one, in
// first-seen order, so "a,,a" yields [a]. An empty result means the filter
// is absent. A malformed id, or more than limit distinct ids, is an error.
func ParseList(raw string, limit int) ([]uuid.UUID, error) {
	var out []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := uuid.Parse(part)
		if err != nil {
			return nil, fmt.Errorf("invalid id %q: %w", part, err)
		}
		if seen[id] {
			continue
		}
		if len(out) == limit {
			return nil, ErrTooMany
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

// Same reports whether want and got hold the same ids, each exactly once:
// the check a reorder request must pass before positions are rewritten,
// since a duplicate or a missing id would leave two rows on one position or
// a row without one.
func Same(want, got []uuid.UUID) bool {
	if len(want) != len(got) {
		return false
	}
	seen := make(map[uuid.UUID]bool, len(want))
	for _, id := range want {
		seen[id] = true
	}
	for _, id := range got {
		if !seen[id] {
			return false
		}
		delete(seen, id)
	}
	return len(seen) == 0
}
