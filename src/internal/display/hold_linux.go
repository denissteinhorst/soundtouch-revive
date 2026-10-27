//go:build linux

package display

import (
	"errors"
	"syscall"
	"time"
)

const (
	ptraceSeize     = 0x4206
	ptraceInterrupt = 0x4207
	wAll            = 0x40000000 // __WALL: auch Threads anderer Prozesse abwarten
)

func ptrace(req, tid int) error {
	if _, _, e := syscall.RawSyscall6(syscall.SYS_PTRACE, uintptr(req), uintptr(tid), 0, 0, 0, 0); e != 0 {
		return e
	}
	return nil
}

// waitStop wartet bis zu 1 s, bis der Thread steht (ptrace-stop).
func waitStop(tid int) error {
	for i := 0; i < 200; i++ {
		var ws syscall.WaitStatus
		if p, err := syscall.Wait4(tid, &ws, syscall.WNOHANG|wAll, nil); err != nil {
			return err
		} else if p == tid && ws.Stopped() {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return errors.New("Thread hält nicht an")
}

// ptraceStop hängt sich an genau diesen Thread und hält ihn an (ohne Signal an den Prozess).
func ptraceStop(tid int) error {
	if err := ptrace(ptraceSeize, tid); err != nil {
		return err
	}
	if err := ptrace(ptraceInterrupt, tid); err != nil {
		_ = syscall.PtraceDetach(tid)
		return err
	}
	return waitStop(tid)
}

// ptraceRelease lässt den Thread weiterlaufen und löst die Bindung. Steht er (noch) nicht, wird er
// zuerst angehalten, denn PTRACE_DETACH geht nur im Stopp.
func ptraceRelease(tid int) error {
	if err := syscall.PtraceDetach(tid); err == nil {
		return nil
	}
	if ptrace(ptraceInterrupt, tid) != nil {
		return nil // Thread existiert nicht mehr bzw. ist nicht mehr gebunden
	}
	if err := waitStop(tid); err != nil {
		return err
	}
	return syscall.PtraceDetach(tid)
}
