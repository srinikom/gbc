package translate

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

	"gbc/internal/driver"
)

var update = flag.Bool("update", false, "rewrite golden translations")

func repoRoot(t testing.TB) string {
	wd, _ := os.Getwd()
	return filepath.Join(wd, "..", "..")
}

// directives of a fixture: "// flags: -rc -clone", "// args: ...",
// "// stdin: "..."".
func fixtureOptions(src []byte) Options {
	var o Options
	if m := regexp.MustCompile(`(?m)^// flags: (.*)$`).FindSubmatch(src); m != nil {
		for _, f := range strings.Fields(string(m[1])) {
			switch f {
			case "-rc":
				o.RC = true
			case "-clone":
				o.Clone = true
			case "-strict":
				o.Strict = true // stale directives are errors
			}
		}
	}
	return o
}

func fixtureInput(t testing.TB, src []byte) ([]string, []byte) {
	var args []string
	if m := regexp.MustCompile(`(?m)^// args: (.*)$`).FindSubmatch(src); m != nil {
		args = strings.Fields(string(m[1]))
	}
	var stdin []byte
	if m := regexp.MustCompile(`(?m)^// stdin: (.*)$`).FindSubmatch(src); m != nil {
		s, err := strconv.Unquote(string(m[1]))
		if err != nil {
			t.Fatalf("bad // stdin: directive %s: %v", m[1], err)
		}
		stdin = []byte(s)
	}
	return args, stdin
}

// runGBC compiles a translated program with the GBC compiler (leak check
// on; GBC_SANITIZE=1 adds ASan/UBSan) and runs it. It is compiled as
// gbc run compiles Go input: %T prints Go's spelling of the inferred
// types (ref[T] as *T, docs/design/0024-go-compat-gaps.md decision 2),
// so its output is compared with go run's.
func runGBC(t *testing.T, files map[string][]byte, args []string, stdin []byte) (string, int) {
	return runGBCWith(t, files, args, stdin, "")
}

// runGBCWith is runGBC for the run fixture file ("": none): its
// // stack: directive sets the goroutine stack size, a fixture whose
// point is a leak (// exit: 3) may leak, and the files its //go:embed
// patterns name (testdata/run/embed_data) are next to the translation.
func runGBCWith(t *testing.T, files map[string][]byte, args []string, stdin []byte, file string) (string, int) {
	dir := t.TempDir()
	var src []byte
	if file != "" {
		src, _ = os.ReadFile(file)
		if bytes.Contains(src, []byte("//go:embed")) {
			if err := os.Symlink(filepath.Join(filepath.Dir(file), "embed_data"), filepath.Join(dir, "embed_data")); err != nil {
				t.Fatal(err)
			}
		}
	}
	var paths []string
	for n, b := range files {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	res := driver.Compile(paths, driver.CompileOptions{GoInput: true})
	if !res.OK() {
		t.Fatalf("translated program does not compile:\n%s", res.Diags.String())
	}
	exe := filepath.Join(dir, "prog")
	opts := driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: os.Getenv("GBC_SANITIZE") == "1"}
	if m := regexp.MustCompile(`(?m)^// stack: (\d+)$`).FindSubmatch(src); m != nil {
		opts.Stack, _ = strconv.ParseInt(string(m[1]), 10, 64)
	}
	if err := driver.BuildBinary(res.Out, exe, opts); err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?m)^// exit: 3$`).Match(src) {
		cmd := exec.Command(exe, args...)
		cmd.Dir, cmd.Stdin = t.TempDir(), bytes.NewReader(stdin)
		out, _ := cmd.Output()
		return string(out), 0
	}
	return run(t, exec.Command(exe, args...), stdin)
}

func run(t *testing.T, cmd *exec.Cmd, stdin []byte) (string, int) {
	cmd.Dir = t.TempDir()
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	if code == 3 && strings.Contains(stderr.String(), "leak") {
		t.Errorf("translated program leaks:\n%s", stderr.String())
	}
	return stdout.String(), code
}

// runGo builds and runs the original Go program.
func runGo(t *testing.T, file string, args []string, stdin []byte) (string, int) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not found")
	}
	exe := filepath.Join(t.TempDir(), "goprog")
	b := exec.Command(goBin, "build", "-o", exe, file)
	if out, err := b.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return run(t, exec.Command(exe, args...), stdin)
}

