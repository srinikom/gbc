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
)

// needsPrelude reports whether a program uses errors.New, fmt.Errorf,
// fmt.Fprint* or recover, which are implemented in the GBC source prelude.
func needsPrelude(files []*ast.File) bool {
	found := false
	for _, f := range files {
		for _, imp := range f.Imports {
			if imp.Path.Value == `"errors"` {
				return true
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Errorf" || strings.HasPrefix(sel.Sel.Name, "Fprint")) {
				found = true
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
	C      string
	Timing map[string]time.Duration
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
func CompilePaths(paths []string) *Result {
	fset := token.NewFileSet()
	diags := diag.NewList(fset)
	r := &Result{Fset: fset, Diags: diags, Timing: map[string]time.Duration{}}
	start := time.Now()
	l := newLoader(fset, diags)
	pkgs := l.LoadProgram(paths)
	r.Timing["parse"] = time.Since(start)
	if diags.HasErrors() {
		return r
	}
	return compilePackages(r, pkgs, l.Missing)
}

func newLoader(fset *token.FileSet, diags *diag.List) *frontend.Loader {
	return &frontend.Loader{Fset: fset, Diags: diags, Builtin: types.IsBuiltinPackage, Std: stdlib.Files}
}

func compilePackages(r *Result, pkgs []*frontend.LoadedPackage, missing map[string]string) (res *Result) {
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
	phase("borrow", func() { borrow.Check(r.Prog, r.Diags) })
	phase("codegen", func() { r.C = codegen.Generate(r.Prog) })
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
}

// UserSched reports whether programs built with opts use the user-space
// scheduler.
func (opts BuildOptions) UserSched() bool {
	return opts.Sched != "threads" && runtime.GOARCH == "amd64" && runtime.GOOS == "linux"
}

// BuildBinary compiles C source to an executable at out.
func BuildBinary(csrc, out string, opts BuildOptions) error {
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
	cfile := filepath.Join(dir, "main.c")
	if err := os.WriteFile(cfile, []byte(csrc), 0o644); err != nil {
		return err
	}
	if opts.KeepC != "" {
		if err := os.WriteFile(opts.KeepC, []byte(csrc), 0o644); err != nil {
			return err
		}
	}
	args := []string{opt, "-std=gnu11", "-fwrapv", "-fno-strict-aliasing", "-w", "-o", out, cfile, "-lm"}
	if opts.LeakCheck {
		args = append([]string{"-DGBC_LEAKCHECK"}, args...)
	}
	if opts.PanicAbort {
		args = append([]string{"-DGBC_PANIC_ABORT"}, args...)
	}
	if strings.Contains(csrc, "#define GBC_THREADS") {
		args = append(args, "-pthread")
		if opts.Sched == "threads" {
			args = append([]string{"-DGBC_SCHED_THREADS"}, args...)
		} else if opts.UserSched() {
			// goroutine stacks are switched by hand: no CET shadow stack;
			// probe large frames so they cannot jump the guard area
			args = append([]string{"-fcf-protection=branch", "-fstack-clash-protection"}, args...)
		}
		if opts.Stack > 0 {
			args = append([]string{fmt.Sprintf("-DGBC_STACK_SIZE=%d", opts.Stack)}, args...)
		}
	}
	switch {
	case opts.TSan:
		args = append([]string{"-fsanitize=thread", "-fno-omit-frame-pointer"}, args...)
	case opts.Sanitize:
		args = append([]string{"-fsanitize=address,undefined", "-fno-omit-frame-pointer", "-fno-sanitize-recover=undefined"}, args...)
	}
	cmd := exec.Command(cc, args...)
	outb, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("C compiler failed: %v\n%s", err, outb)
	}
	return nil
}
