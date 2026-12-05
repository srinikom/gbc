package gosrc

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"gbc/internal/driver"
	"gbc/internal/translate"
)

// gbeEntry is one line of testdata/gobyexample/manifest.txt.
type gbeEntry struct {
	name, status, plan string
	quick              bool
	flags, args        []string
	stdin              []byte
	signal             bool // signal=INT: SIGINT after the first output line
	// serve=KIND:PORT:ITEM|ITEM: the program is a server on PORT; the
	// test sends each ITEM (tcp: a line; http: a GET of a path), takes
	// the answers as the program's output and stops it (M34)
	serve string
	env   []string // env=K=V: set for gbc's compile (Go's type check) and go build
}

func readGBEManifest(t *testing.T, path string) []gbeEntry {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var es []gbeEntry
	sc := bufio.NewScanner(f)
	for ln := 1; sc.Scan(); ln++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fs := strings.Fields(line)
		if len(fs) < 2 {
			t.Fatalf("manifest.txt:%d: want NAME STATUS", ln)
		}
		e := gbeEntry{name: fs[0], status: fs[1]}
		if s, p, ok := strings.Cut(e.status, ":"); ok {
			e.status, e.plan = s, p
		}
		switch e.status {
		case "ok", "unordered", "shape", "go-fails", "no-main", "network":
		case "wrong", "rejected":
			if e.plan == "" {
				t.Fatalf("manifest.txt:%d: %s needs :PLAN", ln, e.status)
			}
		default:
			t.Fatalf("manifest.txt:%d: unknown status %q", ln, e.status)
		}
		rest := strings.Join(fs[2:], " ")
		for rest != "" {
			var opt string
			opt, rest, _ = strings.Cut(rest, " ")
			switch k, v, _ := strings.Cut(opt, "="); k {
			case "quick":
				e.quick = true
			case "flags":
				e.flags = strings.Split(v, ",")
			case "args":
				e.args = strings.Split(v, ",")
			case "signal":
				if v != "INT" {
					t.Fatalf("manifest.txt:%d: only signal=INT is supported", ln)
				}
				e.signal = true
			case "serve":
				e.serve = v
			case "env":
				e.env = append(e.env, v)
			case "stdin":
				// stdin= takes the rest of the line
				v = strings.TrimSpace(v + " " + rest)
				rest = ""
				e.stdin = []byte(strings.ReplaceAll(v, `\n`, "\n"))
			default:
				t.Fatalf("manifest.txt:%d: unknown option %q", ln, opt)
			}
		}
		es = append(es, e)
	}
	return es
}

// TestGoByExample compiles the Go by Example programs (testdata/gobyexample,
// an unmodified upstream copy) directly as Go source (M47 T11: lowered in
// memory, no translated files), builds and runs them, and checks each
// one's status in manifest.txt. GBC_GOBYEXAMPLE=all runs every entry
// (make gobyexample); otherwise only the entries marked quick run.
func TestGoByExample(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "testdata", "gobyexample"))
	if err != nil {
		t.Fatal(err)
	}
	entries := readGBEManifest(t, filepath.Join(root, "manifest.txt"))
	dirs, _ := os.ReadDir(filepath.Join(root, "examples"))
	listed := map[string]bool{}
	for _, e := range entries {
		listed[e.name] = true
	}
	for _, d := range dirs {
		if d.IsDir() && !listed[d.Name()] {
			t.Errorf("examples/%s has no manifest entry", d.Name())
		}
	}
	all := os.Getenv("GBC_GOBYEXAMPLE") == "all"
	for _, e := range entries {
		if !all && !e.quick {
			continue
		}
		e := e
		t.Run(e.name, func(t *testing.T) {
			if e.env == nil {
				t.Parallel()
			}
			for _, kv := range e.env {
				// not parallel: the environment is the process's (it
				// runs before the parallel entries resume)
				k, v, _ := strings.Cut(kv, "=")
				t.Setenv(k, v)
			}
			runGBE(t, filepath.Join(root, "examples", e.name), e)
		})
	}
}

