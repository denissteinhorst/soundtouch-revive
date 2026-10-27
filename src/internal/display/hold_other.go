//go:build !linux

package display

import "errors"

func ptraceStop(tid int) error    { return errors.New("nur unter Linux") }
func ptraceRelease(tid int) error { return nil }
