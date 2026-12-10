package gotest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"gbc/internal/driver"
)

func names(fs []Func) []string {
	var out []string
	for _, f := range fs {
		n := f.Name
		if f.External {
			n += " (external)"
		}
		out = append(out, n)
	}
	return out
}

// TestGbcTestDiscovery (M52 T4): the tests, benchmarks, fuzz targets,
// examples and TestMain go test finds in testdata/gotest/discover, in its
// order (internal files first); a test with the wrong signature is
// rejected with go test's message.
func TestGbcTestDiscovery(t *testing.T) {
	p, err := Discover("../../testdata/gotest/discover")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what      string
		got, want []string
	}{
		{"tests", names(p.Tests), []string{"TestDouble", "Test", "Test_lower", "TestÜber", "TestExternal (external)"}},
		{"benchmarks", names(p.Benchmarks), []string{"BenchmarkDouble"}},
		{"fuzz targets", names(p.Fuzz), []string{"FuzzDouble"}},
		{"examples", names(p.Examples), []string{"ExampleDouble", "Example (external)"}},
		{"gbc build's tests", names(p.GBCTests), names(p.Tests)},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s: %q, want %q", c.what, c.got, c.want)
		}
	}
	if p.TestMain == nil || p.TestMain.External || filepath.Base(p.TestMain.Pos.Filename) != "main_test.go" {
		t.Errorf("TestMain: %+v", p.TestMain)
	}
	if p.Name != "lib" || len(p.Internal) != 2 || len(p.External) != 1 {
		t.Errorf("package %s, internal %q, external %q", p.Name, p.Internal, p.External)
	}
	if _, err := Discover("../../testdata/gotest/discover/badsig"); err == nil || !strings.Contains(err.Error(), "bad_test.go:3:6: wrong signature for TestBad, must be: func TestBad(t *testing.T)") {
		t.Errorf("badsig: %v", err)
	}
	// go test's naming rule (vet rejects Testx in a test file)
	for name, want := range map[string]bool{"Test": true, "TestX": true, "Test_x": true, "Test1": true, "TestÜber": true, "Testx": false, "Testüber": false, "Tes": false, "Example_suffix": true} {
		prefix := "Test"
		if strings.HasPrefix(name, "Example") {
			prefix = "Example"
		}
		if got := isTestName(name, prefix); got != want {
			t.Errorf("isTestName(%q) = %v", name, got)
		}
	}
}

var timesRe = regexp.MustCompile(`\(\d+\.\d+s\)|\t\d+\.\d+s\n`)

func normTimes(b []byte) string {
	return timesRe.ReplaceAllStringFunc(string(b), func(s string) string {
		if strings.HasPrefix(s, "(") {
			return "(T)"
		}
		return "\tT\n"
	})
}

// goTestCase is a gbc test invocation and the go test flags it mirrors.
type goTestCase struct {
	args []string
	opts Options
	norm func(string) string // also applied to both outputs (nil: none)
}

// compareGoTest runs gbc test on dir/... with each case's options and
// go test -count=1 with its flags, and requires the same output (times
// aside) and the same success.
func compareGoTest(t *testing.T, dir string, cases []goTestCase) {
	t.Helper()
	dir, _ = filepath.Abs(dir)
	for _, c := range cases {
		dirs, err := Packages([]string{filepath.Join(dir, "...")})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		opts := c.opts
		opts.Stdout, opts.Stderr, opts.Cache = &out, &out, "off"
		opts.Build = driver.BuildOptions{Opt: "-O1", LeakCheck: true}
		switch os.Getenv("GBC_SANITIZE") { // make sanitize, make tsan
		case "1":
			opts.Build.Sanitize = true
		case "thread":
			opts.Build.TSan = true
		}
		gotOK := Test(dirs, opts)
		cmd := exec.Command("go", append(append([]string{"test", "-count=1"}, c.args...), "./...")...)
		cmd.Dir = dir
		want, err := cmd.CombinedOutput()
		wantOK := err == nil
		got, exp := normTimes(out.Bytes()), normTimes(want)
		if c.norm != nil {
			got, exp = c.norm(got), c.norm(exp)
		}
		if gotOK != wantOK || got != exp {
			t.Errorf("%q: gbc test (ok %v) printed\n%s\ngo test (ok %v) printed\n%s", c.args, gotOK, out.Bytes(), wantOK, want)
		}
	}
}

