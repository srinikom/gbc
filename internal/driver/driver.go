// Package driver wires the compiler phases together:
//
//	parse (frontend) -> check (types) -> lower (ir) -> borrow check (borrow)
//	-> C generation (codegen) -> system C compiler.
//
// Each phase runs only if the previous ones produced no diagnostics. Compiler
// crashes are converted into "internal" diagnostics.
package driver

import (
	"fmt"
	"go/ast"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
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

// Result is the outcome of compiling a package to C.
type Result struct {
	Fset   *token.FileSet
	Diags  *diag.List
	Prog   *ir.Program
	C      string          // the program as one C file (gbc emit-c)
	Out    *codegen.Output // its translation units (gbc build)
	Timing map[string]time.Duration

	lines func(token.Position) (string, int) // CompileOptions.Lines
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
	// line, docs/design/0040-go-source-mode.md, M47 T8); nil: none.
	Lines func(token.Position) (file string, line int)
}

// Compile is CompilePaths with options.
func Compile(paths []string, o CompileOptions) *Result {
	fset := token.NewFileSet()
	diags := diag.NewList(fset)
	r := &Result{Fset: fset, Diags: diags, Timing: map[string]time.Duration{}, lines: o.Lines}
	start := time.Now()
	l := newLoader(fset, diags)
	l.Overlay = o.Overlay
	pkgs := l.LoadProgram(paths)
	r.Timing["parse"] = time.Since(start)
	if diags.HasErrors() {
		return r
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

func newLoader(fset *token.FileSet, diags *diag.List) *frontend.Loader {
	return &frontend.Loader{Fset: fset, Diags: diags, Builtin: types.IsBuiltinPackage, Std: stdlib.Files}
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
			srcs = append(srcs, &types.PackageSrc{Path: "gbc/prelude", Files: []*ast.File{f}, Hidden: true})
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
		if r.lines != nil {
			fset, lines := r.Fset, r.lines
			r.Prog.Lines = func(p token.Pos) (string, int) { return lines(fset.Position(p)) }
		}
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
	// Release compiles the whole program as one C translation unit, with
	// no cache and no parallel jobs: slower to build, but gcc can inline
	// the runtime into the program (docs/design/0027-build-cache.md
	// decision 5).
	Release bool
	// Debug compiles with debug information (-g): with #line directives
	// (Go input), debuggers, addr2line and sanitizers name Go lines.
	Debug bool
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
func BuildBinary(c *codegen.Output, out string, opts BuildOptions) error {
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
	dir, err := os.MkdirTemp("", "gbc-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if opts.KeepC != "" {
		if err := os.WriteFile(opts.KeepC, []byte(c.C), 0o644); err != nil {
			return err
		}
	}
	flags := []string{opt, "-std=gnu11", "-fwrapv", "-fno-strict-aliasing", "-w"}
	if opts.Debug {
		flags = append(flags, "-g")
	}
	if opts.LeakCheck {
		flags = append([]string{"-DGBC_LEAKCHECK"}, flags...)
	}
	if opts.PanicAbort {
		flags = append([]string{"-DGBC_PANIC_ABORT"}, flags...)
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
	var traceMu sync.Mutex
	trace := func(format string, args ...any) {
		if opts.Trace != nil {
			traceMu.Lock()
			fmt.Fprintf(opts.Trace, format, args...)
			traceMu.Unlock()
		}
	}
	if opts.Release {
		absOut, err := filepath.Abs(out)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(c.C), 0o644); err != nil {
			return err
		}
		args := append(append([]string{}, flags...), "-o", absOut, "main.c", "-lm")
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
	// the per-package headers the units include (docs/design/0041); a
	// stdlib unit's cache key covers them, as its source includes them
	var headers strings.Builder
	for _, h := range append(append([]codegen.Header{}, c.Headers...), c.Files...) {
		p := filepath.Join(dir, filepath.FromSlash(h.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(h.Src), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(&headers, "%s\n%d\n%s", h.Path, len(h.Src), h.Src)
	}
	sem := make(chan struct{}, jobs)
	var wg sync.WaitGroup
	// start the last units first: units are listed dependencies first, so
	// the program's own packages (the longest compilations, M26 T3) come
	// last and would otherwise wait for a free job
	for i := len(c.Units) - 1; i >= 0; i-- {
		u := c.Units[i]
		base := fmt.Sprintf("%02d_%s", i, unitFileName(u.Name))
		if u.Std {
			// a stdlib package's index varies between programs; its file
			// name (recorded in the object) must not, or a cached object
			// would differ from a freshly compiled one
			base = "std_" + unitFileName(u.Name)
		}
		cfile := filepath.Join(dir, base+".c")
		if err := os.WriteFile(cfile, []byte(u.Src), 0o644); err != nil {
			wg.Wait()
			return err
		}
		// gcc runs in dir with relative names, so no temporary path ends
		// up in the objects and builds are reproducible
		objs[i] = base + ".o"
		codeArgs := append(append([]string{}, flags...), "-ffunction-sections", "-fdata-sections")
		// -I.: headers include each other by their paths in the tree
		args := append(append([]string{}, codeArgs...), "-I.", "-c", "-o", base+".o", base+".c")
		if opts.Debug {
			// outside the cache key: it makes the object independent of
			// the temporary directory, as the key assumes
			args = append(args, debugPrefixMap(dir))
		}
		key := ""
		if cache != nil && (u.Runtime || u.Std) {
			src := u.Src
			if u.Std {
				src += headers.String()
			}
			key = cacheKey(src, ccPath, ccVersion, append(codeArgs, base+".c"))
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
				errs[i] = fmt.Errorf("C compiler failed on unit %s (%s.c): %v\n%s", name, base, err, outb)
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
	args := append(append(append([]string{}, flags...), "-Wl,--gc-sections", "-o", absOut), objs...)
	args = append(args, "-lm")
	trace("cd %s && %s %s\n", dir, cc, strings.Join(args, " "))
	link := exec.Command(cc, args...)
	link.Dir = dir
	if outb, err := link.CombinedOutput(); err != nil {
		return fmt.Errorf("C compiler failed (link): %v\n%s", err, outb)
	}
	return nil
}

// unitFileName turns a unit name (a package path) into a file name.
func unitFileName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
