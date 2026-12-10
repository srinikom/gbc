// Package driver wires the compiler phases together:
//
//	parse (frontend) -> check (types) -> lower (ir) -> borrow check (borrow)
//	-> C generation (codegen) -> system C compiler.
//
// Each phase runs only if the previous ones produced no diagnostics. Compiler
// crashes are converted into "internal" diagnostics.
package driver

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"gbc/internal/borrow"
	"gbc/internal/codegen"
	"gbc/internal/diag"
	"gbc/internal/frontend"
	"gbc/internal/ir"
	"gbc/internal/types"
	gbcrt "gbc/runtime"
	"gbc/stdlib"
	"strconv"
	"sync"
)

// needsPrelude reports whether a program uses errors.New, fmt.Errorf,
// fmt.Fprint*, recover or fmt functions as values (0032), which are
// implemented in the GBC source prelude.
func needsPrelude(files []*ast.File) bool {
	found := false
	for _, f := range files {
		for _, imp := range f.Imports {
			if imp.Path.Value == `"errors"` {
				return true
			}
		}
		called := map[ast.Expr]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				called[c.Fun] = true
			}
			if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Errorf" || strings.HasPrefix(sel.Sel.Name, "Fprint")) {
				found = true
			}
			if usesSyncMap(n) {
				found = true // sync.Map is the prelude's (0072 decision 5)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok && !called[sel] {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "fmt" {
					found = true // a fmt function value (0032)
				}
			}
			if id, ok := n.(*ast.Ident); ok && id.Name == "recover" {
				found = true
			}
			return !found
		})
	}
	return found
}

// usesSyncMap reports n is the selector sync.Map.
func usesSyncMap(n ast.Node) bool {
	sel, ok := n.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Map" {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == "sync"
}

// needsSyncMap reports whether a file names sync.Map: the prelude's
// sync.Map file is then compiled in too.
func needsSyncMap(files []*ast.File) bool {
	found := false
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			found = found || usesSyncMap(n)
			return !found
		})
	}
	return found
}

// Result is the outcome of compiling a package to C.
type Result struct {
	Fset   *token.FileSet
	Diags  *diag.List
	Prog   *ir.Program
	C      string          // the program as one C file (gbc emit-c)
	Out    *codegen.Output // its translation units (gbc build)
	Timing map[string]time.Duration

	lines   func(token.Position) (string, int) // CompileOptions.Lines
	goInput bool                               // CompileOptions.GoInput
	modinfo string                             // the build information, for programs importing runtime/debug
	tzdata  bool                               // the program imports time/tzdata
}

func (r *Result) OK() bool { return !r.Diags.HasErrors() }

// CompileSource compiles a single in-memory file (package main; only
// compiler-provided packages can be imported).
func CompileSource(name string, src []byte) *Result {
	fset := token.NewFileSet()
	diags := diag.NewList(fset)
	r := &Result{Fset: fset, Diags: diags, Timing: map[string]time.Duration{}}
	start := time.Now()
	f := frontend.ParseSource(fset, name, src, diags)
	if f == nil {
		r.Timing["parse"] = time.Since(start)
		return r
	}
	l := newLoader(fset, diags)
	pkgs := l.LoadFiles([]*ast.File{f})
	r.Timing["parse"] = time.Since(start)
	return compilePackages(r, pkgs, l.Missing)
}

// CompilePaths compiles a main package (a directory or files of one
// directory) and the packages it imports (docs/design/0013-packages.md).
func CompilePaths(paths []string) *Result { return CompilePathsOverlay(paths, nil) }

// CompilePathsOverlay is CompilePaths reading source files through an
// overlay (Go-source mode, docs/design/0040-go-source-mode.md: the
// lowered GBC text of Go files).
func CompilePathsOverlay(paths []string, ov frontend.Overlay) *Result {
	return Compile(paths, CompileOptions{Overlay: ov})
}

// CompileOptions are the inputs of a compilation besides its paths.
type CompileOptions struct {
	// Overlay replaces source files (see CompilePathsOverlay).
	Overlay frontend.Overlay
	// Lines maps a source position to the file and line the generated C
	// attributes it to with #line directives (Go input: the Go file and
	// line, docs/design/0040-go-source-mode.md, M47 T8); nil: the GBC
	// file and line (sourceLines).
	Lines func(token.Position) (file string, line int)
	// GoInput: the program was translated from Go input; type names
	// print in Go's spelling (ir.Program.GoNames).
	GoInput bool
}

