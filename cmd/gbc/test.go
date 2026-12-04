package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"

	"gbc/internal/driver"
	"gbc/internal/gosrc"
	"gbc/internal/gotest"
	"gbc/internal/translate"
)

// testCmd is gbc test (M52 T4): build each package's tests with a
// generated runner, run them, and report as go test does.
func testCmd(args []string) {
	fs := flag.NewFlagSet("test", flag.ExitOnError)
	verbose := fs.Bool("v", false, "verbose: print each test's output and result")
	run := fs.String("run", "", "run only the tests whose names match this regular expression")
	short := fs.Bool("short", false, "tell long-running tests to shorten their run time (testing.Short)")
	bench := fs.String("bench", "", "run the benchmarks whose names match this regular expression")
	benchtime := fs.String("benchtime", "", "run each benchmark for this long (1s) or this many times (100x)")
	benchmem := fs.Bool("benchmem", false, "print memory allocations for benchmarks")
	fuzz := fs.String("fuzz", "", "not supported: gbc test runs fuzz targets over their seed corpus only")
	leakcheck := fs.Bool("leakcheck", false, "fail a test that leaves allocations behind (each top-level test, after its cleanups)")
	parallel := fs.Int("parallel", 0, "run at most this many parallel tests (t.Parallel) at once (default GOMAXPROCS)")
	cc := fs.String("cc", "", "C compiler")
	opt := fs.String("O", "-O1", "C optimization flag")
	san := fs.Bool("sanitize", false, "enable ASan/UBSan")
	tsan := fs.Bool("tsan", false, "enable ThreadSanitizer")
	clone := fs.Bool("clone", false, "as gbc translate -clone")
	rcShare := fs.Bool("rc", false, "as gbc translate -rc")
	trace := fs.Bool("x", false, "print C compiler commands and cache hits")
	fs.Usage = usage
	_ = fs.Parse(args)
	if *fuzz != "" {
		// no fuzzing engine (0040 "Fuzz targets as seed tests")
		fmt.Fprintln(os.Stderr, "gbc test: -fuzz is not supported: fuzz targets run over their seed corpus only (f.Add and testdata/fuzz), as go test without -fuzz")
		os.Exit(2)
	}
	opts := gotest.Options{Verbose: *verbose, Short: *short, LeakCheck: *leakcheck, Parallel: *parallel, Stdout: os.Stdout, Stderr: os.Stderr}
	if *run != "" {
		if strings.Contains(*run, "/") {
			// subtest patterns need regular expressions at run time; the
			// GBC standard library has no regexp package yet
			fmt.Fprintln(os.Stderr, "gbc test: -run patterns for subtests (with /) are not supported yet")
			os.Exit(2)
		}
		re, err := regexp.Compile(*run)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gbc test: invalid -run: %v\n", err)
			os.Exit(2)
		}
		opts.Run = re
	}
	if *bench != "" {
		if strings.Contains(*bench, "/") {
			fmt.Fprintln(os.Stderr, "gbc test: -bench patterns for sub-benchmarks (with /) are not supported yet")
			os.Exit(2)
		}
		re, err := regexp.Compile(*bench)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gbc test: invalid -bench: %v\n", err)
			os.Exit(2)
		}
		opts.Bench, opts.BenchTime, opts.Benchmem = re, *benchtime, *benchmem
	}
	if !strings.HasPrefix(*opt, "-") {
		*opt = "-O" + *opt
	}
	opts.Compile = gosrc.Options{Translate: translate.Options{Clone: *clone, RC: *rcShare}}
	opts.Build = driver.BuildOptions{CC: *cc, Opt: *opt, Sanitize: *san, TSan: *tsan, Debug: true}
	if *trace {
		opts.Compile.Trace = os.Stderr
		opts.Build.Trace = os.Stderr
	}
	opts.Stream = fs.NArg() == 0
	dirs, err := gotest.Packages(fs.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !gotest.Test(dirs, opts) {
		os.Exit(1)
	}
}
