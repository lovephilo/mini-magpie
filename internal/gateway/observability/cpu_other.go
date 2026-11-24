//go:build !unix

package observability

import "time"

// ProcessCPU: this system doesn't say what the process used.
func ProcessCPU() (time.Duration, bool) { return 0, false }
