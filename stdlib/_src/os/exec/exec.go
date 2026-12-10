// Package exec: GBC standard library (docs/design/0036-files-processes.md
// decision 5). Commands are started with posix_spawn (no fork in a
// threaded process). Stdin, Stdout and Stderr are owned interface values:
// an *os.File is given to the child directly; any other reader or writer
// is copied through a pipe by Wait in the calling goroutine (poll), as
// are Output's and CombinedOutput's buffers. A Cmd destroyed after Start
// without Wait waits for its process (no zombie), with a warning under
// the leak check.
package exec

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

func sysPipe() int64 // read | write << 32, or -errno
func sysClose(fd int) int
func sysSpawn(path ref[string], argv view[byte], env view[byte], hasEnv bool, dir ref[string], fd0, fd1, fd2 int) int
func sysWait(pid int) int // raw status or -errno
func sysPoll(fd0, ev0, fd1, ev1, fd2, ev2 int) int
func sysRead(fd int, p mutview[byte]) int
func sysWrite(fd int, p view[byte]) int
func sysNonblock(fd int) int
func sysExecutable(path ref[string]) bool
func sysWarn(msg ref[string])

const (
	pollIn  = 0x1
	pollOut = 0x4
	pollErr = 0x8
	pollHup = 0x10
)

// ErrNotFound is the error when LookPath finds no executable file.
var ErrNotFound = errors.New("executable file not found in $PATH")

// An Error is returned by LookPath when it fails to classify a file as
// executable.
type Error struct {
	Name string
	Err  error
}

func (e ref[Error]) Error() string {
	return "exec: " + strconv.Quote(&e.Name) + ": " + e.Err.Error()
}

func (e ref[Error]) Unwrap() ref[error] { return &e.Err }

// An ExitError reports an unsuccessful exit by a command; Stderr holds
// the command's standard error if Output collected it.
type ExitError struct {
	*os.ProcessState
	Stderr []byte
}

func (e ref[ExitError]) Error() string { return e.ProcessState.String() }

// LookPath searches $PATH for an executable named file; a name with a
// slash is checked directly.
func LookPath(file ref[string]) (string, error) {
	if strings.Contains(file, &"/") {
		if sysExecutable(file) {
			return clone(*file), nil
		}
		return "", &Error{Name: clone(*file), Err: notExecutable(file)}
	}
	path := os.Getenv(&"PATH")
	dirs := strings.Split(&path, &":")
	for i := range dirs {
		dir := clone(dirs[i])
		if dir == "" {
			dir = "."
		}
		p := dir + "/" + *file
		if sysExecutable(&p) {
			return p, nil
		}
	}
	return "", &Error{Name: clone(*file), Err: ErrNotFound}
}

func notExecutable(file ref[string]) error {
	if _, err := os.Stat(file); err != nil {
		return err
	}
	return errors.New("permission denied")
}

// Cmd is an external command being prepared or run.
type Cmd[a lifetime] struct {
	Path string
	Args []string
	// Env is the environment ("key=value"); nil means the current one.
	Env []string
	// Dir is the working directory; "" means the current one.
	Dir    string
	// Stdin, Stdout and Stderr own their reader or writer, or borrow one
	// for the Cmd's lifetime a (Lend: Go's cmd.Stdout = &buf, 0072
	// decision 7l)
	Stdin  io.Reader[a]
	Stdout io.Writer[a]
	Stderr io.Writer[a]
	// Process is set by Start, ProcessState by Wait.
	Process      *os.Process
	ProcessState *os.ProcessState
	Err          error // LookPath's error from Command, reported by Start

	started, waited bool
	// child-side descriptors closed after Start; pipe ends Wait copies
	// through (-1: none) and what to copy them to
	childFds []int
	stdinW   int
	stdoutR  int
	stderrR  int
	capture  int // 1: Output (stdout), 2: CombinedOutput
	outBuf   []byte
	errBuf   []byte
	pipeSet  [3]bool // StdinPipe/StdoutPipe/StderrPipe gave the child this stream
	pipeFd   [3]int  // the child's end of such a pipe
}