// Compile is CompilePaths with options.
func Compile(paths []string, o CompileOptions) *Result {
	fset := token.NewFileSet()
	diags := diag.NewList(fset)
	r := &Result{Fset: fset, Diags: diags, Timing: map[string]time.Duration{}, lines: o.Lines, goInput: o.GoInput}
	start := time.Now()
	l := newLoader(fset, diags)
	l.Overlay = o.Overlay
	pkgs := l.LoadProgram(paths)
	r.Timing["parse"] = time.Since(start)
	if diags.HasErrors() {
		return r
	}
	for _, p := range pkgs {
		if p.Path == "runtime/debug" && p.Std {
			r.modinfo = l.ModInfo() // debug.ReadBuildInfo (docs/design/0068 decision 5)
		}
		if p.Path == "time/tzdata" && p.Std {
			r.tzdata = true
		}
	}
	return compilePackages(r, pkgs, l.Missing)
}

// CheckPaths type-checks and borrow-checks a package (a directory or
// files of one directory) and the packages it imports, like CompilePaths,
// but the package may also be a library: then it needs no func main and
// no code is generated (gbc check, docs/design/0031-translate-modules.md
// decision 3).
func CheckPaths(paths []string) *Result { return CheckPathsOverlay(paths, nil) }

// CheckPathsOverlay is CheckPaths reading source files through an
// overlay (see CompilePathsOverlay).
func CheckPathsOverlay(paths []string, ov frontend.Overlay) *Result {
	fset := token.NewFileSet()
	diags := diag.NewList(fset)
	r := &Result{Fset: fset, Diags: diags, Timing: map[string]time.Duration{}}
	start := time.Now()
	l := newLoader(fset, diags)
	l.Overlay = ov
	l.Library = true
	pkgs := l.LoadProgram(paths)
	r.Timing["parse"] = time.Since(start)
	if diags.HasErrors() {
		return r
	}
	if !pkgs[len(pkgs)-1].Main {
		return checkPackages(r, pkgs, l.Missing, false)
	}
	return compilePackages(r, pkgs, l.Missing)
}

// CheckStdOverlay is CheckPathsOverlay for the lowering of a
// standard-library package written in Go (M53 T3): the package at paths
// is checked as the standard-library package stdPath, which may declare
// externs (docs/design/0014-stdlib.md).
func CheckStdOverlay(paths []string, ov frontend.Overlay, stdPath string) *Result {
	fset := token.NewFileSet()
	diags := diag.NewList(fset)
	r := &Result{Fset: fset, Diags: diags, Timing: map[string]time.Duration{}}
	l := newLoader(fset, diags)
	l.Overlay = ov
	l.Library = true
	l.StdRoot = stdPath // a library package: it may import internal ones (M67)
	pkgs := l.LoadProgram(paths)
	if diags.HasErrors() {
		return r
	}
	return checkPackages(r, pkgs, l.Missing, false)
}

func newLoader(fset *token.FileSet, diags *diag.List) *frontend.Loader {
	return &frontend.Loader{Fset: fset, Diags: diags, Builtin: types.IsBuiltinPackage, Std: stdFiles}
}

// testStd, set only by tests (internalpkg_test.go), adds library
// packages to the embedded ones: packages that exercise internal ones
// as a library package would (M67).
var testStd func(path string) map[string][]byte

// stdFiles returns the sources of a standard-library package.
func stdFiles(path string) map[string][]byte {
	if testStd != nil {
		if files := testStd(path); files != nil {
			return files
		}
	}
	return stdlib.Files(path)
}

func compilePackages(r *Result, pkgs []*frontend.LoadedPackage, missing map[string]string) *Result {
	return checkPackages(r, pkgs, missing, true)
}

