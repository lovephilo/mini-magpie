package pii

import "github.com/lovephilo/mini-magpie/internal/rosetta"

// translated says magpie runs under Rosetta: an Intel build on Apple
// silicon. Tests replace it.
var translated = rosetta.Translated

// emulated is always false on macOS and Linux (kept only as a test hook).
var emulated = func() bool { return false }