// Command returns a Cmd to run name with the given arguments; a name
// without a slash is looked up in $PATH.
func Command[a lifetime](name string, arg ...string) *Cmd[a] {
	c := &Cmd[a]{stdinW: -1, stdoutR: -1, stderrR: -1, pipeFd: [3]int{-1, -1, -1}}
	c.Args = append(c.Args, clone(name))
	for i := range arg {
		c.Args = append(c.Args, clone(arg[i]))
	}
	if strings.Contains(&name, &"/") {
		c.Path = name
	} else if p, err := LookPath(&name); err != nil {
		c.Path = name
		c.Err = err
	} else {
		c.Path = p
	}
	return c
}

// String returns the command line (Go's form, for debugging).
func (c ref[Cmd[a]]) String() string {
	s := clone(c.Path)
	for i := 1; i < len(c.Args); i++ {
		s += " " + c.Args[i]
	}
	return s
}

func nulList(xs ref[[]string]) []byte {
	var b []byte
	for i := range *xs {
		for k := 0; k < len((*xs)[i]); k++ {
			b = append(b, (*xs)[i][k])
		}
		b = append(b, 0)
	}
	return b
}

func newPipe() (int, int, error) {
	r := sysPipe()
	if r < 0 {
		return -1, -1, &os.SyscallError{Syscall: "pipe2", Err: errors.New("cannot create pipe")}
	}
	return int(r & 0xffffffff), int(r >> 32), nil
}

// childFd returns the descriptor the child gets for stream i (-1:
// /dev/null), creating a copy pipe for a reader or writer that is not
// an *os.File.
func (c mut[Cmd[a]]) childFd(i int) (int, error) {
	if c.pipeSet[i] {
		return c.pipeFd[i], nil
	}
	switch i {
	case 0:
		if c.Stdin == nil {
			return -1, nil
		}
		if fd := fileFdR(&c.Stdin); fd >= 0 {
			return fd, nil
		}
		r, w, err := newPipe()
		if err != nil {
			return -1, err
		}
		c.stdinW = w
		c.childFds = append(c.childFds, r)
		return r, nil
	case 1:
		if c.capture != 0 {
			r, w, err := newPipe()
			if err != nil {
				return -1, err
			}
			c.stdoutR = r
			c.childFds = append(c.childFds, w)
			return w, nil
		}
		if c.Stdout == nil {
			return -1, nil
		}
		if fd := fileFdW(&c.Stdout); fd >= 0 {
			return fd, nil
		}
		r, w, err := newPipe()
		if err != nil {
			return -1, err
		}
		c.stdoutR = r
		c.childFds = append(c.childFds, w)
		return w, nil
	}
	if c.capture == 2 {
		return -2, nil // the stdout pipe
	}
	if c.Stderr == nil && c.capture == 1 {
		r, w, err := newPipe() // Output collects stderr for ExitError
		if err != nil {
			return -1, err
		}
		c.stderrR = r
		c.childFds = append(c.childFds, w)
		return w, nil
	}
	if c.Stderr == nil {
		return -1, nil
	}
	if fd := fileFdW(&c.Stderr); fd >= 0 {
		return fd, nil
	}
	r, w, err := newPipe()
	if err != nil {
		return -1, err
	}
	c.stderrR = r
	c.childFds = append(c.childFds, w)
	return w, nil
}

// fileFdR and fileFdW: the descriptor of an *os.File reader or writer,
// -1 for anything else.
func fileFdR[a lifetime](r ref[io.Reader[a]]) int {
	switch f := r.(type) {
	case *os.File:
		return f.Fd()
	}
	return -1
}

func fileFdW[a lifetime](w ref[io.Writer[a]]) int {
	switch f := w.(type) {
	case *os.File:
		return f.Fd()
	}
	return -1
}

func (c mut[Cmd[a]]) closeChildFds() {
	for i := range c.childFds {
		sysClose(c.childFds[i])
	}
	c.childFds = nil
	for i := 0; i < 3; i++ {
		if c.pipeFd[i] >= 0 {
			sysClose(c.pipeFd[i])
			c.pipeFd[i] = -1
		}
	}
}

func closeFd(fd mut[int]) {
	if *fd >= 0 {
		sysClose(*fd)
		*fd = -1
	}
}

func (c mut[Cmd[a]]) closeCopyFds() {
	closeFd(mut(c.stdinW))
	closeFd(mut(c.stdoutR))
	closeFd(mut(c.stderrR))
}

