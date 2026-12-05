package driver_test

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// docExample is a complete program of a documentation page: a ```go
// block that is a whole package main, and the ```text block that
// follows it (its expected stdout).
type docExample struct {
	line   int    // line of the go block's opening fence
	src    string // the program
	output string // the text block's contents
	hasOut bool
}

// docExamples returns the complete programs of a Markdown page whose
// first line starts with prefix.
func docExamples(t *testing.T, page []byte, prefix string) []docExample {
	t.Helper()
	lines := strings.SplitAfter(string(page), "\n")
	type block struct {
		lang, body string
		start, end int // fence lines (0-based)
	}
	var blocks []block
	for i := 0; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], "\n")
		if !strings.HasPrefix(l, "```") {
			continue
		}
		b := block{lang: strings.TrimPrefix(l, "```"), start: i}
		var body strings.Builder
		for i++; i < len(lines) && strings.TrimRight(lines[i], "\n") != "```"; i++ {
			body.WriteString(lines[i])
		}
		if i == len(lines) {
			t.Fatalf("line %d: unterminated code block", b.start+1)
		}
		b.body, b.end = body.String(), i
		blocks = append(blocks, b)
	}
	var out []docExample
	for k, b := range blocks {
		if b.lang != "go" || !strings.HasPrefix(b.body, prefix+"\n") || !strings.Contains(b.body, "\npackage main\n") {
			continue
		}
		ex := docExample{line: b.start + 1, src: b.body}
		// the output block must follow at once (blank lines only)
		if k+1 < len(blocks) && blocks[k+1].lang == "text" && strings.TrimSpace(strings.Join(lines[b.end+1:blocks[k+1].start], "")) == "" {
			ex.output, ex.hasOut = blocks[k+1].body, true
		}
		out = append(out, ex)
	}
	return out
}

// TestGBCSyntaxDocExamples runs the complete examples of the GBC syntax
// reference (docs/gbc-syntax.md) so they cannot rot: every ```go block
// that starts with //go:build gbc and is a package main is compiled as
// GBC (-lang=gbc, so no gbc-syntax warning), built with the leak check
// and run (on both goroutine runtimes if it starts goroutines), and its
// stdout must equal the ```text block right after it; a //go:build !gbc
// block that is a package main (a Go twin) must print the same with
// go run. Each example must be gofmt-formatted.
func TestGBCSyntaxDocExamples(t *testing.T) {
	page, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "gbc-syntax.md"))
	if err != nil {
		t.Fatal(err)
	}
	gbc := docExamples(t, page, "//go:build gbc")
	if len(gbc) < 10 {
		t.Fatalf("docs/gbc-syntax.md has %d complete gbc examples, want at least 10", len(gbc))
	}
	check := func(t *testing.T, ex docExample) {
		if !ex.hasOut {
			t.Fatalf("docs/gbc-syntax.md:%d: a complete example needs a ```text block with its output right after it", ex.line)
		}
		if f, err := format.Source([]byte(ex.src)); err != nil || !bytes.Equal(f, []byte(ex.src)) {
			t.Errorf("docs/gbc-syntax.md:%d: example is not gofmt-formatted (%v)", ex.line, err)
		}
	}
	for _, ex := range gbc {
		ex := ex
		t.Run(fmt.Sprintf("line%d", ex.line), func(t *testing.T) {
			t.Parallel()
			check(t, ex)
			dir := t.TempDir()
			file, golden := filepath.Join(dir, "main.go"), filepath.Join(dir, "main.out")
			if err := os.WriteFile(file, []byte(ex.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(golden, []byte(ex.output), 0o644); err != nil {
				t.Fatal(err)
			}
			runFixture(t, file, file, golden, false, "gbc")
		})
	}
	twins := docExamples(t, page, "//go:build !gbc")
	if len(twins) == 0 {
		t.Fatal("docs/gbc-syntax.md has no complete Go twin (//go:build !gbc)")
	}
	goBin, err := exec.LookPath("go")
	for _, ex := range twins {
		ex := ex
		t.Run(fmt.Sprintf("go/line%d", ex.line), func(t *testing.T) {
			check(t, ex)
			if testing.Short() || err != nil {
				t.Skip("go toolchain not used (-short, or not found)")
			}
			t.Parallel()
			dir := t.TempDir()
			file := filepath.Join(dir, "main.go")
			if err := os.WriteFile(file, []byte(ex.src), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(goBin, "run", file)
			cmd.Dir = dir
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("go run: %v\n%s", err, stderr.String())
			}
			if stdout.String() != ex.output {
				t.Errorf("go run output differs\n--- got ---\n%s\n--- want ---\n%s", stdout.String(), ex.output)
			}
		})
	}
}
