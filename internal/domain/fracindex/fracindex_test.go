package fracindex

import "testing"

func TestBetweenOrdering(t *testing.T) {
	first, err := Between("", "")
	if err != nil {
		t.Fatal(err)
	}
	after, err := Between(first, "")
	if err != nil {
		t.Fatal(err)
	}
	before, err := Between("", first)
	if err != nil {
		t.Fatal(err)
	}
	mid, err := Between(before, first)
	if err != nil {
		t.Fatal(err)
	}
	if !(before < mid && mid < first && first < after) {
		t.Fatalf("broken order: %q < %q < %q < %q", before, mid, first, after)
	}

	// Repeated adjacent inserts must stay strictly ordered.
	lo, hi := "a", "b"
	for range 20 {
		m, err := Between(lo, hi)
		if err != nil {
			t.Fatal(err)
		}
		if !(lo < m && m < hi) {
			t.Fatalf("expected %q < %q < %q", lo, m, hi)
		}
		hi = m
	}
}

func TestBetweenRejectsInvalidOrder(t *testing.T) {
	if _, err := Between("b", "a"); err != ErrInvalidOrder {
		t.Fatalf("expected ErrInvalidOrder, got %v", err)
	}
}

func TestRebalance(t *testing.T) {
	keys := Rebalance(100)
	if len(keys) != 100 {
		t.Fatalf("expected 100 keys, got %d", len(keys))
	}
	for i := 1; i < len(keys); i++ {
		if keys[i-1] >= keys[i] {
			t.Fatalf("non-increasing at %d: %q >= %q", i, keys[i-1], keys[i])
		}
	}
	if len(keys[len(keys)-1]) > 4 {
		t.Fatalf("expected compact keys after rebalance, got %q", keys[len(keys)-1])
	}
}
