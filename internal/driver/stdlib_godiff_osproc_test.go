package driver_test

import "testing"

// TestStdDifferentialOsProcess: os's processes (M99 T13, 0078 decision
// 15): StartProcess of /bin/sh with an environment, a directory and
// files (a file as standard input, one pipe end as standard output and
// error, closed descriptors), the parent closing its end and reading to
// EOF; Wait's ProcessState (exit codes, signals, String, Sys's
// syscall.WaitStatus methods, SysUsage, user and system times), a second
// Wait, Signal and Kill after Wait, a goroutine waiting while the caller
// signals, FindProcess of the current pid and of a pid that does not
// exist, Release, start errors; WaitStatus of stop, continue and core
// statuses; Timeval; exec.Cmd's Process after Wait.
func TestStdDifferentialOsProcess(t *testing.T) {
	goDiffRun(t, osProcessProg)
}

const osProcessProg = `
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

func show(st *os.ProcessState, err error) {
	if err != nil {
		fmt.Println("wait error:", err)
		return
	}
	ws := st.Sys().(syscall.WaitStatus)
	fmt.Println(st, st.ExitCode(), st.Exited(), st.Success(), st.Pid() > 0)
	fmt.Println(" status:", ws.Exited(), ws.ExitStatus(), ws.Signaled(), ws.Signal(), ws.CoreDump(), ws.Stopped(), ws.StopSignal(), ws.Continued(), ws.TrapCause())
	ru := st.SysUsage().(*syscall.Rusage)
	fmt.Println(" usage:", st.UserTime() >= 0, st.SystemTime() >= 0, ru.Maxrss > 0, ru.Utime.Nano() == st.UserTime().Nanoseconds(), ru.Stime.Nano() == st.SystemTime().Nanoseconds())
}

func run(script string) {
	p, err := os.StartProcess("/bin/sh", []string{"sh", "-c", script}, &os.ProcAttr{Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
	if err != nil {
		fmt.Println("start error:", err)
		return
	}
	show(p.Wait())
}

func main() {
	// environment, directory, files
	dir, _ := os.MkdirTemp("", "proc")
	defer os.RemoveAll(dir)
	os.WriteFile(dir+"/in.txt", []byte("from a file\n"), 0o644)
	in, _ := os.Open(dir + "/in.txt")
	r, w, _ := os.Pipe()
	p, err := os.StartProcess("/bin/sh", []string{"sh", "-c", "read l; echo \"$l\" $FOO $(basename $(pwd) | cut -c1-4); echo to stderr >&2; ls /proc/self/fd | wc -l"},
		&os.ProcAttr{Dir: dir, Env: []string{"FOO=bar"}, Files: []*os.File{in, w, w}})
	if err != nil {
		fmt.Println(err)
		return
	}
	w.Close()
	in.Close()
	b, err := io.ReadAll(r)
	fmt.Printf("%q %v\n", b, err)
	r.Close()
	st, err := p.Wait()
	show(st, err)

	// exits and signals
	run("exit 0")
	run("exit 7")
	run("kill -TERM $$")
	run("kill -KILL $$")
	run("kill -USR1 $$")

	// a second Wait, Signal and Kill after Wait
	_, err = p.Wait()
	fmt.Println("second wait:", err)
	fmt.Println("signal after wait:", p.Signal(os.Interrupt), errors.Is(p.Kill(), os.ErrProcessDone))

	// one goroutine waits while the caller signals
	k, err := os.StartProcess("/bin/sleep", []string{"sleep", "30"}, &os.ProcAttr{})
	if err != nil {
		fmt.Println(err)
		return
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		show(k.Wait())
	}()
	time.Sleep(20 * time.Millisecond)
	fmt.Println("signal:", k.Signal(syscall.SIGTERM))
	wg.Wait()
	fmt.Println("signal after:", k.Signal(syscall.SIGTERM))

	// FindProcess
	self, err := os.FindProcess(os.Getpid())
	fmt.Println("self:", self.Pid == os.Getpid(), err, self.Signal(syscall.Signal(0)))
	_, err = self.Wait()
	fmt.Println("wait self:", err)
	fmt.Println("release:", self.Release(), self.Pid, self.Signal(syscall.Signal(0)))
	_, err = self.Wait()
	fmt.Println("wait released:", err)
	gone, err := os.FindProcess(1 << 30)
	fmt.Println("gone:", err, gone.Signal(syscall.Signal(0)), gone.Kill())

	// start errors
	_, err = os.StartProcess("/nonexistent/prog", []string{"prog"}, &os.ProcAttr{})
	fmt.Println(err, errors.Is(err, os.ErrNotExist))
	_, err = os.StartProcess("/bin/sh", []string{"sh"}, &os.ProcAttr{Dir: "/nonexistent"})
	fmt.Println(err)
	_, err = os.StartProcess(dir+"/in.txt", []string{"in"}, &os.ProcAttr{})
	fmt.Println(err != nil, errors.Is(err, os.ErrPermission))

	// WaitStatus of other statuses
	for _, ws := range []syscall.WaitStatus{0x137f, 0x857f, 0x5057f, 0xffff, 0x86, 0x8b, 0x100} {
		fmt.Println(uint32(ws), ws.Exited(), ws.ExitStatus(), ws.Signaled(), ws.Signal(), ws.CoreDump(), ws.Stopped(), ws.StopSignal(), ws.Continued(), ws.TrapCause())
	}
	tv := syscall.Timeval{Sec: 3, Usec: 250}
	s, ns := tv.Unix()
	fmt.Println(tv.Nano(), s, ns, syscall.NsecToTimeval(1500), syscall.NsecToTimeval(-1500))

	// exec.Cmd's Process after Wait
	c := exec.Command("/bin/sh", "-c", "exit 3")
	err = c.Run()
	fmt.Println(err, c.ProcessState, c.Process.Signal(os.Kill))
}
`
