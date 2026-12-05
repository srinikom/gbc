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
	"errors"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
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
	// Cache selects the cache directory as driver.BuildOptions.Cache
	// does ("" for $GBC_CACHE or the user cache directory, "off"); Go
	// input's lowered files are kept there (M47 T12).
	Cache string
	// Trace, if set, receives lowering cache hits and misses (gbc -x).
	Trace io.Writer
	// Explain adds to each error in a Go file the GBC form of its line
	// and of the enclosing function's signature (gbc -explain, M47 T14).
	// Without it, errors show Go only.
	Explain bool
	// GBCSyntax silences the warning for GBC syntax outside a
	// //go:build gbc file (gbc -gbc-syntax, M53 T7).
	GBCSyntax bool
}

// Result is a compilation and how its input was read.
type Result struct {
	*driver.Result
	Lang translate.Lang
	// Lowered holds the lowered files of Go input (nil for GBC).
	Lowered []*translate.Lowered
	// Warnings are the translator's warnings for Go input (copies made
	// by -clone, types shared by -rc), at Go positions; FormatWarning
	// renders one. Kept by the lowering cache.
	Warnings []translate.Diag
	// Fallback is set when auto-detection read the package as Go, the
	// Go type check failed, and the package was compiled as GBC (until
	// M53 retires untagged GBC syntax); it holds the Go error.
	Fallback string
	// Divergences are the directives that make the program behave
	// differently from Go (class 2, 0040; M48 T25), at Go positions;
	// FormatDivergence renders one, gbc build -explain lists them.
	Divergences []translate.Diag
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
		r := &Result{Result: compileGBC(paths, nil, opts), Lang: lang}
		if !opts.GBCSyntax {
			ws := gbcSyntaxWarnings(paths)
			if !opts.Translate.Strict {
				r.Warnings = ws
				return r
			}
			// -strict: the deprecation is an error (M53 T7 step 2, opt-in
			// until the human makes it the default)
			for _, w := range ws {
				r.Diags.Add(w.Pos, w.Cause, strings.NewReplacer("is deprecated", "is rejected by -strict", "silences this warning", "allows it").Replace(w.Msg))
			}
		}
		return r
	}
	start := time.Now()
	key := lowerCacheKey(paths, opts.Translate)
	if lowered, e, ok := cacheGet(opts.Cache, key); ok {
		trace(opts.Trace, "lowering cache hit  %s (%s)\n", strings.Join(paths, " "), key[:16])
		r := compileLowered(paths, lowered, opts, time.Since(start))
		r.Warnings, r.Divergences = e.Warnings, e.Divergences
		return r
	}
	if key != "" {
		trace(opts.Trace, "lowering cache miss %s (%s)\n", strings.Join(paths, " "), key[:16])
	}
	tr, err := lower(paths, opts)
	lowerTime := time.Since(start)
	if err != nil {
		if opts.Lang == "go" {
			return goErrors(err)
		}
		// auto: a package in Go syntax that is not a valid Go program
		// is compiled as GBC (GBC library signatures, M53 ends this)
		return &Result{Result: compileGBC(paths, nil, opts), Lang: translate.LangGBC, Fallback: err.Error()}
	}
	if !tr.OK() {
		r := failed("")
		for _, d := range tr.Errors {
			r.Diags.Add(d.Pos, diag.Translate, d.Msg).Cause = d.Cause
		}
		r.Lang, r.Lowered, r.Warnings = translate.LangGo, tr.Lowered, tr.Warnings
		if opts.Explain {
			explain(r.Diags, tr.Lowered)
		}
		return r
	}
	if key != "" && len(tr.Inputs) > 0 {
		cachePut(opts.Cache, key, tr)
	}
	r := compileLowered(paths, tr.Lowered, opts, lowerTime)
	r.Warnings, r.Divergences = tr.Warnings, tr.Divergences
	return r
}

// FormatWarning renders a translator warning like a diagnostic:
// "file.go:12:5: warning[translate]: msg".
func FormatWarning(w translate.Diag) string {
	pos := "<unknown>"
	if w.Pos.IsValid() {
		pos = fmt.Sprintf("%s:%d:%d", w.Pos.Filename, w.Pos.Line, w.Pos.Column)
	}
	cat := diag.Translate
	if w.Cause != "" {
		cat = w.Cause // gbc-syntax (M53 T7)
	}
	return pos + ": warning[" + cat + "]: " + w.Msg
}

// FormatDivergence renders a class-2 directive site:
// "file.go:12:2: note[divergence]: //gbc:clone: copies ...".
func FormatDivergence(d translate.Diag) string {
	return fmt.Sprintf("%s:%d:%d: note[divergence]: %s", d.Pos.Filename, d.Pos.Line, d.Pos.Column, d.Msg)
}