// TestTranslateRun: each testdata/translate/*.go translates to its golden
// GBC source, compiles, runs leak-free and prints what the Go program
// prints (same exit status).
func TestTranslateRun(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(repoRoot(t), "testdata", "translate", "*.go"))
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, file := range files {
		file := file
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			src, _ := os.ReadFile(file)
			res, err := Translate([]string{file}, fixtureOptions(src))
			if err != nil {
				t.Fatal(err)
			}
			if !res.OK() {
				t.Fatalf("translation failed:\n%s", diagList(res.Errors))
			}
			out := res.Files[filepath.Base(file)]
			// translating again gives identical output (internal/translate/AGENTS.md)
			if again, err := Translate([]string{file}, fixtureOptions(src)); err != nil || !bytes.Equal(again.Files[filepath.Base(file)], out) {
				t.Errorf("a second translation differs (err %v)", err)
			}
			golden := strings.TrimSuffix(file, ".go") + ".gbc.golden"
			if *update {
				os.WriteFile(golden, out, 0o644)
			} else if want, err := os.ReadFile(golden); err != nil {
				t.Fatalf("missing %s (run with -update)", golden)
			} else if !bytes.Equal(out, want) {
				t.Errorf("translation differs from %s:\n%s", filepath.Base(golden), out)
			}
			if testing.Short() {
				return
			}
			args, stdin := fixtureInput(t, src)
			got, code := runGBC(t, res.Files, args, stdin)
			want, wcode := runGo(t, file, args, stdin)
			if got != want || code != wcode {
				t.Errorf("output differs (gbc exit %d, go exit %d)\n--- gbc ---\n%s\n--- go ---\n%s", code, wcode, got, want)
			}
		})
	}
}

func diagList(ds []Diag) string {
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(d.String() + "\n")
	}
	return b.String()
}

var cannotRe = regexp.MustCompile(`// CANNOT "((?:[^"\\]|\\.)*)"`)

// TestTranslateFail: programs the translator must reject, with
// `// CANNOT "substring"` on each line that must get a diagnostic.
func TestTranslateFail(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(repoRoot(t), "testdata", "translate", "fail", "*.go"))
	// directive suggestions (M48 T4) are failing fixtures too
	sugg, _ := filepath.Glob(filepath.Join(repoRoot(t), "testdata", "translate", "suggest", "*.go"))
	files = append(files, sugg...)
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, file := range files {
		file := file
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			src, _ := os.ReadFile(file)
			want := map[int][]string{}
			for i, line := range strings.Split(string(src), "\n") {
				for _, m := range cannotRe.FindAllStringSubmatch(line, -1) {
					s, _ := strconv.Unquote(`"` + m[1] + `"`)
					want[i+1] = append(want[i+1], s)
				}
			}
			if len(want) == 0 {
				t.Fatal("fixture has no CANNOT annotations")
			}
			res, err := Translate([]string{file}, fixtureOptions(src))
			if err != nil {
				t.Fatal(err)
			}
			if res.OK() {
				t.Fatalf("translation succeeded; want errors at lines %v", keys(want))
			}
			got := map[int][]string{}
			for _, d := range res.Errors {
				got[d.Pos.Line] = append(got[d.Pos.Line], d.Msg)
			}
			for line, subs := range want {
				for _, s := range subs {
					found := false
					for _, m := range got[line] {
						found = found || strings.Contains(m, s)
					}
					if !found {
						t.Errorf("line %d: no diagnostic containing %q (got %q)", line, s, got[line])
					}
				}
			}
			for line, ms := range got {
				if want[line] == nil {
					t.Errorf("unexpected diagnostic at line %d: %s", line, strings.Join(ms, "; "))
				}
			}
		})
	}
}

