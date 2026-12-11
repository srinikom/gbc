// gocompat
// os.StartProcess, Process.Wait and Process.Signal (M99 T13,
// docs/design/0078-os-net-http-slog-coverage.md decision 15): one
// goroutine waits on a process while another signals it (a Process's
// state is shared by its copies, behind a lock); after the wait the
// signal reports the process finished, never a reused pid. A child
// writes to a pipe whose write end the parent keeps (os.DupFile) and
// closes to read the output to EOF.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"syscall"
)

func main() {
	r, w, err := os.Pipe()
	if err != nil {
		fmt.Println(err)
		return
	}
	p, err := os.StartProcess("/bin/sh", []string{"sh", "-c", "echo started; exec sleep 30"}, &os.ProcAttr{Files: []*os.File{nil, w, os.Stderr}})
	if err != nil {
		fmt.Println(err)
		return
	}
	w.Close()
	buf := make([]byte, 8)
	n, _ := io.ReadFull(r, buf)
	fmt.Printf("child: %q\n", buf[:n])

	var wg sync.WaitGroup
	results := make(chan string, 1)
	wg.Add(2)
	go func() {
		defer wg.Done()
		st, err := p.Wait()
		if err != nil {
			results <- err.Error()
			return
		}
		ws := st.Sys().(syscall.WaitStatus)
		results <- fmt.Sprint(st, " ", st.ExitCode(), " ", ws.Signaled(), " ", ws.Signal())
	}()
	go func() {
		defer wg.Done()
		if err := p.Signal(syscall.SIGTERM); err != nil {
			fmt.Println("signal:", err)
		}
	}()
	wg.Wait()
	fmt.Println("waited:", <-results)
	err = p.Signal(syscall.SIGTERM)
	fmt.Println("after:", err, errors.Is(err, os.ErrProcessDone))
	_, err = p.Wait()
	fmt.Println("again:", err)
	rest, _ := io.ReadAll(r)
	fmt.Printf("rest: %q\n", rest)
	r.Close()
}
