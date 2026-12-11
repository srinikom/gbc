package os

// Processes (docs/design/0036-files-processes.md decision 5; M99 T13,
// docs/design/0078-os-net-http-slog-coverage.md decision 15):
// StartProcess, FindProcess, Process (Signal, Kill, Wait, Release) and
// ProcessState, Go's API over posix_spawn and wait4.
//
// A Process keeps its status (running, done, released) in a procState
// shared by its copies (an arc: a copy of a *Process, as the translator
// makes where Go copies the pointer, clones it) and guarded by a mutex,
// so one goroutine may Wait while another signals, as in Go. Wait
// blocks in waitid(WNOWAIT) without the lock, then reaps the child under
// it; Signal sends under the lock. So a signal is never sent to the pid
// of a child Wait has reaped (and the system may have reused): after
// Wait it returns ErrProcessDone.

import (
	"errors"
	"sync"
	"syscall"
	"time"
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

// DupFile returns a new File owning a duplicate (close-on-exec) of f's
// descriptor, or nil if f is closed. GBC only: the translator writes it
// for a file of a ProcAttr's Files that the program uses again (Go's
// shared pointer; the child receives the same open file either way).
func DupFile(f *File) *File {
	if f.h == 0 {
		return nil
	}
	fd := sysDup(f.h - 1)
	if fd < 0 {
		return nil
	}
	return &File{h: fd + 1, name: f.name, std: f.std, direct: f.direct}
}

// ErrProcessDone indicates a Process has finished.
var ErrProcessDone = errors.New("os: process already finished")

// errProcessReleased indicates a Process has been released.
var errProcessReleased = errors.New("os: process already released")

// ErrNoHandle indicates a Process has no handle (Go's; GBC's processes
// never have one: Process.WithHandle is out of scope by design).
var ErrNoHandle = errors.New("os: process handle unavailable")

const (
	statusOK       = 0
	statusDone     = 1
	statusReleased = 2
)

// procState is a process's status, shared by every copy of its Process.
//
//gbc:shared arc
type procState struct {
	mu     sync.Mutex //gbc:guards status
	status int
}

// A Process is a process started by StartProcess (or os/exec) or found
// by FindProcess.
type Process struct {
	Pid int
	s   *procState
}

func newProcess(pid int, status int) *Process {
	return &Process{Pid: pid, s: &procState{status: status}}
}

// FindProcess looks for a running process by its pid. On Unix it always
// succeeds: a process that does not exist is returned finished, so
// Signal and Wait report it.
func FindProcess(pid int) (*Process, error) {
	if pid <= 0 {
		return &Process{Pid: pid}, nil // Go's PID-only process
	}
	if sysKill(pid, 0) == -int(syscall.ESRCH) {
		return newProcess(pid, statusDone), nil
	}
	return newProcess(pid, statusOK), nil
}

// A ProcAttr holds the attributes of a process started by StartProcess.
// (GBC: no Sys field, as syscall.SysProcAttr is not provided.)
type ProcAttr struct {
	// Dir is the child's working directory ("": the caller's).
	Dir string
	// Env is the child's environment (nil: the caller's, os.Environ).
	Env []string
	// Files are the child's open files: Files[i] becomes descriptor i;
	// a nil entry is closed in the child. StartProcess borrows them.
	Files []*File
}

// nulList is xs as NUL-terminated strings.
//
//gbc:param xs=view
func nulList(xs []string) []byte {
	var b []byte
	for i := range xs {
		for k := 0; k < len(xs[i]); k++ {
			b = append(b, xs[i][k])
		}
		b = append(b, 0)
	}
	return b
}

// StartProcess starts the program name with arguments argv (argv[0] is
// conventionally the program name) and the attributes attr. It is a
// low-level interface: os/exec is the usual one. The child receives the
// files of attr.Files as its descriptors 0, 1, .... (GBC: StartProcess
// owns attr, so its files are closed when it returns; the translator
// gives a file the program uses again as a duplicate, DupFile.)
//
//gbc:param name=ref argv=view attr=own
func StartProcess(name string, argv []string, attr *ProcAttr) (*Process, error) {
	if attr.Dir != "" {
		b := sysStat(attr.Dir, true)
		if e := int(le64(b, 0)); e != 0 {
			return nil, pathErr("chdir", attr.Dir, e)
		}
	}
	a := nulList(argv)
	var env []byte
	if attr.Env != nil {
		env = nulList(attr.Env)
	} else {
		all := Environ()
		env = nulList(all)
	}
	var fds []byte
	for i := range attr.Files {
		fd := -1
		if attr.Files[i] != nil && attr.Files[i].h != 0 {
			fd = attr.Files[i].h - 1
		}
		fds = append(fds, byte(fd), byte(fd>>8), byte(fd>>16), byte(fd>>24))
	}
	pid := sysSpawn(name, a[:], env[:], attr.Dir, fds[:])
	if pid < 0 {
		return nil, pathErr("fork/exec", name, -pid)
	}
	return newProcess(pid, statusOK), nil
}

// Kill causes the process to exit immediately (SIGKILL).
func (p *Process) Kill() error { return p.signal(int(syscall.SIGKILL)) }

// Signal sends sig to the process.
//
//gbc:param sig=ref
func (p *Process) Signal(sig Signal) error {
	n := signum(sig)
	if n < 0 {
		return errors.New("os: unsupported signal type")
	}
	return p.signal(n)
}

func (p *Process) signal(sig int) error {
	if p.s != nil {
		return p.s.signal(p.Pid, sig)
	}
	if p.Pid == -1 {
		return errProcessReleased
	}
	if p.Pid == 0 {
		return errors.New("os: process not initialized")
	}
	return killErr(sysKill(p.Pid, sig))
}

// signal sends sig to pid unless the process is done or released, under
// the lock Wait reaps the child under.
func (s *procState) signal(pid int, sig int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.status {
	case statusDone:
		return ErrProcessDone
	case statusReleased:
		return errProcessReleased
	}
	return killErr(sysKill(pid, sig))
}

func killErr(r int) error {
	if r == -int(syscall.ESRCH) {
		return ErrProcessDone
	}
	if r < 0 {
		return newErrno(Errno(-r))
	}
	return nil
}

// status returns the process's status.
func (s *procState) get() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// release marks the process released unless it is done; it returns the
// old status.
func (s *procState) release() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.status
	if old == statusOK {
		s.status = statusReleased
	}
	return old
}