// Start starts the command without waiting for it.
func (c mut[Cmd[a]]) Start() error {
	if c.started {
		return errors.New("exec: already started")
	}
	if c.Err != nil {
		c.closeChildFds()
		return take(c.Err)
	}
	if c.Dir != "" {
		if _, err := os.Stat(&c.Dir); err != nil {
			c.closeChildFds()
			return &os.PathError{Op: "chdir", Path: clone(c.Dir), Err: errors.New("no such file or directory")}
		}
	}
	var fds [3]int
	for i := 0; i < 3; i++ {
		fd, err := c.childFd(i)
		if err != nil {
			c.closeChildFds()
			c.closeCopyFds()
			return err
		}
		fds[i] = fd
	}
	if fds[2] == -2 {
		fds[2] = fds[1]
	}
	argv := nulList(&c.Args)
	env := nulList(&c.Env)
	pid := sysSpawn(&c.Path, argv[:], env[:], c.Env != nil, &c.Dir, fds[0], fds[1], fds[2])
	c.closeChildFds()
	if pid < 0 {
		c.closeCopyFds()
		return &os.PathError{Op: "fork/exec", Path: clone(c.Path), Err: errnoErr(-pid)}
	}
	c.started = true
	c.Process = &os.Process{Pid: pid}
	if c.stdinW >= 0 {
		sysNonblock(c.stdinW)
	}
	return nil
}

func errnoErr(e int) error {
	switch e {
	case 2:
		return errors.New("no such file or directory")
	case 13:
		return errors.New("permission denied")
	case 8:
		return errors.New("exec format error")
	}
	return errors.New("errno " + strconv.Itoa(e))
}

// copyIO moves data between the copy pipes and Stdin/Stdout/Stderr (or
// the Output buffers) until the child has closed its ends.
func (c mut[Cmd[a]]) copyIO() error {
	var first error
	var buf [32 * 1024]byte
	var pending []byte // read from Stdin, not yet written
	pos := 0
	stdinEOF := false
	for c.stdinW >= 0 || c.stdoutR >= 0 || c.stderrR >= 0 {
		if c.stdinW >= 0 && pos == len(pending) && !stdinEOF {
			n, err := c.Stdin.Read(mut(buf[:]))
			pending = nil
			pending = append(pending, buf[:n]...)
			pos = 0
			if err != nil {
				stdinEOF = true
				if err != io.EOF && first == nil {
					first = err
				}
			}
		}
		if c.stdinW >= 0 && pos == len(pending) && stdinEOF {
			sysClose(c.stdinW)
			c.stdinW = -1
			continue
		}
		r := sysPoll(c.stdinW, pollOut, c.stdoutR, pollIn, c.stderrR, pollIn)
		if r < 0 {
			if first == nil {
				first = errors.New("exec: poll failed")
			}
			break
		}
		if c.stdinW >= 0 && r&0xff != 0 {
			n := sysWrite(c.stdinW, pending[pos:])
			if n > 0 {
				pos += n
			} else if n != -11 { // not EAGAIN: the child stopped reading
				sysClose(c.stdinW)
				c.stdinW = -1
			}
		}
		for k := 1; k <= 2; k++ {
			fd := c.stdoutR
			if k == 2 {
				fd = c.stderrR
			}
			if fd < 0 || (r>>(8*k))&0xff == 0 {
				continue
			}
			n := sysRead(fd, mut(buf[:]))
			if n <= 0 {
				sysClose(fd)
				if k == 1 {
					c.stdoutR = -1
				} else {
					c.stderrR = -1
				}
				continue
			}
			switch {
			case k == 1 && c.capture != 0:
				c.outBuf = append(c.outBuf, buf[:n]...)
			case k == 1:
				if _, err := c.Stdout.Write(buf[:n]); err != nil && first == nil {
					first = err
				}
			case c.Stderr == nil:
				c.errBuf = append(c.errBuf, buf[:n]...)
			default:
				if _, err := c.Stderr.Write(buf[:n]); err != nil && first == nil {
					first = err
				}
			}
		}
	}
	return first
}

// Wait copies the command's I/O, waits for it to exit and reports a
// non-zero exit as an *ExitError.
func (c mut[Cmd[a]]) Wait() error {
	if !c.started {
		return errors.New("exec: not started")
	}
	if c.waited {
		return errors.New("exec: Wait was already called")
	}
	c.waited = true
	ioErr := c.copyIO()
	st := sysWait(c.Process.Pid)
	if st < 0 {
		return &os.SyscallError{Syscall: "wait", Err: errnoErr(-st)}
	}
	c.ProcessState = os.NewProcessState(c.Process.Pid, st)
	if !c.ProcessState.Success() {
		return &ExitError{ProcessState: os.NewProcessState(c.Process.Pid, st), Stderr: take(c.errBuf)}
	}
	return ioErr
}

