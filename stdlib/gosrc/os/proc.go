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
//
//gbc:param name=own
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

// Kill sends SIGKILL to the process.
func (p *Process) Kill() error { return p.signal(syscall.SIGKILL) }

// Signal sends sig to the process.
//
//gbc:param sig=own
func (p *Process) Signal(sig Signal) error {
	n := signum(sig)
	if n < 0 {
		return errors.New("os: unsupported signal type")
	}
	return p.signal(syscall.Signal(n))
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
func (p *ProcessState) Pid() int { return p.pid }

// Exited reports whether the program exited (rather than being killed).
func (p *ProcessState) Exited() bool { return p.status&0x7f == 0 }

// ExitCode returns the exit status, or -1 if the process was killed by a
// signal.
func (p *ProcessState) ExitCode() int {
	if !p.Exited() {
		return -1
	}
	return (p.status >> 8) & 0xff
}

// Success reports whether the program exited with status 0.
func (p *ProcessState) Success() bool { return p.Exited() && p.ExitCode() == 0 }

func (p *ProcessState) signaled() bool {
	s := p.status & 0x7f
	return s != 0 && s != 0x7f
}

// String returns Go's form: "exit status 1", "signal: killed".
func (p *ProcessState) String() string {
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

// Getppid returns the process id of the caller's parent.
func Getppid() int { return syscall.Getppid() }

// Getuid returns the numeric user id of the caller.
func Getuid() int { return syscall.Getuid() }

// Geteuid returns the numeric effective user id of the caller.
func Geteuid() int { return syscall.Geteuid() }

// Getgid returns the numeric group id of the caller.
func Getgid() int { return syscall.Getgid() }

// Getegid returns the numeric effective group id of the caller.
func Getegid() int { return syscall.Getegid() }

// Getpagesize returns the underlying system's memory page size.
func Getpagesize() int { return syscall.Getpagesize() }

// Getgroups returns a list of the numeric ids of groups that the caller
// belongs to.
func Getgroups() ([]int, error) {
	gids, err := syscall.Getgroups()
	if err != nil {
		return nil, &SyscallError{Syscall: "getgroups", Err: err}
	}
	return gids, nil
}