// TestGbcTest (M52 T4): gbc test on testdata/gotest/module prints what
// go test prints (times aside) and fails as it does: a library package
// with internal and external tests, export_test.go, TestMain and a
// failing test; a package main with tests; a package without tests.
// With -v, -short and -run too.
func TestGbcTest(t *testing.T) {
	compareGoTest(t, "../../testdata/gotest/module", []goTestCase{
		{nil, Options{}, nil},
		{[]string{"-v", "-short"}, Options{Verbose: true, Short: true}, nil},
		{[]string{"-run", "Area|Scale"}, Options{Run: regexp.MustCompile("Area|Scale")}, nil},
	})
}

// TestGbcTestExamples (M52 T5): examples in testdata/gotest/examples
// pass and fail as under go test: "// Output:" (spaces around the
// output trimmed), "// Unordered output:", an empty output comment, no
// output comment (compiled, not run), wrong output, and an example of
// the external test package; with -v and -run.
func TestGbcTestExamples(t *testing.T) {
	compareGoTest(t, "../../testdata/gotest/examples", []goTestCase{
		{nil, Options{}, nil},
		{[]string{"-v"}, Options{Verbose: true}, nil},
		{[]string{"-run", "Hello"}, Options{Run: regexp.MustCompile("Hello")}, nil},
	})
}

// TestGbcTestFuzz (M52 T8): fuzz targets in testdata/gotest/fuzz run
// over their seed corpus as under go test without -fuzz: f.Add seeds of
// every type GBC fuzzes and testdata/fuzz corpus files (named
// FuzzX/seed#N and FuzzX/<file>), seeds failing with t.Errorf and
// t.Fatalf, a skipped seed, a failing corpus file, a malformed one, seeds
// of the wrong types or number (go test's messages), a target failing
// before f.Fuzz, a target without seeds, subtests in a seed; plain, -v
// and -run. go test runs with -vet=off: vet rejects the mismatched
// f.Add calls at build time, and gbc test does not vet.
func TestGbcTestFuzz(t *testing.T) {
	compareGoTest(t, "../../testdata/gotest/fuzz", []goTestCase{
		{[]string{"-vet=off"}, Options{}, nil},
		{[]string{"-vet=off", "-v"}, Options{Verbose: true}, nil},
		{[]string{"-vet=off", "-v", "-run", "Divide|Types"}, Options{Verbose: true, Run: regexp.MustCompile("Divide|Types")}, nil},
	})
}

// TestGbcTestReportArgs (M52 T13): slices, maps, arrays and structs
// passed to Log, Logf, Error, Errorf, Skip and Fatalf print as go test
// prints them and stay usable after the call (testdata/gotest/reportargs).
func TestGbcTestReportArgs(t *testing.T) {
	compareGoTest(t, "../../testdata/gotest/reportargs", []goTestCase{
		{nil, Options{}, nil},
		{[]string{"-v"}, Options{Verbose: true}, nil},
	})
}

// TestGbcTestParallel (M52 T6): parallel tests in
// testdata/gotest/parallel run as under go test: top-level parallel
// tests after the sequential ones, table-driven parallel subtests (the
// range variable, tc := tc, a three-clause loop variable), a failing
// parallel subtest (Errorf, Fatalf, logs) beside a sequential one,
// Fatal before Parallel, a parent's cleanups after its parallel
// subtests, Run inside a parallel subtest, t.Parallel twice and after
// t.Setenv (Go's panics), -parallel 1 (no two subtests at once), and
// a gbc-tagged test calling T.RunOwned (owned_gbc_test.go).
// Plain, and -v over the tests whose output go test prints in one
// order (one parallel test at a time); -parallel 1. Under
// GBC_SANITIZE=thread (make tsan) the binaries are built with
// ThreadSanitizer.
func TestGbcTestParallel(t *testing.T) {
	t.Setenv("GBC_TEST_PARALLEL1", "1") // TestLimit runs only with -parallel 1
	re := regexp.MustCompile
	verbose := "SeqFirst|TopParallel|FailParallel|FatalBefore|CleanupOrder|Nested|Panics|Owned|SeqLast"
	compareGoTest(t, "../../testdata/gotest/parallel", []goTestCase{
		{[]string{"-parallel", "1"}, Options{Parallel: 1}, nil},
		{[]string{"-v", "-run", verbose}, Options{Verbose: true, Run: re(verbose)}, nil},
		{[]string{"-parallel", "1", "-run", "Limit|Table"}, Options{Parallel: 1, Run: re("Limit|Table")}, nil},
	})
	t.Setenv("GBC_TEST_PARALLEL1", "")
	compareGoTest(t, "../../testdata/gotest/parallel", []goTestCase{
		{nil, Options{}, nil},
	})
}