// checkPackages checks the packages and, with gen, generates C.
func checkPackages(r *Result, pkgs []*frontend.LoadedPackage, missing map[string]string, gen bool) (res *Result) {
	defer func() {
		if p := recover(); p != nil {
			r.Diags.Add(token.Position{}, diag.Internal, fmt.Sprintf("internal compiler error: %v\n%s", p, debug.Stack()))
			res = r
		}
	}()
	if r.Diags.HasErrors() {
		return r
	}
	phase := func(name string, f func()) bool {
		if r.Diags.HasErrors() {
			return false
		}
		start := time.Now()
		f()
		r.Timing[name] = time.Since(start)
		return !r.Diags.HasErrors()
	}
	var srcs []*types.PackageSrc
	var all []*ast.File
	for _, p := range pkgs {
		all = append(all, p.Files...)
		if !p.Std {
			frontend.ResolveEmbeds(r.Fset, p, r.Diags) // docs/design/0036 decision 3
		}
	}
	if needsPrelude(all) {
		if f := frontend.ParseSource(r.Fset, "gbc_prelude.go", []byte(gbcrt.Prelude), r.Diags); f != nil {
			files := []*ast.File{f}
			if needsSyncMap(all) {
				if g := frontend.ParseSource(r.Fset, "gbc_prelude_syncmap.go", []byte(gbcrt.PreludeSyncMap), r.Diags); g != nil {
					files = append(files, g)
				}
			}
			srcs = append(srcs, &types.PackageSrc{Path: "gbc/prelude", Files: files, Hidden: true})
		}
	}
	for _, p := range pkgs {
		srcs = append(srcs, &types.PackageSrc{Path: p.Path, Files: p.Files, Main: p.Main, Std: p.Std, Missing: missing})
	}
	var info *types.Info
	phase("check", func() { info = types.CheckProgram(r.Fset, srcs, r.Diags) })
	phase("lower", func() { r.Prog = ir.Build(info) })
	if r.Prog != nil {
		fset := r.Fset
		r.Prog.Files = func(p token.Pos) string { return fset.Position(p).Filename }
	}
	phase("borrow", func() { borrow.Check(r.Prog, r.Diags) })
	if !gen {
		return r
	}
	phase("codegen", func() {
		lines := r.lines
		if lines == nil {
			lines = sourceLines
		}
		fset := r.Fset
		r.Prog.Lines = func(p token.Pos) (string, int) { return lines(fset.Position(p)) }
		r.Prog.GoNames = r.goInput
		r.Prog.ModInfo = r.modinfo
		r.Prog.TZData = r.tzdata
		r.Out = codegen.Generate(r.Prog)
		r.C = r.Out.C
	})
	return r
}

// BuildOptions controls native code generation.
type BuildOptions struct {
	CC        string // C compiler (default: $CC or "cc")
	Opt       string // optimization flag, e.g. "-O2"
	LeakCheck bool   // compile in the allocation leak check
	Sanitize  bool   // AddressSanitizer + UBSan
	TSan      bool   // ThreadSanitizer (exclusive with Sanitize)
	KeepC     string // if non-empty, also write the C source here
	// Work, if set, is the build directory, kept after the build: the C
	// tree (docs/design/0041-c-package-tree.md decision 1) and the
	// objects. It must be missing, empty or an earlier work directory.
	Work string
	// PanicAbort selects the abort panic strategy: a panic prints its
	// message and exits; no deferred call or destructor runs
	// (docs/design/0009-panics.md). The default unwinds.
	PanicAbort bool
	// Sched selects the goroutine runtime (docs/design/0017-scheduler.md):
	// "" or "user" for the user-space scheduler (x86-64 Linux; elsewhere
	// it falls back to threads), "threads" for one OS thread per goroutine.
	Sched string
	// Stack is the default goroutine stack size in bytes (0: 256 KiB);
	// the GBC_STACK environment variable overrides it at run time.
	Stack int64
	// Jobs is the number of C units compiled at once (0: $GBC_JOBS, or
	// the number of CPUs).
	Jobs int
	// Cache selects the object cache for the runtime and standard-library
	// units: a directory, "off", or "" for $GBC_CACHE, then the user cache
	// directory (docs/design/0027-build-cache.md decision 3).
	Cache string
	// Trace, if set, receives the C compiler commands and cache hits and
	// misses (gbc build -x).
	Trace io.Writer
	// Release compiles the whole program as one C translation unit
	// (release.c, a unity build over the C tree, docs/design/0041
	// decision 6), with no cache and no parallel jobs: slower to build,
	// but gcc can inline the runtime into the program
	// (docs/design/0027-build-cache.md decision 5).
	Release bool
	// Debug compiles with debug information (-g): with the #line
	// directives, debuggers, addr2line and sanitizers name the source
	// lines (Go lines for Go input).
	Debug bool
}

