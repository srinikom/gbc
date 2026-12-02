// Package gosrc compiles Go source with GBC (docs/design/0040-go-source-mode.md,
// M47): the package is lowered to GBC in memory by the translator and the
// lowered text is compiled through an overlay, so the user's files are
// never written and still build with the go command.
//
// It sits above both the translator and the driver (the translator
// already uses the driver to check its output, so the driver cannot call
// the translator).
package gosrc

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"time"

	"gbc/internal/diag"
	"gbc/internal/driver"
	"gbc/internal/frontend"
	"gbc/internal/gofiles"
	"gbc/internal/translate"
)

// Lang selects the input language: "auto" (default; detect it), "go" or
// "gbc".
type Options struct {
	Lang      string
	Translate translate.Options
	// Check compiles like gbc check: the root package may be a library
	// and no code is generated for it (driver.CheckPaths).
	Check bool
}

// Result is a compilation and how its input was read.
type Result struct {
	*driver.Result
	Lang translate.Lang
	// Lowered holds the lowered files of Go input (nil for GBC).
	Lowered []*translate.Lowered
	// Fallback is set when auto-detection read the package as Go, the
	// Go type check failed, and the package was compiled as GBC (until
	// M53 retires untagged GBC syntax); it holds the Go error.
	Fallback string
}

// Compile compiles a package given as files of one directory or as a
// directory, with the packages it imports.
func Compile(paths []string, opts Options) *Result {
	lang := translate.LangGBC
	switch opts.Lang {
	case "gbc":
	case "go":
		lang = translate.LangGo
	case "", "auto":
		lang = detect(paths)
	default:
		return failed(fmt.Sprintf("-lang must be auto, go or gbc, not %q", opts.Lang))
	}
	if lang == translate.LangGBC {
		return &Result{Result: compileGBC(paths, nil, opts), Lang: lang}
	}
	start := time.Now()
	tr, err := translate.Translate(paths, opts.Translate)
	lowerTime := time.Since(start)
	if err != nil {
		if opts.Lang == "go" {
			return failed(err.Error())
		}
		// auto: a package in Go syntax that is not a valid Go program
		// is compiled as GBC (GBC library signatures, M53 ends this)
		return &Result{Result: compileGBC(paths, nil, opts), Lang: translate.LangGBC, Fallback: err.Error()}
	}
	if !tr.OK() {
		r := failed("")
		for _, d := range tr.Errors {
			r.Diags.Add(d.Pos, diag.Translate, d.Msg)
		}
		r.Lang, r.Lowered = translate.LangGo, tr.Lowered
		return r
	}
	ov := frontend.Overlay{}
	for _, l := range tr.Lowered {
		abs, err := filepath.Abs(l.GoFile)
		if err != nil {
			return failed(err.Error())
		}
		ov[abs] = l.Src
	}
	res := compileGBC(paths, ov, opts)
	res.Timing["lower-go"] = lowerTime
	return &Result{Result: res, Lang: translate.LangGo, Lowered: tr.Lowered}
}

func compileGBC(paths []string, ov frontend.Overlay, opts Options) *driver.Result {
	if opts.Check {
		return driver.CheckPathsOverlay(paths, ov)
	}
	return driver.CompilePathsOverlay(paths, ov)
}

func failed(msg string) *Result {
	fset := token.NewFileSet()
	d := diag.NewList(fset)
	if msg != "" {
		d.Add(token.Position{}, diag.Syntax, msg)
	}
	return &Result{Result: &driver.Result{Fset: fset, Diags: d, Timing: map[string]time.Duration{}}}
}

// detect reads the root package's files as the go command selects them
// (without the gbc tag) and applies translate.DetectLang. Anything it
// cannot read is left to the compiler to report: GBC.
func detect(paths []string) translate.Lang {
	var names []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return translate.LangGBC
		}
		if st.IsDir() {
			ns, err := gofiles.List(p, false)
			if err != nil {
				return translate.LangGBC
			}
			names = append(names, ns...)
		} else {
			names = append(names, p)
		}
	}
	if len(names) == 0 {
		return translate.LangGBC
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, nil, parser.ParseComments)
		if err != nil {
			return translate.LangGBC
		}
		files = append(files, f)
	}
	l, _ := translate.DetectLang(files)
	return l
}
