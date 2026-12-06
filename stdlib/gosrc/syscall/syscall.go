// Package syscall: GBC standard library (docs/design/0036-files-
// processes.md decision 6, docs/design/0068-os-runtime-extras.md
// decision 1). A small package, not Go's: signal numbers and names,
// Exec, Kill, Exit, the process's identity (Getpid, Getppid, Getuid,
// Geteuid, Getgid, Getegid, Getgroups), Getpagesize, and Errno with
// Go's constants and messages. Linux only.
//
// Written in Go and lowered by go run ./stdlib/lower (M53 T4, M84 T1);
// the externs are in extern_gbc.go.
package syscall

import "io/fs"

// A Signal is a signal number (os.Signal's implementation).
type Signal int

// Linux signal numbers.
const (
	SIGHUP    Signal = 1
	SIGINT    Signal = 2
	SIGQUIT   Signal = 3
	SIGILL    Signal = 4
	SIGTRAP   Signal = 5
	SIGABRT   Signal = 6
	SIGBUS    Signal = 7
	SIGFPE    Signal = 8
	SIGKILL   Signal = 9
	SIGUSR1   Signal = 10
	SIGSEGV   Signal = 11
	SIGUSR2   Signal = 12
	SIGPIPE   Signal = 13
	SIGALRM   Signal = 14
	SIGTERM   Signal = 15
	SIGSTKFLT Signal = 16
	SIGCHLD   Signal = 17
	SIGCONT   Signal = 18
	SIGSTOP   Signal = 19
	SIGTSTP   Signal = 20
	SIGTTIN   Signal = 21
	SIGTTOU   Signal = 22
	SIGURG    Signal = 23
	SIGXCPU   Signal = 24
	SIGXFSZ   Signal = 25
	SIGVTALRM Signal = 26
	SIGPROF   Signal = 27
	SIGWINCH  Signal = 28
	SIGIO     Signal = 29
	SIGPWR    Signal = 30
	SIGSYS    Signal = 31
)

// Signal makes Signal an os.Signal.
func (s Signal) Signal() {}

// String returns Go's description ("interrupt", "terminated").
func (s Signal) String() string {
	switch s {
	case SIGHUP:
		return "hangup"
	case SIGINT:
		return "interrupt"
	case SIGQUIT:
		return "quit"
	case SIGILL:
		return "illegal instruction"
	case SIGTRAP:
		return "trace/breakpoint trap"
	case SIGABRT:
		return "aborted"
	case SIGBUS:
		return "bus error"
	case SIGFPE:
		return "floating point exception"
	case SIGKILL:
		return "killed"
	case SIGUSR1:
		return "user defined signal 1"
	case SIGSEGV:
		return "segmentation fault"
	case SIGUSR2:
		return "user defined signal 2"
	case SIGPIPE:
		return "broken pipe"
	case SIGALRM:
		return "alarm clock"
	case SIGTERM:
		return "terminated"
	case SIGSTKFLT:
		return "stack fault"
	case SIGCHLD:
		return "child exited"
	case SIGCONT:
		return "continued"
	case SIGSTOP:
		return "stopped (signal)"
	case SIGTSTP:
		return "stopped"
	case SIGTTIN:
		return "stopped (tty input)"
	case SIGTTOU:
		return "stopped (tty output)"
	case SIGURG:
		return "urgent I/O condition"
	case SIGXCPU:
		return "CPU time limit exceeded"
	case SIGXFSZ:
		return "file size limit exceeded"
	case SIGVTALRM:
		return "virtual timer expired"
	case SIGPROF:
		return "profiling timer expired"
	case SIGWINCH:
		return "window changed"
	case SIGIO:
		return "I/O possible"
	case SIGPWR:
		return "power failure"
	case SIGSYS:
		return "bad system call"
	}
	return "signal " + itoa(int(s))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// An Errno is an error number from a system call (Go's is a uintptr;
// GBC has none, so it is an int).
type Errno int

// Error returns Go's message for the error number.
func (e Errno) Error() string {
	if 0 <= int(e) && int(e) < len(errorTable) {
		s := errorTable[e]
		if s != "" {
			return s
		}
	}
	return "errno " + itoa(int(e))
}

// Is reports whether e is one of the portable errors of io/fs
// (errors.Is(err, fs.ErrNotExist)).
func (e Errno) Is(target error) bool {
	switch e {
	case EACCES, EPERM:
		return target == fs.ErrPermission
	case EEXIST, ENOTEMPTY:
		return target == fs.ErrExist
	case ENOENT:
		return target == fs.ErrNotExist
	}
	return false
}

// Temporary reports whether the error is temporary (Go's list).
func (e Errno) Temporary() bool {
	return e == EINTR || e == EMFILE || e == ENFILE || e.Timeout()
}

// Timeout reports whether the error is a timeout.
func (e Errno) Timeout() bool {
	return e == EAGAIN || e == EWOULDBLOCK || e == ETIMEDOUT
}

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

// Exec replaces the current process with argv0 run with argv and the
// environment envv (no PATH search: see os/exec.LookPath). It returns
// only on failure.
func Exec(argv0 string, argv []string, envv []string) error {
	a := nulList(argv)
	e := nulList(envv)
	r := sysExec(argv0, a[:], e[:])
	return Errno(-r)
}

// Kill sends sig to the process pid (sig 0 only checks that it exists).
func Kill(pid int, sig Signal) error {
	if r := sysKill(pid, int(sig)); r < 0 {
		return Errno(-r)
	}
	return nil
}

// Getpid returns the process id.
func Getpid() int { return sysGetpid() }

// Getppid returns the parent's process id.
func Getppid() int { return sysGetppid() }

// Getuid returns the real user id of the caller.
func Getuid() int { return sysGetid(0) }

// Geteuid returns the effective user id of the caller.
func Geteuid() int { return sysGetid(1) }

// Getgid returns the real group id of the caller.
func Getgid() int { return sysGetid(2) }

// Getegid returns the effective group id of the caller.
func Getegid() int { return sysGetid(3) }

// Getpagesize returns the memory page size.
func Getpagesize() int { return sysGetpagesize() }

// Getgroups returns the supplementary group ids of the caller.
func Getgroups() (gids []int, err error) {
	for {
		n := sysNgroups()
		if n < 0 {
			return nil, Errno(-n)
		}
		if n == 0 {
			return nil, nil
		}
		buf := make([]byte, 4*n)
		m := sysGetgroups(buf[:])
		if m >= 0 {
			gids = make([]int, m)
			for i := range gids {
				gids[i] = int(uint32(buf[4*i]) | uint32(buf[4*i+1])<<8 | uint32(buf[4*i+2])<<16 | uint32(buf[4*i+3])<<24)
			}
			return gids, nil
		}
		if Errno(-m) != EINVAL {
			return nil, Errno(-m)
		}
		// the list grew between the two calls: retry
	}
}

// Exit causes the current process to exit with the given status code,
// without running deferred calls (buffered standard output is flushed,
// as os.Exit does).
func Exit(code int) { sysExit(code) }