// sourceLines is the #line mapping of GBC input (docs/design/0041
// decision 8): a position's own file, made absolute, and line. The
// standard library and the prelude have no file on disk: no #line.
func sourceLines(p token.Position) (string, int) {
	if strings.HasPrefix(p.Filename, "gbc-std/") || p.Filename == "gbc_prelude.go" || p.Filename == "" {
		return "", 0
	}
	abs, err := filepath.Abs(p.Filename)
	if err != nil {
		return p.Filename, p.Line
	}
	return abs, p.Line
}

// debugPrefixMap keeps the temporary build directory out of debug
// information (DW_AT_comp_dir), so debug builds are reproducible (M47
// T12: cold and warm builds produce identical binaries).
func debugPrefixMap(dir string) string { return "-fdebug-prefix-map=" + dir + "=." }

// jobs is the effective number of parallel C compilations.
func (o BuildOptions) jobs() int {
	if o.Jobs > 0 {
		return o.Jobs
	}
	if n, err := strconv.Atoi(os.Getenv("GBC_JOBS")); err == nil && n > 0 {
		return n
	}
	return runtime.NumCPU()
}

// UserSched reports whether programs built with opts use the user-space
// scheduler.
func (opts BuildOptions) UserSched() bool {
	return opts.Sched != "threads" && runtime.GOARCH == "amd64" && runtime.GOOS == "linux"
}

// BuildBinary compiles a program's C units and links them into an
// executable at out (docs/design/0027-build-cache.md).
// compileFlags returns the C compiler and the code flags of a build
// with opts: what every compile and the link use.
func compileFlags(c *codegen.Output, opts BuildOptions) (string, []string) {
	cc := opts.CC
	if cc == "" {
		cc = os.Getenv("CC")
	}
	if cc == "" {
		cc = "cc"
	}
	opt := opts.Opt
	if opt == "" {
		opt = "-O2"
	}
	// -ffp-contract=off: no fused multiply-add, each float operation is
	// rounded as Go rounds it (docs/design/0056-float32.md decision 2)
	flags := []string{opt, "-std=gnu11", "-fwrapv", "-fno-strict-aliasing", "-ffp-contract=off", "-w"}
	if opts.Debug {
		flags = append(flags, "-g")
	}
	if opts.LeakCheck {
		flags = append([]string{"-DGBC_LEAKCHECK"}, flags...)
	}
	if opts.PanicAbort {
		flags = append([]string{"-DGBC_PANIC_ABORT"}, flags...)
	}
	if codegen.StackCheckProto {
		flags = append([]string{"-DGBC_STACKCHECK_PROTO"}, flags...) // M62 T2 prototype
	}
	if strings.Contains(c.C, "#define GBC_THREADS") {
		flags = append(flags, "-pthread")
		if opts.Sched == "threads" {
			flags = append([]string{"-DGBC_SCHED_THREADS"}, flags...)
		} else if opts.UserSched() {
			// goroutine stacks are switched by hand: no CET shadow stack;
			// probe large frames so they cannot jump the guard area
			flags = append([]string{"-fcf-protection=branch", "-fstack-clash-protection"}, flags...)
		}
		if opts.Stack > 0 {
			flags = append([]string{fmt.Sprintf("-DGBC_STACK_SIZE=%d", opts.Stack)}, flags...)
		}
	}
	switch {
	case opts.TSan:
		flags = append([]string{"-fsanitize=thread", "-fno-omit-frame-pointer"}, flags...)
	case opts.Sanitize:
		flags = append([]string{"-fsanitize=address,undefined", "-fno-omit-frame-pointer", "-fno-sanitize-recover=undefined"}, flags...)
	}
	return cc, flags
}

