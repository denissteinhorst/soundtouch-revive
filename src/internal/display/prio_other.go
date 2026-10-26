//go:build !linux

package display

import "runtime"

// LockThreadPriority: außerhalb von Linux nur Thread-Bindung (für Tests auf dem Mac).
func LockThreadPriority(nice int) { runtime.LockOSThread() }