func keys(m map[int][]string) []int {
	var out []int
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestTranslateCorpus translates every Go-compatible run fixture and the
// Go twins of the benchmarks (docs/design/0016-translator.md). Fixtures
// must run with their recorded output; benchmarks must translate (or fail
// with the recorded reason) and pass the GBC checker.
func TestTranslateCorpus(t *testing.T) {
	root := repoRoot(t)
	fixtures, _ := filepath.Glob(filepath.Join(root, "testdata", "run", "*.go"))
	for _, file := range fixtures {
		src, _ := os.ReadFile(file)
		if !bytes.HasPrefix(src, []byte("// gocompat")) {
			continue
		}
		file := file
		t.Run("run/"+strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			res, err := Translate([]string{file}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !res.OK() {
				t.Fatalf("translation failed:\n%s", diagList(res.Errors))
			}
			if testing.Short() {
				return
			}
			args, stdin := fixtureInput(t, src)
			got, _ := runGBCWith(t, res.Files, args, stdin, file)
			want, _ := os.ReadFile(strings.TrimSuffix(file, ".go") + ".out")
			if got != string(want) {
				t.Errorf("output differs\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
	// Go benchmark twins: expected outcome without and with opt-in flags
	bench := map[string]struct {
		opts Options
		fail string // expected diagnostic substring ("" = translates)
	}{
		"closures.go":   {},
		"daisy.go":      {},
		"fanin.go":      {},
		"fileio.go":     {},
		"mergesort.go":  {},
		"mutexcount.go": {},
		"pingpong.go":   {},
		"rctree.go":     {fail: "to share them through rc[cell["},
		"rctree.go -rc": {opts: Options{RC: true}},
		"shapes.go":     {},
		// every goroutine writes the one shared slice (GBC: split)
		"spawn.go": {fail: "mutably borrowed"},
		// the named comparison function byKey is passed through an
		// adapter literal since M40 T7; slices.Clone is still missing
		"sorting.go":    {}, // translates since M91 T4 (slices.Clone)
		"textproc.go":   {},
		"tokenize.go":   {}, // borrowing structs (M23, 0025)
		"workerpool.go": {},
	}
	names, _ := filepath.Glob(filepath.Join(root, "bench", "go", "*.go"))
	for _, n := range names {
		if _, ok := bench[filepath.Base(n)]; !ok {
			t.Errorf("bench/go/%[1]s has no expected translation outcome: add `%[2]q: {},` (translates without flags) or `%[2]q: {fail: \"<diagnostic substring>\"},` to the bench map in TestTranslateCorpus (internal/translate/translate_test.go)", filepath.Base(n), filepath.Base(n))
		}
	}
	for key, want := range bench {
		key, want := key, want
		t.Run("bench/"+key, func(t *testing.T) {
			t.Parallel()
			file := filepath.Join(root, "bench", "go", strings.Fields(key)[0])
			res, err := Translate([]string{file}, want.opts)
			if err != nil {
				t.Fatal(err)
			}
			if want.fail == "" {
				if !res.OK() {
					t.Fatalf("translation failed:\n%s", diagList(res.Errors))
				}
				return
			}
			if res.OK() {
				t.Fatalf("translation succeeded; want %q", want.fail)
			}
			if !strings.Contains(diagList(res.Errors), want.fail) {
				t.Errorf("want a diagnostic containing %q, got:\n%s", want.fail, diagList(res.Errors))
			}
		})
	}
}

// TestModes checks the inferred signatures of small functions.
func TestModes(t *testing.T) {
	cases := []struct{ src, want string }{
		{"func f(xs []int) int { return xs[0] }", "func f(xs view[int]) int"},
		{"func f(xs []int) { xs[0] = 1 }", "func f(xs mutview[int])"},
		{"func f(xs []int) []int { return append(xs, 1) }", "func f(xs []int) []int"},
		{"func f(xs []int) { for len(xs) > 0 { xs = xs[1:] } }", "func f(xs view[int])"},
		{"func f(s string) int { return len(s) }", "func f(s ref[string]) int"},
		{"func f(m map[string]int) { m[\"a\"] = 1 }", "func f(m mut[map[string]int])"},
		{"func f(m map[string]int) int { return m[\"a\"] }", "func f(m ref[map[string]int]) int"},
		{"type T struct{ n int; s string }\nfunc f(p *T) { p.n++ }", "func f(p mut[T])"},
		{"type T struct{ n int; s string }\nfunc f(p *T) int { return p.n }", "func f(p ref[T]) int"},
		{"type T struct{ n int; s string }\nfunc f(p *T) bool { return p == nil }", "func f(p ref[T, nil]) bool"},
		{"func f(p *int) bool { return p == nil }", "func f(p ref[*int]) bool"},
		{"type T struct{ n int; next *T }\nfunc f(p *T) bool { return p.next == nil }", "func f(p ref[*T]) bool"},
		{"type T struct{ n int }\nfunc (t *T) Get() int {\n\tif t == nil {\n\t\treturn 0\n\t}\n\treturn t.n\n}", "func (t ref[T, nil]) Get() int"},
		{"type T struct{ n int; s string }\nfunc (t *T) Inc() { t.n++ }", "func (t mut[T]) Inc()"},
		{"type T struct{ n int; s string }\nfunc (t T) Name() string { return t.s }", "func (t ref[T] /*gbc:value*/) Name() string"},
		{"func g(xs []int) { xs[0] = 2 }\nfunc f(xs []int) { g(xs) }", "func f(xs mutview[int])"},
		{"func f(e error) bool { return e == nil }", "func f(e error) bool"},
		{"func f(n int, xs []string) string { return xs[n] }", "func f(n int, xs view[string]) string"},
	}
	for i, c := range cases {
		src := "package main\n\n" + c.src + "\n\nfunc main() {}\n"
		res, err := TranslateSources([]string{"m.go"}, map[string][]byte{"m.go": []byte(src)}, Options{})
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		out := string(res.Files["m.go"])
		if !strings.Contains(out, c.want) {
			t.Errorf("case %d: %s\nwant %q in:\n%s%s", i, c.src, c.want, out, diagList(res.Errors))
		}
	}
}

// FuzzTranslate: the translator must not crash on any valid Go program
// (invalid ones are rejected by the type checker up front).
func FuzzTranslate(f *testing.F) {
	files, _ := filepath.Glob(filepath.Join(repoRoot(f), "testdata", "translate", "*.go"))
	fails, _ := filepath.Glob(filepath.Join(repoRoot(f), "testdata", "translate", "fail", "*.go"))
	for _, p := range append(files, fails...) {
		b, _ := os.ReadFile(p)
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("translator panic: %v\n%s", r, src)
			}
		}()
		res, err := TranslateSources([]string{"f.go"}, map[string][]byte{"f.go": src}, Options{Clone: len(src)%2 == 0, RC: len(src)%3 == 0})
		if err != nil || res == nil {
			return
		}
		_ = fmt.Sprint(res.Errors)
	})
}