// Wait waits for the process to exit and returns its state. A process
// can be waited for once: a second Wait returns an error.
func (p *Process) Wait() (*ProcessState, error) {
	st := statusOK
	if p.s != nil {
		st = p.s.get()
	}
	switch st {
	case statusDone:
		return nil, NewSyscallError("wait", newErrno(syscall.ECHILD))
	case statusReleased:
		return nil, newErrno(syscall.EINVAL)
	}
	for {
		// block (without the lock, so Signal works meanwhile) until the
		// child can be reaped
		if e := sysWaitable(p.Pid); e < 0 {
			return nil, NewSyscallError("waitid", newErrno(Errno(-e)))
		}
		var b []byte
		if p.s == nil {
			b = sysWait4(p.Pid)
		} else {
			b = p.s.reap(p.Pid)
		}
		if len(b) == 0 {
			continue // another child with the reused pid: wait again
		}
		r := int(le64(b, 0))
		if r < 0 {
			return nil, NewSyscallError("wait", newErrno(Errno(-r)))
		}
		var ru syscall.Rusage
		ru.Utime.Sec = le64(b, 16)
		ru.Utime.Usec = le64(b, 24)
		ru.Stime.Sec = le64(b, 32)
		ru.Stime.Usec = le64(b, 40)
		ru.Maxrss = le64(b, 48)
		ru.Ixrss = le64(b, 56)
		ru.Idrss = le64(b, 64)
		ru.Isrss = le64(b, 72)
		ru.Minflt = le64(b, 80)
		ru.Majflt = le64(b, 88)
		ru.Nswap = le64(b, 96)
		ru.Inblock = le64(b, 104)
		ru.Oublock = le64(b, 112)
		ru.Msgsnd = le64(b, 120)
		ru.Msgrcv = le64(b, 128)
		ru.Nsignals = le64(b, 136)
		ru.Nvcsw = le64(b, 144)
		ru.Nivcsw = le64(b, 152)
		return &ProcessState{pid: r, status: syscall.WaitStatus(uint32(le64(b, 8))), rusage: ru}, nil
	}
}

