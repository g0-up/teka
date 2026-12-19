package schedulelinks

import (
	"strings"
	"testing"
)

func TestNewTokenIsWellFormedAndUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		token, err := newToken()
		if err != nil {
			t.Fatalf("newToken: %v", err)
		}
		if !ValidShape(token) {
			t.Fatalf("newToken produced a token ValidShape rejects: %q", token)
		}
		if seen[token] {
			t.Fatalf("newToken repeated %q", token)
		}
		seen[token] = true
	}
}

func TestValidShape(t *testing.T) {
	good := strings.Repeat("aZ0-_", 8) + "abc"
	cases := map[string]bool{
		good:                             true,
		"":                               false,
		good[:42]:                        false,
		good + "a":                       false,
		good[:42] + "=":                  false,
		good[:42] + "+":                  false,
		good[:42] + "/":                  false,
		good[:42] + " ":                  false,
		good[:41] + "é":                  false,
		strings.Repeat("a", 42) + "\x00": false,
	}
	for token, want := range cases {
		if got := ValidShape(token); got != want {
			t.Errorf("ValidShape(%q) = %v, want %v", token, got, want)
		}
	}
}
