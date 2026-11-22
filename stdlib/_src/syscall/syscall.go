// Package syscall: GBC standard library (docs/design/0036-files-
// processes.md decision 6). A minimal package, not Go's: signal numbers
// and names, Exec, Kill, Getpid, Errno. Linux only.
package syscall

func sysExec(path ref[string], argv view[byte], env view[byte]) int // only returns on failure: -errno
func sysKill(pid int, sig int) int
func sysGetpid() int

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

// An Errno is an error number from a system call.
type Errno int

func (e Errno) Error() string { return errnoText(int(e)) }

func errnoText(e int) string {
	switch e {
	case 1:
		return "operation not permitted"
	case 2:
		return "no such file or directory"
	case 3:
		return "no such process"
	case 7:
		return "argument list too long"
	case 8:
		return "exec format error"
	case 13:
		return "permission denied"
	case 14:
		return "bad address"
	case 20:
		return "not a directory"
	case 21:
		return "is a directory"
	case 22:
		return "invalid argument"
	}
	return "errno " + itoa(e)
}

// ESRCH: no such process (Kill of a reaped process).
const ESRCH Errno = 3

func nulList(xs view[string]) []byte {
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
func Exec(argv0 ref[string], argv view[string], envv view[string]) error {
	a := nulList(argv)
	e := nulList(envv)
	r := sysExec(argv0, a[:], e[:])
	return new(Errno(-r))
}

// Kill sends sig to the process pid (sig 0 only checks that it exists).
func Kill(pid int, sig Signal) error {
	if r := sysKill(pid, int(sig)); r < 0 {
		return new(Errno(-r))
	}
	return nil
}

// Getpid returns the process id.
func Getpid() int { return sysGetpid() }
