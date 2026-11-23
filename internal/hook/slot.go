// Package hook provides concurrency-safe callback slots for cross-package
// extension ports without exposing unsynchronized mutable func globals.
package hook

import (
	"reflect"
	"sync/atomic"
)

// Slot holds an optional callback of type F safely across concurrent readers
// and writers. Reads are a single lock-free atomic load.
type Slot[F any] struct {
	p atomic.Pointer[F]
}

// Set replaces the stored callback (treating a nil value as unset) and
// returns a function that restores the previous value.
func (s *Slot[F]) Set(fn F) (restore func()) {
	var next *F
	if !isNil(fn) {
		next = &fn
	}
	prev := s.p.Swap(next)
	return func() { s.p.Store(prev) }
}

// Get returns the currently installed callback, if any.
func (s *Slot[F]) Get() (F, bool) {
	if p := s.p.Load(); p != nil {
		return *p, true
	}
	var zero F
	return zero, false
}

// IsSet reports whether a non-nil callback is currently installed.
func (s *Slot[F]) IsSet() bool { return s.p.Load() != nil }

// Snapshot captures the current slot state without modifying it and returns
// a function that restores that state.
func (s *Slot[F]) Snapshot() (restore func()) {
	prev := s.p.Load()
	return func() { s.p.Store(prev) }
}

func isNil[F any](fn F) bool {
	v := reflect.ValueOf(fn)
	if !v.IsValid() {
		return true
	}
	switch v.Kind() {
	case reflect.Func, reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Chan:
		return v.IsNil()
	}
	return false
}
