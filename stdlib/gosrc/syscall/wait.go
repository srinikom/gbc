package syscall

// Wait statuses and resource usage (M99 T13, docs/design/0078-os-net-
// http-slog-coverage.md decision 15): what os.ProcessState.Sys and
// SysUsage hold. Go's syscall_linux.go and ztypes_linux_amd64.go.

// A WaitStatus is a raw wait status (Linux).
type WaitStatus uint32

const (
	waitMask    = 0x7F
	waitCore    = 0x80
	waitExited  = 0x00
	waitStopped = 0x7F
	waitShift   = 8
)

// Exited reports whether the process exited normally.
func (w WaitStatus) Exited() bool { return w&waitMask == waitExited }

// Signaled reports whether the process was terminated by a signal.
func (w WaitStatus) Signaled() bool { return w&waitMask != waitStopped && w&waitMask != waitExited }

// Stopped reports whether the process is stopped.
func (w WaitStatus) Stopped() bool { return w&0xFF == waitStopped }

// Continued reports whether the process was continued by SIGCONT.
func (w WaitStatus) Continued() bool { return w == 0xFFFF }

// CoreDump reports whether the terminated process dumped core.
func (w WaitStatus) CoreDump() bool { return w.Signaled() && w&waitCore != 0 }

// ExitStatus returns the exit status, or -1 if the process did not exit.
func (w WaitStatus) ExitStatus() int {
	if !w.Exited() {
		return -1
	}
	return int(w>>waitShift) & 0xFF
}

// Signal returns the terminating signal, or -1.
func (w WaitStatus) Signal() Signal {
	if !w.Signaled() {
		return -1
	}
	return Signal(w & waitMask)
}

// StopSignal returns the signal that stopped the process, or -1.
func (w WaitStatus) StopSignal() Signal {
	if !w.Stopped() {
		return -1
	}
	return Signal(w>>waitShift) & 0xFF
}

// TrapCause returns the ptrace event of a SIGTRAP stop, or -1.
func (w WaitStatus) TrapCause() int {
	if w.StopSignal() != SIGTRAP {
		return -1
	}
	return int(w>>waitShift) >> 8
}

// A Timeval is a time in seconds and microseconds.
type Timeval struct {
	Sec  int64
	Usec int64
}

// Unix returns the time in seconds and nanoseconds.
func (tv *Timeval) Unix() (sec int64, nsec int64) {
	return tv.Sec, tv.Usec * 1000
}

// Nano returns the time in nanoseconds.
func (tv *Timeval) Nano() int64 {
	return tv.Sec*1e9 + tv.Usec*1000
}

// NsecToTimeval converts nanoseconds to a Timeval (microseconds rounded
// up, as Go's).
func NsecToTimeval(nsec int64) Timeval {
	nsec += 999 // round up to microsecond
	usec := nsec % 1e9 / 1e3
	sec := nsec / 1e9
	if usec < 0 {
		usec += 1e6
		sec--
	}
	return Timeval{Sec: sec, Usec: usec}
}

// A Rusage is the resource usage of a process (getrusage(2), wait4(2)).
type Rusage struct {
	Utime    Timeval
	Stime    Timeval
	Maxrss   int64
	Ixrss    int64
	Idrss    int64
	Isrss    int64
	Minflt   int64
	Majflt   int64
	Nswap    int64
	Inblock  int64
	Oublock  int64
	Msgsnd   int64
	Msgrcv   int64
	Nsignals int64
	Nvcsw    int64
	Nivcsw   int64
}
