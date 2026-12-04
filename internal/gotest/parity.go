package gotest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The go test parity harness (M52 T11, docs/testing.md): go test and
// gbc test run over the same packages, and each test's outcome (PASS,
// FAIL or SKIP: tests, subtests, examples, fuzz targets' seeds) and each
// package's (ok, FAIL, no test files) are compared. Benchmarks are not
// run.

// Parity kinds of a package (PackageParity.Kind).
const (
	ParitySame        = "same"            // same outcomes
	ParityDiffer      = "differ"          // some outcome differs (Diffs)
	ParityNone        = "none"            // no test files, for either
	ParityBuildFailed = "build-failed"    // gbc test could not build the tests (Diags)
	ParitySetupFailed = "setup-failed"    // gbc test rejected the test files (Diags)
	ParityCrash       = "crash"           // the compiler panicked (a bug)
	ParityGoFailed    = "go-build-failed" // go test cannot build the tests: nothing to compare
)

// PackageParity is one package's comparison.
type PackageParity struct {
	Import string
	Kind   string
	Diffs  []string // the outcomes that differ, sorted, in user-facing words
	Diags  string   // gbc test's messages when it could not build or run the tests
}

// ParityOptions configure a parity run.
type ParityOptions struct {
	// Timeout bounds each test binary (go test -timeout and gbc test's
	// run); 0: 10 minutes, as go test.
	Timeout time.Duration
	Short   bool // -short for both
}

