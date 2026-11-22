package os

// Processes (docs/design/0036-files-processes.md decision 5): what
// os/exec reports. Process and ProcessState are Go's, without Wait,
// Release or Sys.

import (
	"errors"
	"syscall"
)

// NewFile returns a File owning the descriptor fd (closed on Close or
// when the File is destroyed), or nil if fd is negative.
func NewFile(fd int, name string) *File {
	if fd < 0 {
		return nil
	}
	return &File{h: fd + 1, name: name, direct: sysRegular(fd)}
}

// A Process is a started process (os/exec's Cmd.Process).
type Process struct {
	Pid int
}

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
func signum(sig ref[Signal]) int {
	switch s := sig.(type) {
	case syscall.Signal:
		return int(*s)
	}
	return -1
}

// Kill sends SIGKILL to the process.
func (p ref[Process]) Kill() error { return p.signal(syscall.SIGKILL) }

// Signal sends sig to the process.
func (p ref[Process]) Signal(sig Signal) error {
	n := signum(&sig)
	if n < 0 {
		return errors.New("os: unsupported signal type")
	}
	return p.signal(syscall.Signal(n))
}

func (p ref[Process]) signal(sig syscall.Signal) error {
	if err := syscall.Kill(p.Pid, sig); err != nil {
		if errno, ok := errors.As[syscall.Errno](&err); ok && *errno == syscall.ESRCH {
			return errProcessDone
		}
		return err
	}
	return nil
}

var errProcessDone = errors.New("os: process already finished")

// A ProcessState describes a process that has exited.
type ProcessState struct {
	pid    int
	status int // the raw wait status
}

// NewProcessState is used by os/exec (Go creates it in Process.Wait).
func NewProcessState(pid, status int) *ProcessState {
	return &ProcessState{pid: pid, status: status}
}

// Pid returns the process id.
func (p ref[ProcessState]) Pid() int { return p.pid }

// Exited reports whether the program exited (rather than being killed).
func (p ref[ProcessState]) Exited() bool { return p.status&0x7f == 0 }

// ExitCode returns the exit status, or -1 if the process was killed by a
// signal.
func (p ref[ProcessState]) ExitCode() int {
	if !p.Exited() {
		return -1
	}
	return (p.status >> 8) & 0xff
}

// Success reports whether the program exited with status 0.
func (p ref[ProcessState]) Success() bool { return p.Exited() && p.ExitCode() == 0 }

func (p ref[ProcessState]) signaled() bool {
	s := p.status & 0x7f
	return s != 0 && s != 0x7f
}

// String returns Go's form: "exit status 1", "signal: killed".
func (p ref[ProcessState]) String() string {
	switch {
	case p.Exited():
		return "exit status " + itoa(p.ExitCode())
	case p.signaled():
		s := "signal: " + syscall.Signal(p.status&0x7f).String()
		if p.status&0x80 != 0 {
			s += " (core dumped)"
		}
		return s
	}
	return "stop signal: " + syscall.Signal((p.status>>8)&0xff).String()
}
