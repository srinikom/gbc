package driver_test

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

	"gbc/internal/codegen"
	"gbc/internal/driver"
	"gbc/internal/gosrc"
	"gbc/internal/translate"
)

var update = flag.Bool("update", false, "update golden .out files")

// The fixture harness (testdata/AGENTS.md). It is an external test
// package because it compiles through internal/gosrc, which imports the
// driver (M53 T6).
//
// Fixtures are compiled as gbc run, gbc build and gbc check compile
// them (compileFixture): the language is detected (gosrc.Detect), Go
// input is lowered by the translator and its diagnostics are at Go
// positions; a file in GBC syntax is compiled as GBC. Unlike the CLI's
// -lang=auto there is no fallback to GBC for Go syntax that fails Go's
// type check: a fixture in Go syntax is a Go program, and go/types'
// errors are its diagnostics (category type). testdata/gbcsyntax holds
// the checker's tests of the GBC syntax itself (M53 P7), compiled with
// -lang=gbc; each starts with //go:build gbc.
//
// Run fixtures (testdata/run/*.go, testdata/gbcsyntax/run/*.go):
//   - must compile without diagnostics,
//   - are built with the leak check enabled (exit status 3 on leaks),
//     and with debug information if they are Go (as gbc build does),
//   - stdout must match name.out; directives in comments:
//     // exit: N        expected exit status (default 0)
//     // stderr: text   expected substring of stderr
//     // panic: abort    build with the abort panic strategy
//     // args: a b c     command-line arguments (space-separated)
//     // stdin: "text"   standard input (a Go string literal)
//     // stack: N        goroutine stack size in bytes (-stack)
//     // env: K=V ...    environment variables
//     // tsan: skip ...  not run under ThreadSanitizer (reason follows)
//     // tsan: threads ...  under ThreadSanitizer, run on the threads
//                       runtime only (reason follows)
//     // sched: user     run on that goroutine runtime only (concurrent
//                       programs otherwise run on both)
//   - run in a fresh temporary working directory (file I/O fixtures
//     create their files there).
//
// Fail fixtures (testdata/fail/*.go, testdata/gbcsyntax/fail/*.go):
// each line carrying
//
//	// ERROR category "message substring"
//
// must produce a diagnostic of that category on that line, and every
// diagnostic must be expected. For Go input the line is the Go line
// (M53 P8): errors the translator reports have category translate,
// go/types' errors category type, in go/types' words.

// repoRoot is the repository's root directory.
func repoRoot(t testing.TB) string {
	wd, _ := os.Getwd()
	return filepath.Join(wd, "..", "..")
}

// compileFixture compiles paths as gbc build (check: gbc check) does,
// in lang ("go", "gbc"; "" detects it without the GBC fallback).
func compileFixture(paths []string, lang string, check bool) *gosrc.Result {
	if lang == "" {
		lang = gosrc.Detect(paths).String()
	}
	return gosrc.Compile(paths, gosrc.Options{Lang: lang, Check: check})
}

func TestRunFixtures(t *testing.T) {
	runFixtures(t, filepath.Join(repoRoot(t), "testdata", "run"), "")
}

// TestGBCSyntaxRunFixtures runs the run fixtures of the GBC syntax
// (testdata/gbcsyntax/run, M53 P7) as GBC.
func TestGBCSyntaxRunFixtures(t *testing.T) {
	runFixtures(t, filepath.Join(repoRoot(t), "testdata", "gbcsyntax", "run"), "gbc")
}

func runFixtures(t *testing.T, dir, lang string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	if len(files) == 0 {
		t.Fatalf("no run fixtures in %s", dir)
	}
	for _, file := range files {
		file := file
		name := strings.TrimSuffix(filepath.Base(file), ".go")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if lang == "gbc" {
				gbcTagged(t, file)
			}
			runFixture(t, file, file, strings.TrimSuffix(file, ".go")+".out", false, lang)
		})
	}
}

// gbcTagged checks that a fixture of the GBC syntax is a gbc-tagged
// file (M53 P7).
func gbcTagged(t *testing.T, file string) {
	src, _ := os.ReadFile(file)
	if !bytes.HasPrefix(src, []byte("//go:build gbc\n")) {
		t.Errorf("%s: a GBC-syntax fixture starts with //go:build gbc", filepath.Base(file))
	}
}

