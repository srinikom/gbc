// Package testing: GBC standard library (docs/design/0040-go-source-mode.md,
// "gbc test", M52).
//
// A test receives its *T as mut[T]: an owned handle the runner keeps,
// lent to the test function for the duration of the call. Run lends a
// new T to a borrowing closure. FailNow and SkipNow end the test
// function by unwinding it (its deferred calls run), as runtime.Goexit
// does in Go; the runner stops the unwinding. The reporting methods and
// functions that call Helper receive their caller's position from the
// compiler (//gbc:callsite, //gbc:helper: 0040 "Call sites"), which is
// what Go prints before each message.
//
// The output has go test's format: "--- FAIL: TestX (0.00s)" followed
// by the test's messages, indented; with -test.v, "=== RUN" lines and
// messages as they are written, and "=== NAME" when a test's messages
// follow a subtest's.
package testing

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// common is the state and the reporting methods T, B (and F) share,
// as in Go.
type common struct {
	name     string
	chatty   bool
	failed   bool
	skipped  bool
	finished bool
	start    time.Time
	// out holds the test's report: its messages (unless chatty: they
	// were printed when written) and its subtests' reports, one line
	// each, relative to the test's own indentation.
	out      []string
	cleanups []*func()
	subNames map[string]int
	tempDir  string
	tempSeq  int
	// last is the name of the test whose output was printed last
	// (chatty): moved into a subtest while it runs, then back.
	last string
	// bench: a benchmark's (B's) state
	bench bool
}

// T is the state of one test or subtest.
type T struct {
	common
}

// TB is the interface common to T, B and F: the methods test helpers
// use. The reporting methods receive their caller's position through
// the interface too. (A variadic method spells the mut marker "_ mut":
// Go's parser reads "mut, args ...any" as two variadic names.)
type TB interface {
	Cleanup(mut, f *func())
	//gbc:callsite
	Error(_ mut, args ...any)
	//gbc:callsite
	Errorf(_ mut, format ref[string], args ...any)
	Fail(mut)
	FailNow(mut)
	Failed() bool
	//gbc:callsite
	Fatal(_ mut, args ...any)
	//gbc:callsite
	Fatalf(_ mut, format ref[string], args ...any)
	//gbc:helper
	Helper(mut)
	//gbc:callsite
	Log(_ mut, args ...any)
	//gbc:callsite
	Logf(_ mut, format ref[string], args ...any)
	Name() string
	Setenv(mut, key, value ref[string])
	//gbc:callsite
	Skip(_ mut, args ...any)
	SkipNow(mut)
	//gbc:callsite
	Skipf(_ mut, format ref[string], args ...any)
	Skipped() bool
	TempDir(mut) string
}

// errGoexit is the panic value FailNow and SkipNow unwind the test with.
var errGoexit = errors.New("testing: test function stopped by FailNow or SkipNow")

// Name returns the name of the running test or subtest.
func (t ref[common]) Name() string { return clone(t.name) }

// Failed reports whether the test has failed.
func (t ref[common]) Failed() bool { return t.failed }

// Skipped reports whether the test was skipped.
func (t ref[common]) Skipped() bool { return t.skipped }

// Fail marks the test as failed but continues execution.
func (t mut[common]) Fail() { t.failed = true }

// FailNow marks the test as failed and stops its execution: the test
// function unwinds (its deferred calls run) and the next test runs.
func (t mut[common]) FailNow() {
	t.failed = true
	t.finished = true
	panic(errGoexit)
}

// SkipNow marks the test as skipped and stops its execution.
func (t mut[common]) SkipNow() {
	t.skipped = true
	t.finished = true
	panic(errGoexit)
}

// Helper marks the calling function as a test helper: the messages it
// reports name its caller's position (the compiler passes the call
// site; 0040 "Call sites").
//
//gbc:helper
func (t mut[common]) Helper() {}

// Log formats its arguments as fmt.Sprintln does and records the text
// in the test's output.
//
//gbc:callsite
func (t mut[common]) Log(args ...any) { t.log(callsite, fmt.Sprintln(args...)) }

// Logf formats its arguments as fmt.Sprintf does and records the text.
//
//gbc:callsite
func (t mut[common]) Logf(format ref[string], args ...any) {
	t.log(callsite, fmt.Sprintf(*format, args...))
}

