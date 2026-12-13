package quota

import (
	"errors"
	"testing"
)

func TestBudgetFailClosed(t *testing.T) {
	b := New(10)
	if err := b.Spend(4); err != nil {
		t.Fatal(err)
	}
	if err := b.Spend(7); !errors.Is(err, ErrExhausted) {
		t.Fatalf("expected ErrExhausted, got %v", err)
	}
	if b.Remaining() != 6 {
		t.Fatalf("failed spend must not deduct, remaining=%d", b.Remaining())
	}
}
