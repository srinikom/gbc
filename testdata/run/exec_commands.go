package main

// os/exec (docs/design/0036-files-processes.md decision 5): Output,
// CombinedOutput, exit codes and signals through ExitError (errors.As),
// Output's captured stderr, lookup and spawn errors, StdinPipe/
// StdoutPipe, Env and Dir, an *os.File as Stdout and Stdin (given to the
// child directly), a reader and a writer of other types (copied by
// Wait), Start/Wait misuse, and a started Cmd destroyed without Wait:
// its process is reaped (no zombie) and the leak check warns.
// stderr: destroyed after Start without Wait: waiting for process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
)

// lineCounter counts the lines written to it (a Writer with interior
// mutability: Write takes a shared receiver).
type lineCounter struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

func (w *lineCounter) Write(p []byte) (int, error) {
	w.mu.Lock()
	for i := range p {
		if p[i] == '\n' {
			w.n++
		}
	}
	w.mu.Unlock()
	return len(p), nil
}

// numbers produces "0\n1\n...\n" up to n lines.
type numbers struct {
	n    int
	mu   sync.Mutex //gbc:guards next
	next int
}

func (r *numbers) Read(p []byte) (int, error) {
	r.mu.Lock()
	if r.next >= r.n {
		r.mu.Unlock()
		return 0, io.EOF
	}
	s := fmt.Sprintln(r.next)
	r.next++
	r.mu.Unlock()
	n := 0
	for n < len(s) && n < len(p) {
		p[n] = s[n]
		n++
	}
	return n, nil
}

func show(label string, out []byte, err error) {
	fmt.Printf("%s: %q %v\n", label, string(out), err)
}

func exitInfo(err error) {
	var ee *exec.ExitError
	ok := errors.As(err, &ee)
	if !ok {
		fmt.Println("  not an ExitError")
		return
	}
	fmt.Printf("  exit code %d, exited %v, stderr %q\n", ee.ExitCode(), ee.Exited(), string(ee.Stderr))
}

func startAndDrop() int {
	c := exec.Command("sleep", "0.1")
	if err := c.Start(); err != nil {
		panic(err)
	}
	return c.Process.Pid
} // c is destroyed here: its process is waited for

func main() {
	out, err := exec.Command("echo", "hello", "world").Output()
	show("echo", out, err)
	out, err = exec.Command("sh", "-c", "echo out; echo err >&2; exit 3").CombinedOutput()
	show("combined", out, err)
	exitInfo(err)
	out, err = exec.Command("sh", "-c", "echo partial; echo oops >&2; exit 2").Output()
	show("output", out, err)
	exitInfo(err)
	err = exec.Command("sh", "-c", "kill -9 $$").Run()
	fmt.Println("killed:", err)
	exitInfo(err)

	_, err = exec.Command("nonexistent-command-xyz").Output()
	fmt.Println(err)
	fmt.Println(errors.Is(err, exec.ErrNotFound))
	err = exec.Command("/nonexistent/bin").Run()
	fmt.Println(err)
	p, err := exec.LookPath("sh")
	fmt.Println(strings.HasSuffix(p, "/sh"), err)

	grep := exec.Command("grep", "hello")
	in, _ := grep.StdinPipe()
	outp, _ := grep.StdoutPipe()
	fmt.Println("start:", grep.Start())
	in.Write([]byte("hello grep\ngoodbye grep\nhello again\n"))
	in.Close()
	b, _ := io.ReadAll(outp)
	fmt.Printf("grep: %q %v\n", string(b), grep.Wait())

	env := exec.Command("sh", "-c", "echo $FOO; pwd")
	env.Env = []string{"FOO=bar"}
	env.Dir = "/"
	out, err = env.Output()
	show("env and dir", out, err)
	bad := exec.Command("true")
	bad.Dir = "/nonexistent-dir"
	fmt.Println(bad.Run())

	f, _ := os.Create("out.txt")
	toFile := exec.Command("echo", "into a file")
	toFile.Stdout = f
	fmt.Println("to file:", toFile.Run())
	data, _ := os.ReadFile("out.txt")
	fmt.Printf("  %q\n", string(data))
	src, _ := os.Open("out.txt")
	fromFile := exec.Command("tr", "a-z", "A-Z")
	fromFile.Stdin = src
	out, err = fromFile.Output()
	show("from file", out, err)

	counted := exec.Command("cat")
	counted.Stdin = &numbers{n: 20000}
	counted.Stdout = &lineCounter{}
	fmt.Println("copied:", counted.Run())
	switch w := counted.Stdout.(type) {
	case *lineCounter:
		w.mu.Lock()
		fmt.Println("  lines:", w.n)
		w.mu.Unlock()
	}

	c := exec.Command("true")
	fmt.Println(c.Wait())
	fmt.Println(c.Run(), c.ProcessState.ExitCode(), c.ProcessState.Success(), c.ProcessState)
	fmt.Println(c.Wait())
	fmt.Println(c.Start())
	_, err = exec.Command("echo").Output()
	fmt.Println(err)

	pid := startAndDrop()
	err = syscall.Kill(pid, 0)
	fmt.Println("reaped:", err)
}