// Run starts the command and waits for it.
func (c mut[Cmd[a]]) Run() error {
	if err := c.Start(); err != nil {
		return err
	}
	return c.Wait()
}

// Output runs the command and returns its standard output; a failure
// is an *ExitError whose Stderr holds the standard error (if Stderr was
// not set).
func (c mut[Cmd[a]]) Output() ([]byte, error) {
	if c.Stdout != nil || c.pipeSet[1] {
		return nil, errors.New("exec: Stdout already set")
	}
	c.capture = 1
	err := c.Run()
	return take(c.outBuf), err
}

// CombinedOutput runs the command and returns its standard output and
// standard error together.
func (c mut[Cmd[a]]) CombinedOutput() ([]byte, error) {
	if c.Stdout != nil || c.pipeSet[1] {
		return nil, errors.New("exec: Stdout already set")
	}
	if c.Stderr != nil || c.pipeSet[2] {
		return nil, errors.New("exec: Stderr already set")
	}
	c.capture = 2
	err := c.Run()
	return take(c.outBuf), err
}

// pipe makes the child's stream i one end of a new pipe and returns the
// other end, owned by the caller.
func (c mut[Cmd[a]]) pipe(i int, name string) (*os.File, error) {
	if c.started {
		return nil, errors.New("exec: " + name + "Pipe after process started")
	}
	if c.pipeSet[i] {
		return nil, errors.New("exec: " + name + " already set")
	}
	switch {
	case i == 0 && c.Stdin != nil, i == 1 && c.Stdout != nil, i == 2 && c.Stderr != nil:
		return nil, errors.New("exec: " + name + " already set")
	}
	r, w, err := newPipe()
	if err != nil {
		return nil, err
	}
	c.pipeSet[i] = true
	if i == 0 {
		c.pipeFd[0] = r
		return os.NewFile(w, "|1"), nil
	}
	c.pipeFd[i] = w
	return os.NewFile(r, "|0"), nil
}

// StdinPipe returns a pipe connected to the command's standard input;
// close it to signal end of input.
func (c mut[Cmd[a]]) StdinPipe() (io.WriteCloser, error) {
	f, err := c.pipe(0, "Stdin")
	if err != nil {
		return nil, err
	}
	return f, nil
}

// StdoutPipe returns a pipe connected to the command's standard output.
func (c mut[Cmd[a]]) StdoutPipe() (io.ReadCloser, error) {
	f, err := c.pipe(1, "Stdout")
	if err != nil {
		return nil, err
	}
	return f, nil
}

// StderrPipe returns a pipe connected to the command's standard error.
func (c mut[Cmd[a]]) StderrPipe() (io.ReadCloser, error) {
	f, err := c.pipe(2, "Stderr")
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Drop: a started command is waited for (no zombie process), with a
// warning under the leak check; unused descriptors are closed.
func (c mut[Cmd[a]]) Drop() {
	c.closeChildFds()
	if c.started && !c.waited {
		msg := "exec.Cmd " + clone(c.Path) + " destroyed after Start without Wait: waiting for process " + strconv.Itoa(c.Process.Pid)
		sysWarn(&msg)
		c.closeCopyFds()
		sysWait(c.Process.Pid)
	}
	c.closeCopyFds()
}

// A lentBuffer is a bytes.Buffer borrowed for a Cmd's lifetime (Go's
// cmd.Stdout = &buf).
type lentBuffer[a lifetime] struct{ b ref[bytes.Buffer, a] }

func (w ref[lentBuffer[a]]) Write(p view[byte]) (int, error) { return w.b.Write(p) }

// Lend borrows b as a writer for as long as the Cmd that holds it
// (GBC only: the translator writes cmd.Stdout = exec.Lend(&buf) for Go's
// cmd.Stdout = &buf; b may be used again once the Cmd is no longer
// used).
func Lend[a lifetime](b ref[bytes.Buffer, a]) io.Writer[a] { return &lentBuffer[a]{b: b} }