// Error is Log followed by Fail.
//
//gbc:callsite
func (t mut[common]) Error(args ...any) {
	t.log(callsite, fmt.Sprintln(args...))
	t.failed = true
}

// Errorf is Logf followed by Fail.
//
//gbc:callsite
func (t mut[common]) Errorf(format ref[string], args ...any) {
	t.log(callsite, fmt.Sprintf(*format, args...))
	t.failed = true
}

// Fatal is Log followed by FailNow.
//
//gbc:callsite
func (t mut[common]) Fatal(args ...any) {
	t.log(callsite, fmt.Sprintln(args...))
	t.FailNow()
}

// Fatalf is Logf followed by FailNow.
//
//gbc:callsite
func (t mut[common]) Fatalf(format ref[string], args ...any) {
	t.log(callsite, fmt.Sprintf(*format, args...))
	t.FailNow()
}

// Skip is Log followed by SkipNow.
//
//gbc:callsite
func (t mut[common]) Skip(args ...any) {
	t.log(callsite, fmt.Sprintln(args...))
	t.SkipNow()
}

// Skipf is Logf followed by SkipNow.
//
//gbc:callsite
func (t mut[common]) Skipf(format ref[string], args ...any) {
	t.log(callsite, fmt.Sprintf(*format, args...))
	t.SkipNow()
}

// log records "file.go:line: msg", as Go's decorate does: a final
// newline is dropped and later lines are indented by four more spaces.
func (t mut[common]) log(site ref[string], msg string) {
	msg = strings.TrimSuffix(&msg, &"\n")
	text := *site + ": " + strings.ReplaceAll(&msg, &"\n", &"\n    ")
	if t.chatty {
		t.printf(&text)
		return
	}
	lines := strings.Split(&text, &"\n")
	for i := range lines {
		t.out = append(t.out, take(lines[i]))
	}
}

// printf prints a chatty message line, preceded by "=== NAME" when the
// last output was another test's.
func (t mut[common]) printf(text ref[string]) {
	if t.bench {
		// benchmarks print their messages as written, without === NAME
		lines := strings.Split(text, &"\n")
		for i := range lines {
			fmt.Printf("    %s\n", lines[i])
		}
		return
	}
	if t.last != t.name {
		fmt.Printf("=== NAME  %s\n", t.name)
		t.last = clone(t.name)
	}
	lines := strings.Split(text, &"\n")
	for i := range lines {
		fmt.Printf("    %s\n", lines[i])
	}
}

// Cleanup registers a function to run when the test and all its
// subtests complete, in last-added, first-called order.
func (t mut[common]) Cleanup(f *func()) { t.cleanups = append(t.cleanups, f) }

// TempDir returns a new temporary directory for the test, removed when
// the test completes. Each call returns a new directory.
func (t mut[common]) TempDir() string {
	if t.tempDir == "" {
		pattern := strings.Map(func(r rune) rune {
			if r == '/' || r == '\\' || r == ':' || r == '<' || r == '>' || r == '|' || r == '?' || r == '*' || r == '"' {
				return '_'
			}
			return r
		}, &t.name)
		dir, err := os.MkdirTemp(&"", &pattern)
		if err != nil {
			t.fatalNoSite(fmt.Sprintf("TempDir: %v", err))
		}
		t.tempDir = clone(dir)
		t.Cleanup(&func() { os.RemoveAll(&dir) })
	}
	t.tempSeq++
	dir := fmt.Sprintf("%s/%03d", t.tempDir, t.tempSeq)
	if err := os.Mkdir(&dir, 0o777); err != nil {
		t.fatalNoSite(fmt.Sprintf("TempDir: %v", err))
	}
	return dir
}

// Setenv sets an environment variable for the duration of the test;
// its earlier value is restored when the test completes.
func (t mut[common]) Setenv(key, value ref[string]) {
	prev, ok := os.LookupEnv(key)
	if err := os.Setenv(key, value); err != nil {
		t.fatalNoSite(fmt.Sprintf("Setenv: %v", err))
	}
	k := clone(*key)
	if ok {
		t.Cleanup(&func() { os.Setenv(&k, &prev) })
	} else {
		t.Cleanup(&func() { os.Unsetenv(&k) })
	}
}

func (t mut[common]) fatalNoSite(msg string) {
	t.log(&"testing.go:1", msg)
	t.FailNow()
}