func BuildBinary(c *codegen.Output, out string, opts BuildOptions) error {
	cc, flags := compileFlags(c, opts)
	dir := opts.Work
	if dir == "" {
		tmp, err := os.MkdirTemp("", "gbc-build-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		dir = tmp
	} else if err := prepareWork(dir); err != nil {
		return err
	}
	if opts.KeepC != "" {
		if err := os.WriteFile(opts.KeepC, []byte(c.C), 0o644); err != nil {
			return err
		}
	}
	// the C tree (docs/design/0041) and the files that build it without
	// gbc (decision 7)
	if err := writeTree(c, dir); err != nil {
		return err
	}
	if err := writeBuildFiles(c, dir, cc, flags, opts.Debug, filepath.Base(out)); err != nil {
		return err
	}
	var traceMu sync.Mutex
	trace := func(format string, args ...any) {
		if opts.Trace != nil {
			traceMu.Lock()
			fmt.Fprintf(opts.Trace, format, args...)
			traceMu.Unlock()
		}
	}
	if opts.Release {
		// a unity build over the tree (docs/design/0041 decision 6):
		// release.c includes every unit; -fwhole-program gives the
		// program's functions internal linkage, as the one-file program
		// had, so gcc inlines and drops them as freely
		absOut, err := filepath.Abs(out)
		if err != nil {
			return err
		}
		args := append(releaseArgs(flags), "-o", absOut, "release.c", "-lm")
		if opts.Debug {
			args = append(args, debugPrefixMap(dir))
		}
		trace("cd %s && %s %s\n", dir, cc, strings.Join(args, " "))
		cmd := exec.Command(cc, args...)
		cmd.Dir = dir
		if outb, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("C compiler failed: %v\n%s", err, outb)
		}
		return nil
	}
	// compile the units concurrently (docs/design/0027-build-cache.md
	// decision 2); a failure is reported for the first failing unit in
	// unit order, so the message does not depend on scheduling
	objs := make([]string, len(c.Units))
	errs := make([]error, len(c.Units))
	jobs := opts.jobs()
	cache := openCache(opts.Cache)
	var ccPath, ccVersion string
	if cache != nil {
		ccPath, ccVersion = ccIdentity(cc)
	}
	inc := includes(c)
	sem := make(chan struct{}, jobs)
	var wg sync.WaitGroup
	// start the last units first: units are listed dependencies first, so
	// the program's own packages (the longest compilations, M26 T3) come
	// last and would otherwise wait for a free job
	for i := len(c.Units) - 1; i >= 0; i-- {
		u := c.Units[i]
		// the unit's path in the tree, recorded in the object: the same
		// in every program, so a cached object equals a fresh one
		base := strings.TrimSuffix(u.Name, ".c")
		// gcc runs in dir with relative names, so no temporary path ends
		// up in the objects and builds are reproducible
		objs[i] = base + ".o"
		codeArgs := unitArgs(flags)
		args := append(append([]string{}, codeArgs...), "-I.", "-c", "-o", base+".o", base+".c")
		if opts.Debug {
			// outside the cache key: it makes the object independent of
			// the temporary directory, as the key assumes
			args = append(args, debugPrefixMap(dir))
		}
		key := ""
		if cache != nil {
			// every unit is cached (docs/design/0041 decision 5), keyed by
			// its source and what it includes from the tree, transitively:
			// a body edit misses only its own unit, a header change the
			// units including it
			key = cacheKey(u.Src+inc(u.Src), ccPath, ccVersion, append(codeArgs, base+".c"))
			if cache.get(key, filepath.Join(dir, base+".o")) {
				trace("cache hit  %s (%s)\n", u.Name, key[:16])
				continue
			}
			trace("cache miss %s (%s)\n", u.Name, key[:16])
		}
		trace("cd %s && %s %s\n", dir, cc, strings.Join(args, " "))
		sem <- struct{}{}
		wg.Add(1)
		go func(i int, name, key string) {
			defer wg.Done()
			defer func() { <-sem }()
			cmd := exec.Command(cc, args...)
			cmd.Dir = dir
			if outb, err := cmd.CombinedOutput(); err != nil {
				errs[i] = fmt.Errorf("C compiler failed on unit %s: %v\n%s", name, err, outb)
				return
			}
			if key != "" {
				cache.put(key, filepath.Join(dir, base+".o"))
			}
		}(i, u.Name, key)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	args := append(append(linkArgs(flags), "-o", absOut), objs...)
	args = append(args, "-lm")
	trace("cd %s && %s %s\n", dir, cc, strings.Join(args, " "))
	link := exec.Command(cc, args...)
	link.Dir = dir
	if outb, err := link.CombinedOutput(); err != nil {
		return fmt.Errorf("C compiler failed (link): %v\n%s", err, outb)
	}
	return nil
}

// includeRe matches an include of a file of the C tree.
var includeRe = regexp.MustCompile(`(?m)^#include "([^"]+)"`)

// includes returns a function giving, for a unit's source, the files of
// the tree it includes, transitively, in path order, each as path,
// length and contents: the part of a unit's cache key beyond its own
// source. Each header's direct includes are memoized.
func includes(c *codegen.Output) func(src string) string {
	files := map[string]string{}
	for _, h := range append(append([]codegen.Header{}, c.Headers...), c.Files...) {
		files[h.Path] = h.Src
	}
	direct := func(src string) []string {
		var out []string
		for _, m := range includeRe.FindAllStringSubmatch(src, -1) {
			if _, ok := files[m[1]]; ok {
				out = append(out, m[1])
			}
		}
		return out
	}
	memo := map[string][]string{} // a header's direct includes
	var reach func(path string, seen map[string]bool)
	reach = func(path string, seen map[string]bool) {
		if seen[path] {
			return
		}
		seen[path] = true
		d, ok := memo[path]
		if !ok {
			d = direct(files[path])
			memo[path] = d
		}
		for _, p := range d {
			reach(p, seen)
		}
	}
	return func(src string) string {
		seen := map[string]bool{}
		for _, p := range direct(src) {
			reach(p, seen)
		}
		paths := make([]string, 0, len(seen))
		for p := range seen {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		var b strings.Builder
		for _, p := range paths {
			fmt.Fprintf(&b, "\n%s\n%d\n%s", p, len(files[p]), files[p])
		}
		return b.String()
	}
}

// unitArgs are the flags compiling a unit (before -I. -c -o); the
// sections let the link drop what no unit uses.
func unitArgs(flags []string) []string {
	return append(append([]string{}, flags...), "-ffunction-sections", "-fdata-sections")
}

// linkArgs are the flags linking the units' objects (before -o).
func linkArgs(flags []string) []string {
	return append(append([]string{}, flags...), "-Wl,--gc-sections")
}

// releaseArgs are the flags compiling and linking release.c (before -o).
func releaseArgs(flags []string) []string {
	return append(append([]string{}, flags...), "-fwhole-program", "-I.")
}

// writeBuildFiles writes build.ninja and compile_commands.json into the
// tree in dir (docs/design/0041-c-package-tree.md decision 7): the
// commands gbc build runs, so ninja alone rebuilds the same binary
// (exe, in dir; "ninja release" builds exe.release from release.c), and
// tools that read a compilation database (clangd) see every unit.
func writeBuildFiles(c *codegen.Output, dir, cc string, flags []string, debug bool, exe string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	esc := strings.NewReplacer("$", "$$", " ", "$ ", ":", "$:", "\n", "$\n").Replace // a path
	val := strings.NewReplacer("$", "$$", "\n", "$\n").Replace                       // a variable's value
	quote := func(args []string) string {
		q := make([]string, len(args))
		for i, a := range args {
			q[i] = shellQuote(a)
		}
		return strings.Join(q, " ")
	}
	prefixMap := ""
	if debug {
		// gbc maps its build directory to "."; ninja maps its own
		prefixMap = " '-fdebug-prefix-map='\"$$PWD\"'=.'"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# generated by gbc; do not edit (docs/design/0041-c-package-tree.md)\n")
	fmt.Fprintf(&b, "# ninja: build %s; ninja release: build %s.release\n\n", exe, exe)
	fmt.Fprintf(&b, "cc = %s\n", val(shellQuote(cc)))
	fmt.Fprintf(&b, "cflags = %s\n", val(quote(unitArgs(flags))))
	fmt.Fprintf(&b, "ldflags = %s\n", val(quote(linkArgs(flags))))
	fmt.Fprintf(&b, "relflags = %s\n\n", val(quote(releaseArgs(flags))))
	fmt.Fprintf(&b, "rule cc\n  command = $cc $cflags -I. -MD -MF $out.d -c -o $out $in%s\n  depfile = $out.d\n  deps = gcc\n  description = CC $in\n\n", prefixMap)
	fmt.Fprintf(&b, "rule link\n  command = $cc $ldflags -o $out $in -lm\n  description = LINK $out\n\n")
	fmt.Fprintf(&b, "rule release\n  command = $cc $relflags -MD -MF $out.d -o $out $in -lm%s\n  depfile = $out.d\n  deps = gcc\n  description = CC $out\n\n", prefixMap)
	type entry struct {
		Directory string   `json:"directory"`
		File      string   `json:"file"`
		Arguments []string `json:"arguments"`
		Output    string   `json:"output"`
	}
	var db []entry
	var objs []string
	for _, u := range c.Units {
		obj := strings.TrimSuffix(u.Name, ".c") + ".o"
		objs = append(objs, esc(obj))
		fmt.Fprintf(&b, "build %s: cc %s\n", esc(obj), esc(u.Name))
		args := append(append([]string{cc}, unitArgs(flags)...), "-I.", "-c", "-o", obj, u.Name)
		db = append(db, entry{Directory: abs, File: u.Name, Arguments: args, Output: obj})
	}
	fmt.Fprintf(&b, "\nbuild %s: link %s\n", esc(exe), strings.Join(objs, " "))
	fmt.Fprintf(&b, "build %s.release: release release.c\n", esc(exe))
	fmt.Fprintf(&b, "build release: phony %s.release\n", esc(exe))
	fmt.Fprintf(&b, "default %s\n", esc(exe))
	if err := os.WriteFile(filepath.Join(dir, "build.ninja"), []byte(b.String()), 0o644); err != nil {
		return err
	}
	j, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "compile_commands.json"), append(j, '\n'), 0o644)
}

// shellQuote quotes s for sh when it has characters sh would interpret.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_=.,/+%@") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// workMarker marks a directory gbc wrote as a work directory: a later
// build may empty it.
const workMarker = ".gbc-work"

// prepareWork makes dir an empty work directory: it must be missing,
// empty, or a work directory gbc wrote (then its contents are removed).
func prepareWork(dir string) error {
	ents, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if len(ents) > 0 {
		if _, err := os.Stat(filepath.Join(dir, workMarker)); err != nil {
			return fmt.Errorf("work directory %s is not empty and was not written by gbc", dir)
		}
		for _, e := range ents {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return os.WriteFile(filepath.Join(dir, workMarker), []byte("written by gbc; emptied by the next build into this directory\n"), 0o644)
}

// WriteTree writes the C tree of a program into dir (gbc emit-c -tree,
// docs/design/0041-c-package-tree.md decision 1), with build.ninja and
// compile_commands.json for a build with opts of the executable exe:
// dir must be missing, empty or an earlier work directory.
func WriteTree(c *codegen.Output, dir string, opts BuildOptions, exe string) error {
	if err := prepareWork(dir); err != nil {
		return err
	}
	if err := writeTree(c, dir); err != nil {
		return err
	}
	cc, flags := compileFlags(c, opts)
	return writeBuildFiles(c, dir, cc, flags, opts.Debug, exe)
}

// writeTree writes the headers, files and units at their tree paths.
func writeTree(c *codegen.Output, dir string) error {
	seen := map[string]bool{}
	write := func(path, src string) error {
		if seen[path] {
			// a user package under gbc/ or std/ can take a generated path
			return fmt.Errorf("two generated C files at %s", path)
		}
		seen[path] = true
		p := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.WriteFile(p, []byte(src), 0o644)
	}
	for _, h := range append(append([]codegen.Header{}, c.Headers...), c.Files...) {
		if err := write(h.Path, h.Src); err != nil {
			return err
		}
	}
	for _, u := range c.Units {
		if err := write(u.Name, u.Src); err != nil {
			return err
		}
	}
	if c.Release != "" {
		return write("release.c", c.Release)
	}
	return nil
}
