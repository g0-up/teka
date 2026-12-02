package statements

import (
	"bytes"
	"testing"
)

func TestNewTokenHashIsSHA256Sized(t *testing.T) {
	h, err := newTokenHash()
	if err != nil {
		t.Fatalf("newTokenHash: %v", err)
	}
	if len(h) != 32 {
		t.Fatalf("len = %d, want 32", len(h))
	}
}

// Every statement row carries a unique token_hash, so two calls must never
// collide.
func TestNewTokenHashIsRandomPerCall(t *testing.T) {
	a, err := newTokenHash()
	if err != nil {
		t.Fatalf("newTokenHash: %v", err)
	}
	b, err := newTokenHash()
	if err != nil {
		t.Fatalf("newTokenHash: %v", err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("two calls returned the same hash")
	}
}