// Run runs f as a subtest of t named name and reports whether it
// succeeded. The subtest's report becomes part of t's.
func (t mut[T]) Run(name ref[string], f func(mut[T])) bool {
	sub := newT(t.name+"/"+t.subName(name), t.chatty)
	sub.last = take(t.last)
	runT(mut(sub), f)
	t.last = take(sub.last)
	if sub.failed {
		t.failed = true
	}
	lines := sub.report()
	for i := range lines {
		t.out = append(t.out, take(lines[i]))
	}
	return !sub.failed
}

// subName rewrites a subtest name as Go does: spaces become
// underscores, and a repeated name gets a #NN suffix.
func (t mut[common]) subName(name ref[string]) string {
	n := strings.ReplaceAll(name, &" ", &"_")
	if t.subNames == nil {
		t.subNames = map[string]int{}
	}
	seen := t.subNames[n]
	t.subNames[clone(n)] = seen + 1
	if seen > 0 {
		return fmt.Sprintf("%s#%02d", n, seen)
	}
	return n
}

func newT(name string, chatty bool) T {
	return T{common: common{name: name, chatty: chatty, start: time.Now()}}
}

// runT runs the test function, then the cleanups, last first.
func runT(t mut[T], f func(mut[T])) {
	if t.chatty {
		fmt.Printf("=== RUN   %s\n", t.name)
		t.last = clone(t.name)
	}
	call(t, f)
	t.runCleanups()
	t.finished = true
}

// runCleanups runs the cleanups, last first.
func (t mut[common]) runCleanups() {
	for i := len(t.cleanups) - 1; i >= 0; i-- {
		c := take(t.cleanups[i])
		callCleanup(c)
	}
	t.cleanups = nil
}

// call runs f(t) and stops the unwinding FailNow and SkipNow start.
func call(t mut[T], f func(mut[T])) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); !ok || e != errGoexit {
				panic(r)
			}
		}
	}()
	f(t)
}

func callCleanup(c *func()) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); !ok || e != errGoexit {
				panic(r)
			}
		}
	}()
	c()
}

// report returns the test's result lines: "--- FAIL" with its output
// when it failed; "--- PASS" / "--- SKIP" too when chatty.
func (t ref[common]) report() []string {
	d := fmt.Sprintf("%.2fs", time.Since(t.start).Seconds())
	var lines []string
	switch {
	case t.failed:
		lines = append(lines, fmt.Sprintf("--- FAIL: %s (%s)", t.name, d))
	case !t.chatty:
		return nil
	case t.skipped:
		lines = append(lines, fmt.Sprintf("--- SKIP: %s (%s)", t.name, d))
	default:
		lines = append(lines, fmt.Sprintf("--- PASS: %s (%s)", t.name, d))
	}
	for i := range t.out {
		lines = append(lines, "    "+t.out[i])
	}
	return lines
}

// InternalTest is a test function and its name (the test runner's
// table, written by gbc test).
type InternalTest struct {
	Name string
	F    *func(mut[T])
}

// RunTests runs the tests in order, printing their reports, and
// reports whether all passed. chatty is -test.v.
func RunTests(tests []InternalTest, chatty bool) bool {
	ok := true
	leakcheck := flag(&"leakcheck")
	last := ""
	for i := range tests {
		start := time.Now()
		before := liveAllocs() - heapString(&last)
		failed, report, newLast := runTest(&tests[i].Name, tests[i].F, chatty, take(last))
		last = newLast
		if leakcheck {
			// what the test left allocated, its T dropped: the report
			// and the last output's name are the runner's
			if n := liveAllocs() - heapString(&last) - heapString(&report) - before; n > 0 {
				failed = true
				report = leakReport(&tests[i].Name, &report, n, time.Since(start))
			}
		}
		if report != "" {
			fmt.Println(report)
		}
		if failed {
			ok = false
		}
	}
	return ok
}

// Externs (runtime/gbc_std.h): the number of allocations not yet freed
// (the running goroutine's and those of exited goroutines), and 1 if s
// owns a heap buffer (an allocation), else 0.
func liveAllocs() int64
func heapString(s ref[string]) int64