// TestReleaseFixtures runs the gocompat, conc_* and sync_* run fixtures
// built with -release, the whole program as one C file
// (docs/design/0027-build-cache.md decision 5): it is the mode the
// benchmarks use, and gcc inlines the runtime into the program there.
func TestReleaseFixtures(t *testing.T) {
	root := repoRoot(t)
	var files []string
	for _, pat := range []string{"gocompat*.go", "conc_*.go", "sync_*.go"} {
		m, _ := filepath.Glob(filepath.Join(root, "testdata", "run", pat))
		files = append(files, m...)
	}
	if len(files) < 10 {
		t.Fatalf("only %d release fixtures", len(files))
	}
	for _, file := range files {
		file := file
		name := strings.TrimSuffix(filepath.Base(file), ".go")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runFixture(t, file, file, strings.TrimSuffix(file, ".go")+".out", true, "")
		})
	}
}

// TestPkgRunFixtures runs multi-package programs
// (testdata/pkgs/run/NAME/ with a go.mod; directives in NAME/main.go;
// golden output NAME.out) — docs/design/0013-packages.md.
func TestPkgRunFixtures(t *testing.T) {
	root := repoRoot(t)
	dirs, _ := filepath.Glob(filepath.Join(root, "testdata", "pkgs", "run", "*", "go.mod"))
	if len(dirs) == 0 {
		t.Fatal("no package run fixtures")
	}
	for _, mod := range dirs {
		dir := filepath.Dir(mod)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			runFixture(t, dir, filepath.Join(dir, "main.go"), dir+".out", false, "")
		})
	}
}

// runFixture compiles target (a file or package directory) in lang (""
// detects it), runs it and checks it against the directives in hdr and
// the golden file; release builds it as one C file (-release).
func runFixture(t *testing.T, target, hdr, golden string, release bool, lang string) {
	// GBC_SANITIZE=1: ASan+UBSan; GBC_SANITIZE=thread: ThreadSanitizer
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	tsan := os.Getenv("GBC_SANITIZE") == "thread"
	src, _ := os.ReadFile(hdr)
	res := compileFixture([]string{target}, lang, false)
	if !res.OK() {
		t.Fatalf("compile errors (%s input):\n%s", res.Lang, res.Diags.String())
	}
	abort := regexp.MustCompile(`(?m)^// panic: abort$`).Match(src)
	opts := driver.BuildOptions{LeakCheck: true, Sanitize: sanitize, TSan: tsan, Opt: "-O1", PanicAbort: abort, Release: release}
	opts.Debug = res.Lang == translate.LangGo // as gbc build does for Go input
	if m := regexp.MustCompile(`(?m)^// stack: (\d+)$`).FindSubmatch(src); m != nil {
		opts.Stack, _ = strconv.ParseInt(string(m[1]), 10, 64)
	}
	if tsan && regexp.MustCompile(`(?m)^// tsan: skip`).Match(src) {
		t.Skip("fixture not run under ThreadSanitizer")
	}
	tsanThreads := tsan && regexp.MustCompile(`(?m)^// tsan: threads`).Match(src)
	if !strings.Contains(res.C, "#define GBC_THREADS") {
		runBinary(t, res.Out, opts, src, golden)
		return
	}
	// concurrent programs run on both goroutine runtimes
	// (docs/design/0017-scheduler.md); GBC_MAXPROCS from the
	// environment applies to the user-space scheduler
	scheds := []string{"user", "threads"}
	if m := regexp.MustCompile(`(?m)^// sched: (\w+)$`).FindSubmatch(src); m != nil {
		if !opts.UserSched() && string(m[1]) == "user" {
			t.Skip("the user-space scheduler is not available on this target")
		}
		if sanitize || tsan {
			// the sanitizers report faults (stack overflow) themselves
			t.Skip("runtime-specific fault fixture")
		}
		scheds = []string{string(m[1])}
	}
	for _, sched := range scheds {
		t.Run(sched, func(t *testing.T) {
			if tsanThreads && sched != "threads" {
				t.Skip("fixture runs under ThreadSanitizer on the threads runtime only")
			}
			o := opts
			o.Sched = sched
			runBinary(t, res.Out, o, src, golden)
		})
	}
}

