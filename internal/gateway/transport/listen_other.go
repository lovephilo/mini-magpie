//go:build !darwin && !linux

package transport

import "syscall"

// Elsewhere a second process can't share the port: the handover is a
// plain restart.
func ReusePort(_, _ string, _ syscall.RawConn) error { return nil }