func trace(w io.Writer, format string, args ...any) {
	if w != nil {
		fmt.Fprintf(w, format, args...)
	}
}

// compileLowered compiles Go input from its lowered files.
func compileLowered(paths []string, lowered []*translate.Lowered, opts Options, lowerTime time.Duration) *Result {
	ov := frontend.Overlay{}
	for _, l := range lowered {
		abs, err := filepath.Abs(l.GoFile)
		if err != nil {
			return failed(err.Error())
		}
		ov[abs] = l.Src
	}
	var res *driver.Result
	if opts.Check {
		res = driver.CheckPathsOverlay(paths, ov)
	} else {
		res = driver.Compile(paths, driver.CompileOptions{Overlay: ov, Lines: goLines(lowered), GoInput: true})
	}
	res.Timing["lower-go"] = lowerTime
	toGoPositions(res.Diags, lowered)
	if opts.Explain {
		explain(res.Diags, lowered)
	}
	return &Result{Result: res, Lang: translate.LangGo, Lowered: lowered}
}

// goLines maps positions in lowered files to their Go file (absolute,
// so debuggers find it from any directory) and line, for #line
// directives (M47 T8); other files keep their own.
func goLines(lowered []*translate.Lowered) func(token.Position) (string, int) {
	byFile := map[string]*translate.Lowered{}
	for _, l := range lowered {
		if abs, err := filepath.Abs(l.GoFile); err == nil {
			byFile[abs] = l
		}
	}
	return func(p token.Position) (string, int) {
		abs, err := filepath.Abs(p.Filename)
		if err != nil {
			return p.Filename, p.Line
		}
		if l := byFile[abs]; l != nil {
			line, _, _ := l.GoPosition(p.Line, p.Column)
			return abs, line
		}
		if strings.HasPrefix(p.Filename, "gbc-std/") || p.Filename == "gbc_prelude.go" {
			return "", 0 // the standard library has no file on disk
		}
		return abs, p.Line
	}
}

// explain adds the GBC form of each error's Go line as notes: the
// lowered lines made from it and the inferred signature of the function
// around it (at most maxExplainLines lines).
func explain(ds *diag.List, lowered []*translate.Lowered) {
	byFile := map[string]*translate.Lowered{}
	for _, l := range lowered {
		if abs, err := filepath.Abs(l.GoFile); err == nil {
			byFile[abs] = l
		}
	}
	for i := range ds.Items {
		d := &ds.Items[i]
		abs, err := filepath.Abs(d.Pos.Filename)
		if err != nil || byFile[abs] == nil {
			continue
		}
		decl, lines := byFile[abs].Explain(d.Pos.Line)
		if len(lines) > maxExplainLines {
			lines = append(lines[:maxExplainLines], "...")
		}
		for _, l := range lines {
			d.Notes = append(d.Notes, diag.Note{Pos: d.Pos, Msg: "in GBC: " + l})
		}
		if decl != "" {
			d.Notes = append(d.Notes, diag.Note{Pos: d.Pos, Msg: "inferred: " + decl})
		}
	}
}

const maxExplainLines = 4

// toGoPositions moves diagnostics and notes reported in lowered text to
// the Go positions they came from (M47 T6): copied text to the same Go
// text, text the translator inserted to the Go position it was inserted
// at, inside the statement that produced it. Positions in other files
// (gbc-tagged GBC files, the standard library) are left as they are.
func toGoPositions(ds *diag.List, lowered []*translate.Lowered) {
	byFile := map[string]*translate.Lowered{}
	for _, l := range lowered {
		if abs, err := filepath.Abs(l.GoFile); err == nil {
			byFile[abs] = l
		}
	}
	move := func(p *token.Position) {
		if !p.IsValid() {
			return
		}
		abs, err := filepath.Abs(p.Filename)
		if err != nil {
			return
		}
		if l := byFile[abs]; l != nil {
			p.Line, p.Column, _ = l.GoPosition(p.Line, p.Column)
			p.Offset, _ = l.GoOffset(p.Offset)
		}
	}
	for i := range ds.Items {
		d := &ds.Items[i]
		move(&d.Pos)
		for j := range d.Notes {
			move(&d.Notes[j].Pos)
		}
	}
}

func compileGBC(paths []string, ov frontend.Overlay, opts Options) *driver.Result {
	if opts.Check {
		return driver.CheckPathsOverlay(paths, ov)
	}
	return driver.CompilePathsOverlay(paths, ov)
}

