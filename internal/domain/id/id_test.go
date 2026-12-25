package id

import (
	"testing"
	"time"
)

func TestNewULIDMonotonic(t *testing.T) {
	now := time.Now().UTC()
	prev := NewULIDAt(now)
	if len(prev) != 26 {
		t.Fatalf("expected 26 chars, got %d", len(prev))
	}
	for range 100 {
		curr := NewULIDAt(now)
		if curr <= prev {
			t.Fatalf("expected monotonic increase: prev=%s curr=%s", prev, curr)
		}
		prev = curr
	}
}

func TestNewShortCode(t *testing.T) {
	code := NewShortCode(12)
	if len(code) != 12 {
		t.Fatalf("expected 12 chars, got %d", len(code))
	}
	other := NewShortCode(12)
	if code == other {
		t.Fatalf("unexpected collision for 12-char CSPRNG Base62 short codes")
	}
}
