// Package quota is a fail-closed budget guard: when the remaining budget
// cannot be proven, work that spends quota does not start.
package quota

import (
	"errors"
	"sync"
)

var ErrExhausted = errors.New("quota exhausted: fail-closed, work not started")

// Budget tracks a finite pool of units (tokens, calls, minutes).
type Budget struct {
	mu        sync.Mutex
	remaining int64
}

// New returns a budget with the given number of units.
func New(units int64) *Budget {
	return &Budget{remaining: units}
}

// Spend reserves units or fails closed without partial spends.
func (b *Budget) Spend(units int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if units < 0 || units > b.remaining {
		return ErrExhausted
	}
	b.remaining -= units
	return nil
}

// Remaining reports the units left.
func (b *Budget) Remaining() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.remaining
}