// runBinary builds C source with opts, runs it and checks it against the
// directives in src and the golden file.
func runBinary(t *testing.T, c *codegen.Output, opts driver.BuildOptions, src []byte, golden string) {
	exe := filepath.Join(t.TempDir(), "prog")
	if err := driver.BuildBinary(c, exe, opts); err != nil {
		t.Fatal(err)
	}
	tsan := opts.TSan
	args, stdin := fixtureInput(t, src)
	cmd := exec.Command(exe, args...)
	if tsan {
		// GCC's ThreadSanitizer rejects the high-entropy ASLR
		// layouts of recent Linux kernels ("unexpected memory
		// mapping"); run without address randomization
		if sa, err := exec.LookPath("setarch"); err == nil {
			cmd = exec.Command(sa, append([]string{"-R", exe}, args...)...)
		}
	}
	cmd.Dir = t.TempDir()
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Env = os.Environ()
	if m := regexp.MustCompile(`(?m)^// env: (.*)$`).FindSubmatch(src); m != nil {
		cmd.Env = append(cmd.Env, strings.Fields(string(m[1]))...)
	}
	if regexp.MustCompile(`(?m)^// exit: 3$`).Match(src) {
		// the fixture leaks on purpose (status 3 from GBC's own
		// leak check); LeakSanitizer would report it first
		cmd.Env = append(cmd.Env, "ASAN_OPTIONS=detect_leaks=0")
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
}

// fixtureInput returns the command-line arguments and standard input
// given by a fixture's "// args:" and "// stdin:" directives.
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

var errRe = regexp.MustCompile(`// ERROR (\w+) "((?:[^"\\]|\\.)*)"`)

func TestFailFixtures(t *testing.T) {
	failFixtures(t, filepath.Join(repoRoot(t), "testdata", "fail"), "")
}

// TestGBCSyntaxFailFixtures checks the fail fixtures of the GBC syntax
// (testdata/gbcsyntax/fail, M53 P7) as GBC.
func TestGBCSyntaxFailFixtures(t *testing.T) {
	failFixtures(t, filepath.Join(repoRoot(t), "testdata", "gbcsyntax", "fail"), "gbc")
}

func failFixtures(t *testing.T, dir, lang string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	if len(files) == 0 {
		t.Fatalf("no fail fixtures in %s", dir)
	}
	for _, file := range files {
		file := file
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			if lang == "gbc" {
				gbcTagged(t, file)
			}
			failFixture(t, file, []string{file}, lang, false)
		})
	}
}

// TestPkgFailFixtures checks multi-package programs that must be rejected
// (testdata/pkgs/fail/NAME/ with a go.mod; // ERROR annotations in any of
// its .go files, including imported packages).
func TestPkgFailFixtures(t *testing.T) {
	pkgFailFixtures(t, filepath.Join(repoRoot(t), "testdata", "pkgs", "fail"), "")
}

// TestGBCSyntaxPkgFailFixtures checks the package fail fixtures of
// testdata/gbcsyntax/pkgs/fail as GBC: the GBC loader's import
// resolution errors (M53 P7), every file gbc-tagged.
func TestGBCSyntaxPkgFailFixtures(t *testing.T) {
	pkgFailFixtures(t, filepath.Join(repoRoot(t), "testdata", "gbcsyntax", "pkgs", "fail"), "gbc")
}

func pkgFailFixtures(t *testing.T, root, lang string) {
	mods, _ := filepath.Glob(filepath.Join(root, "*", "go.mod"))
	if len(mods) == 0 {
		t.Fatalf("no package fail fixtures in %s", root)
	}
	for _, mod := range mods {
		dir := filepath.Dir(mod)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			files := goFiles(dir)
			if lang == "gbc" {
				for _, f := range files {
					gbcTagged(t, f)
				}
			}
			failFixture(t, dir, files, lang, false)
		})
	}
}

// goFiles lists the .go files below dir.
func goFiles(dir string) []string {
	var files []string
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(p, ".go") {
			files = append(files, p)
		}
		return nil
	})
	return files
}

