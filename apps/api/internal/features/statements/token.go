package statements

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
)

// newTokenHash returns the value a new statement stores in
// statements.token_hash: the sha256 digest of 32 fresh bytes from
// crypto/rand. Nothing ever resolves a statement by this value any more —
// parents no longer receive a link — but the column is NOT NULL with a
// unique index, so every row still needs one. It is random rather than
// derived from the statement id or any configured key, so no later code
// change can reconstruct a token that once opened a statement.
func newTokenHash() ([]byte, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("generate statement token: %w", err)
	}
	sum := sha256.Sum256(raw[:])
	return sum[:], nil
}