// Equivalent Go program (same output; Go does not reap a dropped Cmd, so
// startAndDrop waits explicitly):
//
//	package main
//
//	import (
//		"errors"
//		"fmt"
//		"io"
//		"os"
//		"os/exec"
//		"strings"
//		"sync"
//		"syscall"
//	)
//
//	type lineCounter struct {
//		mu sync.Mutex
//		n  int
//	}
//
//	func (w *lineCounter) Write(p []byte) (int, error) {
//		w.mu.Lock()
//		for i := range p {
//			if p[i] == '\n' {
//				w.n++
//			}
//		}
//		w.mu.Unlock()
//		return len(p), nil
//	}
//
//	type numbers struct {
//		n    int
//		next int
//	}
//
//	func (r *numbers) Read(p []byte) (int, error) {
//		if r.next >= r.n {
//			return 0, io.EOF
//		}
//		s := fmt.Sprintln(r.next)
//		r.next++
//		return copy(p, s), nil
//	}
//
//	func show(label string, out []byte, err error) {
//		fmt.Printf("%s: %q %v\n", label, string(out), err)
//	}
//
//	func exitInfo(err error) {
//		var ee *exec.ExitError
//		if !errors.As(err, &ee) {
//			fmt.Println("  not an ExitError")
//			return
//		}
//		fmt.Printf("  exit code %d, exited %v, stderr %q\n", ee.ExitCode(), ee.Exited(), string(ee.Stderr))
//	}
//
//	func startAndDrop() int {
//		c := exec.Command("sleep", "0.1")
//		if err := c.Start(); err != nil {
//			panic(err)
//		}
//		c.Wait()
//		return c.Process.Pid
//	}
//
//	func main() {
//		out, err := exec.Command("echo", "hello", "world").Output()
//		show("echo", out, err)
//		out, err = exec.Command("sh", "-c", "echo out; echo err >&2; exit 3").CombinedOutput()
//		show("combined", out, err)
//		exitInfo(err)
//		out, err = exec.Command("sh", "-c", "echo partial; echo oops >&2; exit 2").Output()
//		show("output", out, err)
//		exitInfo(err)
//		err = exec.Command("sh", "-c", "kill -9 $$").Run()
//		fmt.Println("killed:", err)
//		exitInfo(err)
//
//		_, err = exec.Command("nonexistent-command-xyz").Output()
//		fmt.Println(err)
//		fmt.Println(errors.Is(err, exec.ErrNotFound))
//		err = exec.Command("/nonexistent/bin").Run()
//		fmt.Println(err)
//		p, err := exec.LookPath("sh")
//		fmt.Println(strings.HasSuffix(p, "/sh"), err)
//
//		grep := exec.Command("grep", "hello")
//		in, _ := grep.StdinPipe()
//		outp, _ := grep.StdoutPipe()
//		fmt.Println("start:", grep.Start())
//		in.Write([]byte("hello grep\ngoodbye grep\nhello again\n"))
//		in.Close()
//		b, _ := io.ReadAll(outp)
//		fmt.Printf("grep: %q %v\n", string(b), grep.Wait())
//
//		env := exec.Command("sh", "-c", "echo $FOO; pwd")
//		env.Env = []string{"FOO=bar"}
//		env.Dir = "/"
//		out, err = env.Output()
//		show("env and dir", out, err)
//		bad := exec.Command("true")
//		bad.Dir = "/nonexistent-dir"
//		fmt.Println(bad.Run())
//
//		f, _ := os.Create("out.txt")
//		toFile := exec.Command("echo", "into a file")
//		toFile.Stdout = f
//		fmt.Println("to file:", toFile.Run())
//		data, _ := os.ReadFile("out.txt")
//		fmt.Printf("  %q\n", string(data))
//		src, _ := os.Open("out.txt")
//		fromFile := exec.Command("tr", "a-z", "A-Z")
//		fromFile.Stdin = src
//		out, err = fromFile.Output()
//		show("from file", out, err)
//
//		counted := exec.Command("cat")
//		counted.Stdin = &numbers{n: 20000}
//		counted.Stdout = &lineCounter{}
//		fmt.Println("copied:", counted.Run())
//		switch w := counted.Stdout.(type) {
//		case *lineCounter:
//			w.mu.Lock()
//			fmt.Println("  lines:", w.n)
//			w.mu.Unlock()
//		}
//
//		c := exec.Command("true")
//		fmt.Println(c.Wait())
//		fmt.Println(c.Run(), c.ProcessState.ExitCode(), c.ProcessState.Success(), c.ProcessState)
//		fmt.Println(c.Wait())
//		fmt.Println(c.Start())
//		_, err = exec.Command("echo").Output()
//		fmt.Println(err)
//
//		pid := startAndDrop()
//		err = syscall.Kill(pid, 0)
//		fmt.Println("reaped:", err)
//	}