// TestPkgLibFixtures checks library packages with gbc check
// (docs/design/0031-translate-modules.md decision 3): each
// testdata/pkgs/lib/NAME/ is a module whose root package is not package
// main; gbc check must accept it (and its local imports) without a func
// main, while gbc build/run still requires package main.
// testdata/pkgs/libfail/NAME/ libraries carry // ERROR annotations in any
// of their files.
func TestPkgLibFixtures(t *testing.T) {
	root := repoRoot(t)
	mods, _ := filepath.Glob(filepath.Join(root, "testdata", "pkgs", "lib", "*", "go.mod"))
	if len(mods) == 0 {
		t.Fatal("no library fixtures")
	}
	for _, mod := range mods {
		dir := filepath.Dir(mod)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			res := compileFixture([]string{dir}, "", true)
			if !res.OK() {
				t.Fatalf("gbc check on the library failed:\n%s", res.Diags.String())
			}
			if res.C != "" || res.Out != nil {
				t.Errorf("gbc check on a library generated code")
			}
			res = compileFixture([]string{dir}, "", false)
			if res.OK() || !strings.Contains(res.Diags.String(), "the program's package must be package main") {
				t.Errorf("gbc build on a library: want the package-main error, got:\n%s", res.Diags.String())
			}
		})
	}
	fails, _ := filepath.Glob(filepath.Join(root, "testdata", "pkgs", "libfail", "*", "go.mod"))
	if len(fails) == 0 {
		t.Fatal("no library fail fixtures")
	}
	for _, mod := range fails {
		dir := filepath.Dir(mod)
		t.Run("fail/"+filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			failFixture(t, dir, goFiles(dir), "", true)
		})
	}
}

// failFixture compiles target in lang ("" detects it; check: as gbc
// check) and matches its diagnostics against the // ERROR annotations
// in files.
func failFixture(t *testing.T, target string, files []string, lang string, check bool) {
	type want struct {
		file     string
		line     int
		cat, msg string
		matched  bool
	}
	var wants []*want
	for _, file := range files {
		src, _ := os.ReadFile(file)
		abs, _ := filepath.Abs(file)
		for i, line := range strings.Split(string(src), "\n") {
			for _, m := range errRe.FindAllStringSubmatch(line, -1) {
				wants = append(wants, &want{file: abs, line: i + 1, cat: m[1], msg: strings.ReplaceAll(m[2], `\"`, `"`)})
			}
		}
	}
	if len(wants) == 0 {
		t.Fatal("fixture has no // ERROR annotations")
	}
	res := compileFixture([]string{target}, lang, check)
	if res.OK() {
		t.Fatalf("expected compile errors, got none (%s input)", res.Lang)
	}
	for _, d := range res.Diags.Sorted() {
		ok := false
		abs, _ := filepath.Abs(d.Pos.Filename)
		// a checker error in Go input is shown as error[translate]; the
		// annotation names the checker's category, its cause (M53 T6)
		cat := d.Category
		if d.Cause != "" {
			cat = d.Cause
		}
		for _, w := range wants {
			if w.file == abs && w.line == d.Pos.Line && w.cat == cat && strings.Contains(d.Msg, w.msg) {
				w.matched, ok = true, true
			}
		}
		if !ok {
			t.Errorf("unexpected diagnostic (category %s): %s", cat, d)
		}
	}
	for _, w := range wants {
		if !w.matched {
			t.Errorf("%s:%d: missing %s diagnostic containing %q", filepath.Base(w.file), w.line, w.cat, w.msg)
		}
	}
	if t.Failed() {
		fmt.Fprintf(os.Stderr, "%s input:\n%s\n", res.Lang, res.Diags.String())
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
	mains, _ := filepath.Glob(filepath.Join(root, "testdata", "pkgs", "run", "*", "main.go"))
	files = append(files, mains...)
	for _, file := range files {
		src, _ := os.ReadFile(file)
		if !bytes.HasPrefix(src, []byte("// gocompat")) {
			continue
		}
		file := file
		name, golden := strings.TrimSuffix(filepath.Base(file), ".go"), strings.TrimSuffix(file, ".go")+".out"
		pkg := filepath.Base(file) == "main.go" && filepath.Base(filepath.Dir(filepath.Dir(file))) == "run" && strings.Contains(file, string(filepath.Separator)+"pkgs"+string(filepath.Separator))
		if pkg {
			name, golden = "pkgs/"+filepath.Base(filepath.Dir(file)), filepath.Dir(file)+".out"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args, stdin := fixtureInput(t, src)
			cmd := exec.Command(goBin, append([]string{"run", file}, args...)...)
			cmd.Dir = t.TempDir()
			if pkg {
				cmd = exec.Command(goBin, append([]string{"run", "."}, args...)...)
				cmd.Dir = filepath.Dir(file)
			}
			cmd.Stdin = bytes.NewReader(stdin)
			var stdout bytes.Buffer
			cmd.Stdout = &stdout
			_ = cmd.Run() // panicking fixtures exit non-zero
			want, err := os.ReadFile(golden)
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
// fixtures; track it in docs/performance.md to catch analysis slowdowns.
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
			if r := driver.CompileSource("bench.go", s); !r.OK() {
				b.Fatal(r.Diags)
			}
		}
	}
}
