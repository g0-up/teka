package schedulelinks

import (
	"crypto/rand"
	"encoding/base64"
)

const (
	tokenBytes = 32
	// tokenLength is the unpadded base64url length of tokenBytes; the table's
	// CHECK constraint pins the same number.
	tokenLength = 43
)

// newToken draws a fresh link token from the system CSPRNG. Nothing about the
// class or the center goes into it, so one token says nothing about another.
func newToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// ValidShape reports whether token could have come from newToken, so a
// request carrying anything else is refused before a query runs.
func ValidShape(token string) bool {
	if len(token) != tokenLength {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}
