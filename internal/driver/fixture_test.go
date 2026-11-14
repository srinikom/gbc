package driver

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "update golden .out files")

// Run fixtures (testdata/run/*.go):
//   - must compile without diagnostics,
//   - are built with the leak check enabled (exit status 3 on leaks),
//   - stdout must match name.out; directives in comments:
//     // exit: N        expected exit status (default 0)
//     // stderr: text   expected substring of stderr
//     // panic: abort    build with the abort panic strategy
//
// Fail fixtures (testdata/fail/*.go): each line carrying
//
//	// ERROR category "message substring"
//
// must produce a diagnostic of that category on that line, and every
// diagnostic must be expected.

func repoRoot(t testing.TB) string {
	wd, _ := os.Getwd()
	return filepath.Join(wd, "..", "..")
}

func TestRunFixtures(t *testing.T) {
	root := repoRoot(t)
	files, _ := filepath.Glob(filepath.Join(root, "testdata", "run", "*.go"))
	if len(files) == 0 {
		t.Fatal("no run fixtures")
	}
	// GBC_SANITIZE=1: ASan+UBSan; GBC_SANITIZE=thread: ThreadSanitizer
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	tsan := os.Getenv("GBC_SANITIZE") == "thread"
	for _, file := range files {
		file := file
		name := strings.TrimSuffix(filepath.Base(file), ".go")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src, _ := os.ReadFile(file)
			res := CompilePaths([]string{file})
			if !res.OK() {
				t.Fatalf("compile errors:\n%s", res.Diags.String())
			}
			exe := filepath.Join(t.TempDir(), name)
			abort := regexp.MustCompile(`(?m)^// panic: abort$`).Match(src)
			if err := BuildBinary(res.C, exe, BuildOptions{LeakCheck: true, Sanitize: sanitize, TSan: tsan, Opt: "-O1", PanicAbort: abort}); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(exe)
			if tsan {
				// GCC's ThreadSanitizer rejects the high-entropy ASLR
				// layouts of recent Linux kernels ("unexpected memory
				// mapping"); run without address randomization
				if sa, err := exec.LookPath("setarch"); err == nil {
					cmd = exec.Command(sa, "-R", exe)
				}
			}
			if regexp.MustCompile(`(?m)^// exit: 3$`).Match(src) {
				// the fixture leaks on purpose (status 3 from GBC's own
				// leak check); LeakSanitizer would report it first
				cmd.Env = append(os.Environ(), "ASAN_OPTIONS=detect_leaks=0")
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			code := 0
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			wantCode := 0
			if m := regexp.MustCompile(`(?m)^// exit: (\d+)`).FindSubmatch(src); m != nil {
				wantCode, _ = strconv.Atoi(string(m[1]))
			}
			if code != wantCode {
				t.Errorf("exit status %d, want %d\nstderr:\n%s", code, wantCode, stderr.String())
			}
			for _, m := range regexp.MustCompile(`(?m)^// stderr: (.*)$`).FindAllSubmatch(src, -1) {
				if !strings.Contains(stderr.String(), string(m[1])) {
					t.Errorf("stderr does not contain %q:\n%s", m[1], stderr.String())
				}
			}
			golden := strings.TrimSuffix(file, ".go") + ".out"
			if *update {
				os.WriteFile(golden, stdout.Bytes(), 0o644)
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden file %s (run with -update)", golden)
			}
			if !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout mismatch\n--- got ---\n%s\n--- want ---\n%s", stdout.String(), want)
			}
		})
	}
}

var errRe = regexp.MustCompile(`// ERROR (\w+) "((?:[^"\\]|\\.)*)"`)

func TestFailFixtures(t *testing.T) {
	root := repoRoot(t)
	files, _ := filepath.Glob(filepath.Join(root, "testdata", "fail", "*.go"))
	if len(files) == 0 {
		t.Fatal("no fail fixtures")
	}
	for _, file := range files {
		file := file
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			src, _ := os.ReadFile(file)
			type want struct {
				line     int
				cat, msg string
				matched  bool
			}
			var wants []*want
			for i, line := range strings.Split(string(src), "\n") {
				for _, m := range errRe.FindAllStringSubmatch(line, -1) {
					wants = append(wants, &want{line: i + 1, cat: m[1], msg: strings.ReplaceAll(m[2], `\"`, `"`)})
				}
			}
			if len(wants) == 0 {
				t.Fatal("fixture has no // ERROR annotations")
			}
			res := CompilePaths([]string{file})
			if res.OK() {
				t.Fatal("expected compile errors, got none")
			}
			for _, d := range res.Diags.Sorted() {
				ok := false
				for _, w := range wants {
					if w.line == d.Pos.Line && w.cat == d.Category && strings.Contains(d.Msg, w.msg) {
						w.matched, ok = true, true
					}
				}
				if !ok {
					t.Errorf("unexpected diagnostic: %s", d)
				}
			}
			for _, w := range wants {
				if !w.matched {
					t.Errorf("line %d: missing %s diagnostic containing %q", w.line, w.cat, w.msg)
				}
			}
			if t.Failed() {
				fmt.Fprintln(os.Stderr, res.Diags.String())
			}
		})
	}
}

// TestGoCompat runs fixtures marked "// gocompat" (programs that are also
// valid Go) with the real Go toolchain and checks that the golden output
// agrees, so GBC's semantics are verified against Go where they coincide.
func TestGoCompat(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping go toolchain comparison in -short mode")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not found")
	}
	root := repoRoot(t)
	files, _ := filepath.Glob(filepath.Join(root, "testdata", "run", "*.go"))
	for _, file := range files {
		src, _ := os.ReadFile(file)
		if !bytes.HasPrefix(src, []byte("// gocompat")) {
			continue
		}
		file := file
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(goBin, "run", file)
			var stdout bytes.Buffer
			cmd.Stdout = &stdout
			_ = cmd.Run() // panicking fixtures exit non-zero
			want, err := os.ReadFile(strings.TrimSuffix(file, ".go") + ".out")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("go output differs from GBC golden\n--- go ---\n%s\n--- gbc ---\n%s", stdout.String(), want)
			}
		})
	}
}

// BenchmarkCompile measures front-to-back compile time (to C) of all run
// fixtures; track it in PROGRESS.md to catch analysis slowdowns.
func BenchmarkCompile(b *testing.B) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "run", "*.go"))
	var srcs [][]byte
	for _, f := range files {
		s, _ := os.ReadFile(f)
		srcs = append(srcs, s)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, s := range srcs {
			if r := CompileSource("bench.go", s); !r.OK() {
				b.Fatal(r.Diags)
			}
		}
	}
}
