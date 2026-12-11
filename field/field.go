package field

import (
	"sync"

	"github.com/ricochet2200/glimmer/core"
)

// Field is a reactive value cell used by garnish-generated model types
// under <projectDir>/models/. Each public field on a generated struct is a
// Field[T] so widgets can Get the current value, Set a new value, or
// Subscribe to changes — without hand-written getter/setter triples.
//
// The zero value is usable: it holds T's zero value and has no subscribers.
// Unsubscribe handles returned by Subscribe are idempotent — calling them
// twice is a no-op (the second call hits a nil slot and does nothing).
//
// **invariant:** Set publishes exactly once per call, after the new value
// is observable via Get; subscribers may call Get during their callback
// and will see the new value.
type Field[T any] struct {
	mu  sync.RWMutex
	val T
	pub core.Publisher[T]
}

// NewField returns a Field initialised to v. Equivalent to declaring a
// zero Field and calling Set(v) once with no subscribers attached.
func NewField[T any](v T) *Field[T] {
	return &Field[T]{val: v}
}

// Get returns the current value. Safe for concurrent use.
func (f *Field[T]) Get() T {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.val
}

// Set replaces the current value and notifies every subscriber. Safe for
// concurrent use; subscribers fire serially in registration order on the
// goroutine that called Set.
func (f *Field[T]) Set(v T) {
	f.mu.Lock()
	f.val = v
	f.mu.Unlock()
	f.pub.Publish(v)
}

// Subscribe registers fn to be called after every Set with the new value.
// Returns a handle that deregisters fn when called.
func (f *Field[T]) Subscribe(fn func(T)) func() {
	return f.pub.Subscribe(fn)
}
