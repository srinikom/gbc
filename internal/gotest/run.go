package gotest

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gbc/internal/driver"
	"gbc/internal/gomod"
	"gbc/internal/gosrc"
)

// Options are gbc test's flags.
type Options struct {
	Verbose bool           // -v: -test.v, and the binary's output always
	Short   bool           // -short
	Run     *regexp.Regexp // -run: the tests to run (top-level names)
	// -bench: the benchmarks to run (nil: none), its pattern passed to
	// the binary; -benchtime and -benchmem
	Bench     *regexp.Regexp
	BenchTime string
	Benchmem  bool
	// LeakCheck: -leakcheck, a test that leaves allocations behind fails
	LeakCheck bool
	// Parallel: -parallel n, the number of parallel tests run at once
	// (0: the binary's default, GOMAXPROCS)
	Parallel int
	// Stream: no package was named (the current directory), so the
	// binary's output is copied as it runs, as go test does then and
	// with -bench
	Stream bool
	// Timeout: the test binary is killed after this long (0: never);
	// the parity harness's bound (gbc test has no -timeout flag yet)
	Timeout time.Duration
	Cache   string        // as gosrc.Options.Cache
	Compile gosrc.Options // translation flags (-clone, -rc, ...)
	Build   driver.BuildOptions
	Stdout  io.Writer
	Stderr  io.Writer
}

// noTestsToRun is the testing package's warning when no test matched.
var noTestsToRun = []byte("\ntesting: warning: no tests to run\n")

// Test builds and runs the tests of the packages in dirs, reporting each
// as go test does ("ok", "FAIL", "?  ... [no test files]"), and reports
// whether all passed.
func Test(dirs []string, opts Options) bool {
	ok := true
	for _, d := range dirs {
		if !testPackage(d, opts) {
			ok = false
		}
	}
	if !ok {
		fmt.Fprintln(opts.Stdout, "FAIL") // as go test, after the packages
	}
	return ok
}

func testPackage(dir string, opts Options) bool {
	p, err := Discover(dir)
	if err != nil {
		fmt.Fprintln(opts.Stderr, err)
		fmt.Fprintf(opts.Stdout, "FAIL\t%s [setup failed]\n", dir)
		return false
	}
	if !p.HasTests() {
		fmt.Fprintf(opts.Stdout, "?   \t%s\t[no test files]\n", importPath(dir))
		return true
	}
	l, err := Prepare(p, opts.Cache, opts.Run, opts.Bench)
	if err != nil {
		fmt.Fprintln(opts.Stderr, err)
		fmt.Fprintf(opts.Stdout, "FAIL\t%s [setup failed]\n", dir)
		return false
	}
	defer l.Remove()
	gomod.WithTests(l.Root) // the tests' imports may be required only by them
	co := opts.Compile
	co.Lang, co.Cache = "go", opts.Cache
	res := gosrc.Compile([]string{l.Main}, co)
	if !res.OK() {
		fmt.Fprintf(opts.Stderr, "# %s\n%s\n", l.Import, l.unmirror(res.Diags.String()))
		fmt.Fprintf(opts.Stdout, "FAIL\t%s [build failed]\n", l.Import)
		return false
	}
	exe := filepath.Join(l.Main, "test.bin")
	if err := driver.BuildBinary(res.Out, exe, opts.Build); err != nil {
		fmt.Fprintf(opts.Stderr, "# %s\n%s\n", l.Import, l.unmirror(err.Error()))
		fmt.Fprintf(opts.Stdout, "FAIL\t%s [build failed]\n", l.Import)
		return false
	}
	var args []string
	if opts.Verbose {
		args = append(args, "-test.v")
	}
	if opts.Short {
		args = append(args, "-test.short")
	}
	if opts.LeakCheck {
		args = append(args, "-test.leakcheck")
	}
	if opts.Parallel != 0 {
		args = append(args, fmt.Sprintf("-test.parallel=%d", opts.Parallel))
	}
	if opts.Bench != nil {
		args = append(args, "-test.bench="+opts.Bench.String())
		if opts.BenchTime != "" {
			args = append(args, "-test.benchtime="+opts.BenchTime)
		}
		if opts.Benchmem {
			args = append(args, "-test.benchmem")
		}
	}
	ctx := context.Background()
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir // go test runs the binary in the package's directory
	// as go test: streamed output is not kept; with -v it is copied and
	// kept; otherwise kept and printed on failure
	var out bytes.Buffer
	switch {
	case opts.Stream || opts.Bench != nil:
		cmd.Stdout, cmd.Stderr = opts.Stdout, opts.Stderr
	case opts.Verbose:
		cmd.Stdout, cmd.Stderr = io.MultiWriter(opts.Stdout, &out), io.MultiWriter(opts.Stderr, &out)
	default:
		cmd.Stdout, cmd.Stderr = &out, &out
	}
	start := time.Now()
	err = cmd.Run()
	took := time.Since(start).Seconds()
	if err != nil {
		if !opts.Verbose {
			opts.Stdout.Write(out.Bytes())
		}
		if _, exit := err.(*exec.ExitError); !exit || out.Len() == 0 {
			// no output kept: the exit status says why it failed
			fmt.Fprintln(opts.Stdout, err)
		}
		fmt.Fprintf(opts.Stdout, "FAIL\t%s\t%.3fs\n", l.Import, took)
		return false
	}
	// as go test: a run that matched no test says so
	note := ""
	if o := out.Bytes(); bytes.HasPrefix(o, noTestsToRun[1:]) || bytes.Contains(o, noTestsToRun) {
		note = " [no tests to run]"
	}
	fmt.Fprintf(opts.Stdout, "ok  \t%s\t%.3fs%s\n", l.Import, took, note)
	return true
}

// unmirror replaces the mirror's paths in compiler messages with the
// module's.
func (l *Layout) unmirror(s string) string {
	s = strings.ReplaceAll(s, string(filepath.Separator)+xtestDir+string(filepath.Separator), string(filepath.Separator))
	return strings.ReplaceAll(s, l.Root, l.ModRoot)
}

// importPath is dir's import path, or dir outside a module.
func importPath(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	root, path, err := findModule(abs)
	if err != nil || root == "" {
		return dir
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == "." {
		return path
	}
	return path + "/" + filepath.ToSlash(rel)
}

// Packages expands gbc test's arguments: directories, and dir/... for
// every directory below dir with Go files (testdata, vendor and
// directories starting with _ or . are skipped, as go does).
func Packages(args []string) ([]string, error) {
	if len(args) == 0 {
		args = []string{"."}
	}
	var dirs []string
	for _, a := range args {
		base, ok := strings.CutSuffix(a, "/...")
		if !ok && a == "..." {
			base, ok = ".", true
		}
		if !ok {
			dirs = append(dirs, a)
			continue
		}
		err := filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				return nil
			}
			n := d.Name()
			if path != base && (n == "testdata" || n == "vendor" || strings.HasPrefix(n, "_") || strings.HasPrefix(n, ".")) {
				return filepath.SkipDir
			}
			if path != base {
				if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
					return filepath.SkipDir // another module
				}
			}
			if ms, _ := filepath.Glob(filepath.Join(path, "*.go")); len(ms) > 0 {
				dirs = append(dirs, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return dirs, nil
}