// Parity runs go test -json -vet=off over dir/... and gbc test -v over each of
// the same packages, and compares each package's outcomes. The result
// is sorted by import path. An error is a go test run that printed no
// result at all.
func Parity(dir string, opts ParityOptions) ([]PackageParity, error) {
	if opts.Timeout == 0 {
		opts.Timeout = 10 * time.Minute
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	goRes, goPkgs, err := goOutcomes(abs, opts)
	if err != nil {
		return nil, err
	}
	dirs, err := Packages([]string{filepath.Join(abs, "...")})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []PackageParity
	for _, d := range dirs {
		imp := importPath(d)
		seen[imp] = true
		out = append(out, packageParity(d, imp, goRes[imp], goPkgs[imp], opts))
	}
	for imp, st := range goPkgs {
		if !seen[imp] {
			// a package go lists that gbc test does not find
			pp := PackageParity{Import: imp, Kind: ParityDiffer}
			pp.Diffs = append(pp.Diffs, fmt.Sprintf("package: go test %s, gbc test did not find it", st))
			out = append(out, pp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Import < out[j].Import })
	return out, nil
}

// goOutcomes runs go test -json in dir and returns, per package, each
// test's outcome and the package's (ok, FAIL, no test files, build
// failed).
func goOutcomes(dir string, opts ParityOptions) (tests map[string]map[string]string, pkgs map[string]string, err error) {
	// without vet: gbc test does not vet, and a vet finding would make
	// the package a build failure
	args := []string{"test", "-json", "-count=1", "-vet=off", "-timeout", opts.Timeout.String()}
	if opts.Short {
		args = append(args, "-short")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*opts.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", append(args, "./...")...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	tests, pkgs = map[string]map[string]string{}, map[string]string{}
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var ev struct{ Action, Package, Test, FailedBuild string }
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Package == "" {
			continue
		}
		var res string
		switch ev.Action {
		case "pass":
			res = "PASS"
		case "fail":
			res = "FAIL"
		case "skip":
			res = "SKIP"
		default:
			continue
		}
		if ev.Test == "" {
			switch {
			case ev.FailedBuild != "":
				pkgs[ev.Package] = "build failed"
			case res == "PASS":
				pkgs[ev.Package] = "ok"
			case res == "SKIP":
				pkgs[ev.Package] = "no test files"
			default:
				pkgs[ev.Package] = "FAIL"
			}
			continue
		}
		if tests[ev.Package] == nil {
			tests[ev.Package] = map[string]string{}
		}
		tests[ev.Package][ev.Test] = res
	}
	if len(pkgs) == 0 && runErr != nil {
		return nil, nil, fmt.Errorf("go test in %s: %v\n%s", dir, runErr, stderr.Bytes())
	}
	return tests, pkgs, nil
}

var (
	gbcResultRe  = regexp.MustCompile(`^\s*--- (PASS|FAIL|SKIP): (\S+) \(`)
	gbcPackageRe = regexp.MustCompile(`^(ok  |FAIL|\?   )\t\S+(\t| \[(build|setup) failed\])`)
)

// gbcOutcomes runs gbc test -v on the package in dir and returns each
// test's outcome, the package's, and the messages gbc test printed on
// stderr. A compiler panic is the package outcome "crash".
func gbcOutcomes(dir string, opts ParityOptions) (tests map[string]string, pkg, diags string) {
	var stdout, stderr bytes.Buffer
	func() {
		defer func() {
			if e := recover(); e != nil {
				pkg = "crash"
				fmt.Fprintf(&stderr, "panic: %v\n", e)
			}
		}()
		Test([]string{dir}, Options{Verbose: true, Short: opts.Short, Cache: "off", Timeout: opts.Timeout, Stdout: &stdout, Stderr: &stderr})
	}()
	tests = map[string]string{}
	for _, l := range strings.Split(stdout.String(), "\n") {
		if m := gbcResultRe.FindStringSubmatch(l); m != nil {
			tests[m[2]] = m[1]
			continue
		}
		if pkg != "" {
			continue
		}
		if m := gbcPackageRe.FindStringSubmatch(l); m != nil {
			switch {
			case m[3] != "":
				pkg = m[3] + " failed"
			case m[1] == "ok  ":
				pkg = "ok"
			case m[1] == "FAIL":
				pkg = "FAIL"
			default:
				pkg = "no test files"
			}
		}
	}
	if pkg == "" {
		pkg = "FAIL"
	}
	return tests, pkg, stderr.String()
}

func packageParity(dir, imp string, goTests map[string]string, goPkg string, opts ParityOptions) PackageParity {
	pp := PackageParity{Import: imp}
	tests, pkg, diags := gbcOutcomes(dir, opts)
	switch {
	case pkg == "crash":
		pp.Kind, pp.Diags = ParityCrash, diags
		return pp
	case goPkg == "build failed":
		// no outcomes to compare with; gbc test must fail too
		pp.Kind, pp.Diags = ParityGoFailed, diags
		if pkg != "build failed" && pkg != "setup failed" {
			pp.Diffs = []string{"package: go test build failed, gbc test " + pkg}
		}
		return pp
	case pkg == "build failed":
		pp.Kind, pp.Diags = ParityBuildFailed, diags
	case pkg == "setup failed":
		pp.Kind, pp.Diags = ParitySetupFailed, diags
	}
	pp.Diffs = CompareOutcomes(goTests, goPkg, tests, pkg)
	switch {
	case pp.Kind != "":
	case goPkg == "no test files" && pkg == "no test files":
		pp.Kind = ParityNone
	case len(pp.Diffs) > 0:
		pp.Kind = ParityDiffer
	default:
		pp.Kind = ParitySame
	}
	return pp
}

// CompareOutcomes lists the differences between go test's outcomes
// (per test, and the package's) and gbc test's, sorted by test name;
// the package's outcome comes first.
func CompareOutcomes(goTests map[string]string, goPkg string, gbcTests map[string]string, gbcPkg string) []string {
	var diffs []string
	if goPkg == "" {
		goPkg = "printed nothing"
	}
	if goPkg != gbcPkg {
		diffs = append(diffs, fmt.Sprintf("package: go test %s, gbc test %s", goPkg, gbcPkg))
	}
	var names []string
	for n := range goTests {
		names = append(names, n)
	}
	for n := range gbcTests {
		if _, ok := goTests[n]; !ok {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		g, b := goTests[n], gbcTests[n]
		if g == b {
			continue
		}
		if g == "" {
			g = "did not run it"
		}
		if b == "" {
			b = "did not run it"
		}
		diffs = append(diffs, fmt.Sprintf("%s: go test %s, gbc test %s", n, g, b))
	}
	return diffs
}