// reap reaps the waitable child pid under the lock Signal sends under,
// and marks the process done; it returns wait4's result (sysWait4), or
// nothing if pid is not waitable after all.
func (s *procState) reap(pid int) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status != statusOK {
		return sysWait4Result(-int(syscall.ECHILD))
	}
	b := sysWait4(pid)
	if len(b) != 0 {
		s.status = statusDone // reaped, or not our child: never signalled again
	}
	return b
}

// sysWait4Result is sysWait4's form of the error -errno.
func sysWait4Result(r int) []byte {
	b := make([]byte, 160)
	for k := 0; k < 8; k++ {
		b[k] = byte(r >> (8 * k))
	}
	return b
}

// Release releases the process's resources; the Process cannot be used
// afterwards (Signal and Wait report it). It does not wait for it.
func (p *Process) Release() error {
	p.Pid = -1
	if p.s != nil {
		p.s.release()
	}
	return nil
}

// A ProcessState describes a process that has exited, as Wait reports
// it.
type ProcessState struct {
	pid    int
	status syscall.WaitStatus
	rusage syscall.Rusage
}

// Pid returns the process id of the exited process.
func (p *ProcessState) Pid() int { return p.pid }

// Exited reports whether the program has exited (rather than being
// killed by a signal).
func (p *ProcessState) Exited() bool { return p.status.Exited() }

// ExitCode returns the exit code of the exited process, or -1 if it
// was killed by a signal (or p is nil).
func (p *ProcessState) ExitCode() int {
	if p == nil {
		return -1
	}
	return p.status.ExitStatus()
}

// Success reports whether the program exited successfully.
func (p *ProcessState) Success() bool { return p.status.ExitStatus() == 0 }

// Sys returns the exit information: a syscall.WaitStatus.
func (p *ProcessState) Sys() any { return p.status }

// SysUsage returns the resource usage of the exited process: a
// *syscall.Rusage. (GBC: a copy each call; Go returns the same pointer.)
func (p *ProcessState) SysUsage() any {
	ru := new(syscall.Rusage)
	*ru = p.rusage
	return ru
}

// UserTime returns the user CPU time of the exited process and its
// children.
func (p *ProcessState) UserTime() time.Duration {
	return time.Duration(p.rusage.Utime.Nano()) * time.Nanosecond
}

// SystemTime returns the system CPU time of the exited process and its
// children.
func (p *ProcessState) SystemTime() time.Duration {
	return time.Duration(p.rusage.Stime.Nano()) * time.Nanosecond
}

// String returns Go's form: "exit status 1", "signal: killed".
func (p *ProcessState) String() string {
	if p == nil {
		return "<nil>"
	}
	status := p.status
	res := ""
	switch {
	case status.Exited():
		res = "exit status " + itoa(status.ExitStatus())
	case status.Signaled():
		res = "signal: " + status.Signal().String()
	case status.Stopped():
		res = "stop signal: " + status.StopSignal().String()
		if status.StopSignal() == syscall.SIGTRAP && status.TrapCause() != 0 {
			res += " (trap " + itoa(status.TrapCause()) + ")"
		}
	case status.Continued():
		res = "continued"
	}
	if status.CoreDump() {
		res += " (core dumped)"
	}
	return res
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