// TestGbcTestUnnamedParam: a method with an unnamed []byte parameter
// and two results (testdata/gotest/unnamed, from
// golang.org/x/mod/sumdb/note's tests) compiles and tests as under go
// test; the translator's io.Reader/io.Writer check crashed on it.
func TestGbcTestUnnamedParam(t *testing.T) {
	compareGoTest(t, "../../testdata/gotest/unnamed", []goTestCase{
		{[]string{"-v"}, Options{Verbose: true}, nil},
	})
}

// noTestsTime normalizes the time before go test's "[no tests to run]".
var noTestsTime = regexp.MustCompile(`\t\d+\.\d+s \[no tests to run\]`)

// TestGbcTestPackageShapes: gbc test prints what go test prints for a
// directory of test files only (testdata/gotest/testonly) and for a
// package main declaring os, which the runner imports
// (testdata/gotest/mainos), and notes "[no tests to run]" as go test
// does.
func TestGbcTestPackageShapes(t *testing.T) {
	norm := func(s string) string { return noTestsTime.ReplaceAllString(s, "\tT [no tests to run]") }
	compareGoTest(t, "../../testdata/gotest/testonly", []goTestCase{
		{[]string{"-v"}, Options{Verbose: true}, nil},
	})
	compareGoTest(t, "../../testdata/gotest/mainos", []goTestCase{
		{[]string{"-v"}, Options{Verbose: true}, nil},
		{[]string{"-run", "XXX"}, Options{Run: regexp.MustCompile("XXX")}, norm},
	})
}

// TestGbcTestTestDeps (maintenance, 2026-12-04): a module required only
// by the tests (testdata/gotest/testdep, example.com/check through a
// local replace) resolves under gbc test as under go test; the graph of
// other builds is unchanged (gomod.WithTests).
func TestGbcTestTestDeps(t *testing.T) {
	compareGoTest(t, "../../testdata/gotest/testdep", []goTestCase{
		{[]string{"-v"}, Options{Verbose: true}, nil},
	})
}

// benchMeasures matches a benchmark result's measurements; benchCount
// its iteration count (the field after the name).
var (
	benchMeasures = regexp.MustCompile(`\s+[0-9.]+ (ns/op|MB/s|B/op|allocs/op)`)
	benchCount    = regexp.MustCompile(`(?m)^(Benchmark\S*\s*\t)\s*[0-9]+`)
)

// normMeasures replaces the measurements of benchmark results: times
// vary, and GBC counts its own allocations (-benchmem).
func normMeasures(s string) string { return benchMeasures.ReplaceAllString(s, " X $1") }

// TestGbcTestBench (M52 T7): benchmarks in testdata/gotest/bench print
// what go test -bench prints, measurements aside: the goos/goarch/pkg/
// cpu labels, names padded with the -procs suffix, b.N and b.Loop
// benchmarks, ReportAllocs and -benchmem, SetBytes (MB/s), sub-benchmarks
// (renamed as Go does), logs (--- BENCH, or as written with -v),
// a skipped and a failing benchmark; the iteration count too with
// -benchtime=100x, and Go's ramp-up with a time.
func TestGbcTestBench(t *testing.T) {
	re := regexp.MustCompile
	compareGoTest(t, "../../testdata/gotest/bench", []goTestCase{
		{[]string{"-bench", ".", "-benchtime", "100x"}, Options{Bench: re("."), BenchTime: "100x"}, normMeasures},
		{[]string{"-v", "-bench", "Fib|Sizes|Logs|Skip", "-benchtime", "100x", "-benchmem", "-run", "XXX"},
			Options{Verbose: true, Bench: re("Fib|Sizes|Logs|Skip"), BenchTime: "100x", Benchmem: true, Run: re("XXX")}, normMeasures},
		{[]string{"-bench", "Fib$|Words", "-benchtime", "20ms", "-run", "XXX"},
			Options{Bench: re("Fib$|Words"), BenchTime: "20ms", Run: re("XXX")},
			func(s string) string { return benchCount.ReplaceAllString(normMeasures(s), "${1}N") }},
	})
}

