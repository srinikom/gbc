package driver_test

import (
	"bufio"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gbc/internal/driver"
)

// Fuzz targets comparing standard-library packages written in Go (M41)
// with Go's: a GBC program built once per process answers one query per
// input line on its standard output, and the fuzz function compares the
// answer with Go's package run here.

// coproc is a running GBC program answering line queries.
type coproc struct {
	mu  sync.Mutex
	in  io.WriteCloser
	out *bufio.Reader
	err error
}

var (
	coprocMu sync.Mutex
	coprocs  = map[string]*coproc{}
)

// startCoproc builds src (Go source) with gbc once per process and
// starts it; later calls with the same name return the running program.
func startCoproc(t testing.TB, name, src string) *coproc {
	t.Helper()
	coprocMu.Lock()
	defer coprocMu.Unlock()
	if c := coprocs[name]; c != nil {
		return c
	}
	dir, err := os.MkdirTemp("", "gbc-coproc-")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := compileFixture([]string{file}, "go", false)
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(dir, "prog")
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: os.Getenv("GBC_SANITIZE") == "1"}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Stderr = os.Stderr
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c := &coproc{in: in, out: bufio.NewReaderSize(out, 1<<20)}
	coprocs[name] = c
	return c
}

// ask sends one query line and reads the program's answer up to a line
// holding only "." (the answer itself has no such line).
func (c *coproc) ask(t testing.TB, q string) string {
	t.Helper()
	return c.askUntil(t, q, ".\n")
}

// askUntil is ask with the answer ended by the line end.
func (c *coproc) askUntil(t testing.TB, q, end string) string {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		t.Fatal(c.err)
	}
	if _, err := io.WriteString(c.in, q+"\n"); err != nil {
		c.err = err
		t.Fatal(err)
	}
	var b strings.Builder
	for {
		line, err := c.out.ReadString('\n')
		if err != nil {
			c.err = fmt.Errorf("program ended: %v (after %q)", err, b.String())
			t.Fatal(c.err)
		}
		if line == end {
			return b.String()
		}
		b.WriteString(line)
	}
}

const base64Prog = `package main

import (
	"bufio"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
)

func answer(e *base64.Encoding, data, text []byte) {
	s := e.EncodeToString(data)
	back, err := e.DecodeString(s)
	fmt.Println(s, hex.EncodeToString(back), err)
	d, err := e.DecodeString(string(text))
	fmt.Println(hex.EncodeToString(d), err)
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println(err)
			fmt.Println(".")
			continue
		}
		answer(base64.StdEncoding, data, data)
		answer(base64.URLEncoding, data, data)
		answer(base64.RawStdEncoding, data, data)
		answer(base64.RawURLEncoding, data, data)
		answer(base64.StdEncoding.Strict(), data, data)
		fmt.Println(".")
	}
}
`

func goBase64Answer(data []byte) string {
	var b strings.Builder
	for _, e := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding, base64.StdEncoding.Strict()} {
		s := e.EncodeToString(data)
		back, err := e.DecodeString(s)
		fmt.Fprintln(&b, s, hex.EncodeToString(back), err)
		d, err := e.DecodeString(string(data))
		fmt.Fprintln(&b, hex.EncodeToString(d), err)
	}
	return b.String()
}

// FuzzBase64: encodings and decodings of arbitrary bytes (each input is
// also decoded as base64 text, mostly corrupt) through GBC's
// encoding/base64 equal Go's (M41 T3). make fuzz runs FuzzCompile; run
// this one with go test ./internal/driver -run '^$' -fuzz FuzzBase64.
func FuzzBase64(f *testing.F) {
	for _, s := range []string{"", "f", "fo", "foo", "Zm9v", "Zm9vYg==", "Zm9vYg=", "YQ\n==", "\xff\xfe\xfd", "A===", "AB=="} {
		f.Add([]byte(s))
	}
	// built before fuzzing: the fuzzer treats an input taking more
	// than 10 s (the build) as a hang
	c := startCoproc(f, "base64", base64Prog)
	f.Fuzz(func(t *testing.T, data []byte) {
		got := c.ask(t, hex.EncodeToString(data))
		if want := goBase64Answer(data); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}