func runGBE(t *testing.T, dir string, e gbeEntry) {
	if e.status == "no-main" || e.status == "go-fails" {
		t.Skip(e.status)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	if len(files) != 1 {
		t.Fatalf("want one .go file, have %d", len(files))
	}
	var opts translate.Options
	for _, f := range e.flags {
		switch f {
		case "-rc":
			opts.RC = true
		case "-clone":
			opts.Clone = true
		default:
			t.Fatalf("unknown flag %q", f)
		}
	}
	cres := Compile(files, Options{Translate: opts})
	if e.status == "rejected" {
		if cres.OK() {
			t.Errorf("compiles now (expected rejected until %s): update manifest.txt", e.plan)
		}
		return
	}
	if !cres.OK() {
		t.Fatalf("does not compile:\n%s", cres.Diags.String())
	}
	if e.status == "network" {
		return // compiles; running it needs the network
	}
	if cres.Lang != translate.LangGo || cres.Fallback != "" {
		t.Fatalf("read as %v (fallback %q), want Go", cres.Lang, cres.Fallback)
	}
	work := t.TempDir()
	gbcExe := filepath.Join(work, "gbcbin", e.name)
	goExe := filepath.Join(work, "gobin", e.name)
	os.MkdirAll(filepath.Dir(gbcExe), 0o755)
	os.MkdirAll(filepath.Dir(goExe), 0o755)
	if err := driver.BuildBinary(cres.Out, gbcExe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: os.Getenv("GBC_SANITIZE") == "1"}); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", goExe, files[0])
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	want, wcode, _ := runGBEBinary(t, goExe, e)
	got, gcode, stderr := runGBEBinary(t, gbcExe, e)
	if gcode == 3 && strings.Contains(stderr, "leak") {
		t.Errorf("program leaks:\n%s", stderr)
	}
	same := false
	switch e.status {
	case "ok", "wrong":
		same = got == want
	case "unordered":
		same = slices.Equal(sortedLines(got), sortedLines(want))
	case "shape":
		same = strings.Count(got, "\n") == strings.Count(want, "\n")
	}
	same = same && gcode == wcode
	switch {
	case e.status == "wrong" && same:
		t.Errorf("output now matches Go (expected wrong until %s): update manifest.txt", e.plan)
	case e.status != "wrong" && !same:
		t.Errorf("output differs (exit gbc %d, go %d)\n--- gbc ---\n%s\n--- go ---\n%s", gcode, wcode, got, want)
	}
}

// runGBEBinary runs exe with argv[0] set to the example name (both
// binaries print os.Args) in a fresh directory.
func runGBEBinary(t *testing.T, exe string, e gbeEntry) (string, int, string) {
	if e.serve != "" {
		return serveGBE(t, exe, e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, e.args...)
	cmd.Args[0] = "./" + e.name
	cmd.Dir = t.TempDir()
	cmd.Stdin = bytes.NewReader(e.stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var err error
	if e.signal {
		// the program installs its handler before its first line
		// (Go by Example signals: "awaiting signal"), which reaches the
		// pipe while it waits (0015, idle flush)
		w := &firstLine{buf: &stdout, seen: make(chan struct{})}
		cmd.Stdout = w
		if err = cmd.Start(); err == nil {
			select {
			case <-w.seen:
			case <-ctx.Done():
			}
			cmd.Process.Signal(syscall.SIGINT)
			err = cmd.Wait()
		}
	} else {
		err = cmd.Run()
	}
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatalf("%s timed out", exe)
	}
	return stdout.String(), code, stderr.String()
}

// firstLine is a stdout buffer that closes seen at the first newline.
type firstLine struct {
	mu   sync.Mutex
	buf  *bytes.Buffer
	seen chan struct{}
	done bool
}

func (w *firstLine) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	if !w.done && bytes.Contains(p, []byte("\n")) {
		w.done = true
		close(w.seen)
	}
	return n, err
}

func sortedLines(s string) []string {
	ls := strings.Split(s, "\n")
	slices.Sort(ls)
	return ls
}

// servePort serializes the server examples, which listen on fixed ports.
var servePort sync.Mutex

// serveGBE runs a server example (serve=KIND:PORT:ITEM|ITEM): it waits
// until the program accepts connections on PORT, sends each item (tcp:
// one line on a fresh connection, answered by one line; http: a GET of
// the path, answered with the status line, Content-Type, Content-Length
// and the body), then kills the program. The output is the program's
// own standard output followed by the answers; the exit status is 0
// when the program was still serving.
func serveGBE(t *testing.T, exe string, e gbeEntry) (string, int, string) {
	kind, rest, _ := strings.Cut(e.serve, ":")
	port, items, _ := strings.Cut(rest, ":")
	addr := "127.0.0.1:" + port
	servePort.Lock()
	defer servePort.Unlock()
	cmd := exec.Command(exe, e.args...)
	cmd.Args[0] = "./" + e.name
	cmd.Dir = t.TempDir()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	deadline := time.Now().Add(30 * time.Second)
	for {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			c.Close()
			break
		}
		select {
		case err := <-exited:
			t.Fatalf("%s exited before serving: %v\n%s", exe, err, stderr.String())
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			cmd.Process.Kill()
			t.Fatalf("%s does not accept connections on %s", exe, addr)
		}
	}
	var out strings.Builder
	client := &http.Client{Timeout: 20 * time.Second}
	for _, item := range strings.Split(items, "|") {
		switch kind {
		case "tcp":
			c, err := net.DialTimeout("tcp", addr, 10*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			c.SetDeadline(time.Now().Add(20 * time.Second))
			fmt.Fprintln(c, item)
			line, err := bufio.NewReader(c).ReadString('\n')
			c.Close()
			fmt.Fprintf(&out, "%s -> %q %v\n", item, line, err)
		case "http":
			resp, err := client.Get("http://" + addr + item)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			fmt.Fprintf(&out, "GET %s -> %s\nContent-Type: %s\nContent-Length: %s\n%s(%v)\n", item, resp.Status, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Length"), body, err)
		default:
			t.Fatalf("serve=%s: unknown kind %q", e.serve, kind)
		}
	}
	code := 0
	select {
	case err := <-exited:
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
	default:
		cmd.Process.Kill()
		<-exited
	}
	return stdout.String() + out.String(), code, stderr.String()
}