// TestGbcTestLeakCheck (M52 T10): with -leakcheck a test that leaves
// allocations behind fails (testdata/gotest/leak: an rc cycle in a gbc
// twin); allocations the testing package keeps for the report, subtests,
// TempDir, Setenv, cleanups, FailNow and SkipNow are not leaks. Without
// the flag the test passes.
func TestGbcTestLeakCheck(t *testing.T) {
	dir, _ := filepath.Abs("../../testdata/gotest/leak")
	run := func(opts Options) (string, bool) {
		var out bytes.Buffer
		opts.Stdout, opts.Stderr, opts.Cache = &out, &out, "off"
		// the program-wide leak check would report the cycle at exit
		opts.Build = driver.BuildOptions{Opt: "-O1"}
		if os.Getenv("GBC_SANITIZE") == "1" {
			opts.Build.Sanitize = true
		}
		ok := Test([]string{dir}, opts)
		return normTimes(out.Bytes()), ok
	}
	fatal := "--- FAIL: TestFatal (T)\n    words_test.go:37: stopped with 2 words\n"
	leak := "--- FAIL: TestCycle (T)\n    leak check: 2 allocations not freed by the test\n"
	tail := "FAIL\nFAIL\texample.com/leak\tT\nFAIL\n"
	for _, c := range []struct {
		opts Options
		want string
	}{
		{Options{}, fatal + tail},
		{Options{LeakCheck: true}, leak + fatal + tail},
		{Options{LeakCheck: true, Verbose: true}, "=== RUN   TestCycle\n    cycle_gbc_test.go:16: b a\n" + leak +
			"=== RUN   TestClean\n    words_test.go:17: upper: 2 X\n--- PASS: TestClean (T)\n" +
			"=== RUN   TestSub\n=== RUN   TestSub/one_two\n    words_test.go:29: 2 words\n=== RUN   TestSub/three\n    words_test.go:29: 1 words\n" +
			"--- PASS: TestSub (T)\n    --- PASS: TestSub/one_two (T)\n    --- PASS: TestSub/three (T)\n" +
			"=== RUN   TestFatal\n    words_test.go:37: stopped with 2 words\n--- FAIL: TestFatal (T)\n" +
			"=== RUN   TestSkip\n    words_test.go:44: skipped after allocating\n--- SKIP: TestSkip (T)\n" + tail},
	} {
		got, ok := run(c.opts)
		if ok || got != c.want {
			t.Errorf("leakcheck %v, verbose %v: ok %v, printed\n%s\nwant\n%s", c.opts.LeakCheck, c.opts.Verbose, ok, got, c.want)
		}
	}
}

// TestRunnerTestMainUse (maintenance fix of 2026-12-10): the runner's Go
// twin gives the translator TestMain's use through a function with an
// m *testing.M parameter. It once passed a local declared without a
// value (var m *testing.M), a nil library pointer that the translator
// rejects ("m may be nil here"), which broke every package with a
// TestMain (TestGbcTest).
func TestRunnerTestMainUse(t *testing.T) {
	l := &Layout{Import: "example.com/m/p"}
	goSrc, _ := l.runner(&Package{Name: "p", TestMain: &Func{Name: "TestMain"}})
	src := string(goSrc)
	if !strings.Contains(src, "func gbcTestMain(m *testing.M) { p.TestMain(m) }") {
		t.Errorf("the Go twin does not call TestMain with a parameter:\n%s", src)
	}
	if strings.Contains(src, "var m ") {
		t.Errorf("the Go twin declares m without a value:\n%s", src)
	}
}

// TestGbcTestCryptotest (M76 T7): testing/cryptotest.SetGlobalRandom in
// testdata/gotest/cryptotest makes ed25519.GenerateKey, ecdh's
// GenerateKey (X25519, P-256), mlkem.GenerateKey768, crypto/rand.Read
// and crypto/rand.Reader deterministic within a test, with Go's bytes
// (-v prints them); a reset, a second seed, a subtest's source ending
// with it, and Go's panics with Parallel.
func TestGbcTestCryptotest(t *testing.T) {
	compareGoTest(t, "../../testdata/gotest/cryptotest", []goTestCase{
		{nil, Options{}, nil},
		{[]string{"-v"}, Options{Verbose: true}, nil},
	})
}