// runTest runs one top-level test and returns whether it failed, its
// report (lines joined) and the name of the test whose output was
// printed last (moved in as last). The test's T is dropped on return.
func runTest(name ref[string], f func(mut[T]), chatty bool, last string) (bool, string, string) {
	t := newT(clone(*name), chatty)
	t.last = last
	runT(mut(t), f)
	lines := t.report()
	return t.failed, strings.Join(lines[:], &"\n"), take(t.last)
}

// leakReport is the report of a test that left n allocations behind
// (-test.leakcheck): it fails, whatever it reported.
func leakReport(name ref[string], report ref[string], n int64, d time.Duration) string {
	text := ""
	switch {
	case strings.HasPrefix(report, &"--- PASS: "), strings.HasPrefix(report, &"--- SKIP: "):
		text = "--- FAIL: " + (*report)[len("--- PASS: "):]
	case *report == "":
		text = fmt.Sprintf("--- FAIL: %s (%.2fs)", *name, d.Seconds())
	default:
		text = clone(*report)
	}
	plural := "s"
	if n == 1 {
		plural = ""
	}
	return text + fmt.Sprintf("\n    leak check: %d allocation%s not freed by the test", n, plural)
}

// Main runs the tests (with -test.v among the program's arguments:
// verbosely), prints PASS or FAIL, and exits with status 1 on failure,
// as a go test binary does.
func Main(tests []InternalTest) {
	m := MainStart("", tests, nil, nil, nil)
	os.Exit(m.Run())
}

// M is the argument of a package's TestMain function.
type M struct {
	importPath string
	tests      []InternalTest
	benchmarks []InternalBenchmark
	fuzz       []InternalFuzzTarget
	examples   []InternalExample
	exitCode   int
}

// MainStart prepares the tests, benchmarks, fuzz targets and examples
// of the package importPath for TestMain (gbc test's runner), in Go's
// argument order. The benchmarks are those -bench selected (the runner
// is generated after matching).
func MainStart(importPath string, tests []InternalTest, benchmarks []InternalBenchmark, fuzzTargets []InternalFuzzTarget, examples []InternalExample) M {
	return M{importPath: importPath, tests: tests, benchmarks: benchmarks, fuzz: fuzzTargets, examples: examples}
}

// Run runs the tests, the fuzz targets (over their seed corpus), the
// examples, then the benchmarks, as go test does, prints PASS or FAIL,
// and returns the exit code (0 or 1) for os.Exit.
func (m mut[M]) Run() int {
	chatty := flag(&"v")
	ran := len(m.tests) > 0 || len(m.fuzz) > 0 || len(m.examples) > 0
	ok := RunTests(take(m.tests), chatty)
	if !RunFuzzTargets(take(m.fuzz), chatty) {
		ok = false
	}
	if !RunExamples(take(m.examples), chatty) {
		ok = false
	}
	if !RunBenchmarks(&m.importPath, take(m.benchmarks), chatty) {
		ok = false
	}
	if _, bench := flagValue(&"bench"); !ran && !bench {
		os.Stderr.WriteString(&"testing: warning: no tests to run\n")
	}
	if ok {
		fmt.Println("PASS")
		m.exitCode = 0
	} else {
		fmt.Println("FAIL")
		m.exitCode = 1
	}
	return m.exitCode
}

// ExitCode is the result of the last Run: what gbc test's runner exits
// with when TestMain returns (as go test does).
func (m ref[M]) ExitCode() int { return m.exitCode }

// Short reports whether -test.short is set.
func Short() bool { return flag(&"short") }

// Verbose reports whether -test.v is set.
func Verbose() bool { return flag(&"v") }

// flagValue returns the value of the flag -test.name=value (the last
// one) and whether it is among the program's arguments.
func flagValue(name ref[string]) (string, bool) {
	val, found := "", false
	prefix := "-test." + *name + "="
	for i := 1; i < len(os.Args); i++ {
		if v, ok := strings.CutPrefix(&os.Args[i], &prefix); ok {
			val, found = v, true
		}
	}
	return val, found
}

// flag reports whether the boolean flag -test.name (or -test.name=true)
// is among the program's arguments.
func flag(name ref[string]) bool {
	on := false
	for i := 1; i < len(os.Args); i++ {
		a := &os.Args[i]
		if *a == "-test."+*name || *a == "-test."+*name+"=true" {
			on = true
		} else if *a == "-test."+*name+"=false" {
			on = false
		}
	}
	return on
}
