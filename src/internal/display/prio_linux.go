//go:build linux

package display

import (
	"runtime"
	"syscall"
)

// LockThreadPriority bindet die aufrufende Goroutine an ihren Betriebssystem-Thread und setzt dessen
// nice-Wert (Linux: setpriority mit Thread-ID wirkt nur auf diesen Thread). Endet die Goroutine,
// beendet Go auch den Thread, die Priorität „wandert“ also nicht weiter.
func LockThreadPriority(nice int) {
	runtime.LockOSThread()
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), nice)
}
