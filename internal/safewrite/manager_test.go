package safewrite

import (
	"testing"
	"time"
)

func TestCountNonEmpty(t *testing.T) {
	values := [][]any{{"a", "", nil}, {1, false, "0"}}
	if got := CountNonEmpty(values); got != 4 {
		t.Fatalf("CountNonEmpty() = %d, want 4", got)
	}
}

func TestValuesEqual(t *testing.T) {
	a := [][]any{{"1", 2}, {true, "x"}}
	b := [][]any{{"1", 2}, {true, "x"}}
	if !ValuesEqual(a, b) {
		t.Fatalf("ValuesEqual() = false, want true")
	}

	c := [][]any{{"1", 2}, {true, "y"}}
	if ValuesEqual(a, c) {
		t.Fatalf("ValuesEqual() = true, want false")
	}
}

func TestPendingTTL(t *testing.T) {
	m := NewManager(50 * time.Millisecond)
	op, err := m.Create(PendingWrite{SpreadsheetID: "sid", Range: "A1", Values: [][]any{{"x"}}})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if _, ok := m.Get(op.ID); !ok {
		t.Fatalf("Get() not found just after create")
	}

	time.Sleep(80 * time.Millisecond)
	if _, ok := m.Get(op.ID); ok {
		t.Fatalf("Get() found expired operation")
	}
}
