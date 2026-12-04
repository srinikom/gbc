//go:build gbc

package os

import (
	"errors"
	"syscall"
)

// A Signal is an operating-system signal (syscall.Signal implements it).
// It is cloneable (0039), so a package-level signal such as Interrupt can
// be copied: clone(os.Interrupt).
type Signal interface {
	cloneable
	String() string
	Signal() // to distinguish from other Stringers
}

// The signals every system has.
var (
	Interrupt Signal = new(syscall.SIGINT)
	Kill      Signal = new(syscall.SIGKILL)
)

// signum returns sig's number, or -1 if it is not a syscall.Signal.
// (GBC: the translator does not yet dereference a type switch's
// borrowed value binding.)
func signum(sig ref[Signal]) int {
	switch s := sig.(type) {
	case syscall.Signal:
		return int(*s)
	}
	return -1
}

// signal sends sig. (GBC: the translator does not yet dereference the
// borrowed target of errors.As in a comparison.)
func (p ref[Process]) signal(sig syscall.Signal) error {
	if err := syscall.Kill(p.Pid, sig); err != nil {
		if errno, ok := errors.As[syscall.Errno](&err); ok && *errno == syscall.ESRCH {
			return errProcessDone
		}
		return err
	}
	return nil
}
