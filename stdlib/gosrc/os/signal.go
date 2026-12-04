//go:build !gbc

package os

import "syscall"

// Go's spelling of signal_gbc.go, which GBC compiles instead: GBC's
// Signal is cloneable (0039), which Go cannot say, and signum and
// signal read borrowed values the translator does not yet dereference.

// A Signal is an operating-system signal (syscall.Signal implements it).
type Signal interface {
	String() string
	Signal() // to distinguish from other Stringers
}

// The signals every system has.
var (
	Interrupt Signal = syscall.SIGINT
	Kill      Signal = syscall.SIGKILL
)

// signum returns sig's number, or -1 if it is not a syscall.Signal.
//
//gbc:param sig=ref
func signum(sig Signal) int {
	switch s := sig.(type) {
	case syscall.Signal:
		return int(s)
	}
	return -1
}

func (p *Process) signal(sig syscall.Signal) error {
	if err := syscall.Kill(p.Pid, sig); err != nil {
		if errno, ok := err.(syscall.Errno); ok && errno == syscall.ESRCH {
			return errProcessDone
		}
		return err
	}
	return nil
}