// goErrors reports a failed lowering of input known to be Go: go/types'
// errors and syntax errors each at its Go position (category type or
// syntax, a tab-indented continuation as a note), anything else as one
// error (M53 T6).
func goErrors(err error) *Result {
	r := failed("")
	var te *translate.GoTypeError
	var se scanner.ErrorList
	switch {
	case errors.As(err, &te) && len(te.Errs) > 0:
		for _, e := range te.Errs {
			pos := e.Fset.Position(e.Pos)
			if n := len(r.Diags.Items); n > 0 && strings.HasPrefix(e.Msg, "\t") {
				d := &r.Diags.Items[n-1]
				d.Notes = append(d.Notes, diag.Note{Pos: pos, Msg: strings.TrimSpace(e.Msg)})
				continue
			}
			r.Diags.Add(pos, diag.Type, e.Msg)
		}
	case errors.As(err, &se) && len(se) > 0:
		for _, e := range se {
			r.Diags.Add(e.Pos, diag.Syntax, e.Msg)
		}
	default:
		r.Diags.Add(token.Position{}, diag.Syntax, err.Error())
	}
	r.Lang = translate.LangGo
	return r
}

func failed(msg string) *Result {
	fset := token.NewFileSet()
	d := diag.NewList(fset)
	if msg != "" {
		d.Add(token.Position{}, diag.Syntax, msg)
	}
	return &Result{Result: &driver.Result{Fset: fset, Diags: d, Timing: map[string]time.Duration{}}}
}

// gbcSyntaxWarnings warns, once per file of the root package, about GBC
// syntax outside a //go:build gbc file (M53 T7 step 1: deprecated, to be
// rejected later). The warning names the file's first GBC-only
// construct; Go input with //gbc: directives, or a gbc-tagged file
// beside a !gbc Go twin, replaces it.
func gbcSyntaxWarnings(paths []string) []translate.Diag {
	fset := token.NewFileSet()
	files := parseRoot(fset, paths)
	var out []translate.Diag
	for _, u := range translate.GBCSyntaxUses(files) {
		if gbcTagged(u.File) {
			continue
		}
		out = append(out, translate.Diag{Pos: fset.Position(u.Pos), Msg: fmt.Sprintf("GBC syntax (%s) outside a //go:build gbc file is deprecated: write the file in Go with //gbc: directives (docs/directives.md), or tag it //go:build gbc beside a //go:build !gbc Go twin; -gbc-syntax silences this warning", u.Construct), Cause: "gbc-syntax"})
	}
	return out
}

// gbcTagged reports whether f's build constraint needs the gbc tag.
func gbcTagged(f *ast.File) bool {
	for _, g := range f.Comments {
		if g.Pos() >= f.Package {
			break
		}
		for _, c := range g.List {
			if !constraint.IsGoBuild(c.Text) {
				continue
			}
			x, err := constraint.Parse(c.Text)
			if err != nil {
				continue
			}
			with := x.Eval(func(tag string) bool { return tag == "gbc" })
			without := x.Eval(func(string) bool { return false })
			return with && !without
		}
	}
	return false
}

// Detect reports the language -lang=auto reads paths in, without the
// fallback to GBC for Go syntax that fails Go's type check (which M53
// ends): the fixture harness compiles with it (M53 T6).
func Detect(paths []string) translate.Lang { return detect(paths) }

// detect reads the root package's files as the go command selects them
// (without the gbc tag) and applies translate.DetectLang. Anything it
// cannot read is left to the compiler to report: GBC.
func detect(paths []string) translate.Lang {
	files := parseRoot(token.NewFileSet(), paths)
	if files == nil {
		return translate.LangGBC
	}
	// files given by name that are all gbc-tagged are GBC whatever
	// names they use: no Go twin is in the build to lower (a gbc file
	// with no GBC-only name was checked against itself as its twin)
	all := true
	for _, f := range files {
		all = all && gbcTagged(f)
	}
	if all {
		return translate.LangGBC
	}
	l, _ := translate.DetectLang(files)
	return l
}

// parseRoot parses the root package's files as the go command selects
// them (without the gbc tag; files given by name as they are), with
// comments and object resolution; nil if any cannot be read.
func parseRoot(fset *token.FileSet, paths []string) []*ast.File {
	var names []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil
		}
		if st.IsDir() {
			ns, err := gofiles.List(p, false)
			if err != nil {
				return nil
			}
			names = append(names, ns...)
		} else {
			names = append(names, p)
		}
	}
	var files []*ast.File
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, nil, parser.ParseComments)
		if err != nil {
			return nil
		}
		files = append(files, f)
	}
	return files
}
