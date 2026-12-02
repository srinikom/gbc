// Package frontend parses GBC source files.
//
// GBC reuses Go's lexical and concrete syntax, so the standard go/parser is
// used to build the AST (with exact source spans). Ownership types are written
// with ordinary Go syntax: ref[T] and mut[T] parse as generic instantiations
// and are interpreted by the type checker.
//
// Output invariant: a list of *ast.File for one package, or diagnostics in
// the "syntax" category. No semantic validation happens here.
package frontend

import (
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"sort"

	"gbc/internal/diag"
	"gbc/internal/gofiles"
)

// ParseSource parses a single in-memory file.
func ParseSource(fset *token.FileSet, name string, src []byte, diags *diag.List) *ast.File {
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		reportParseError(err, diags)
		return nil
	}
	return f
}

func reportParseError(err error, diags *diag.List) {
	if list, ok := err.(scanner.ErrorList); ok {
		for _, e := range list {
			diags.Add(e.Pos, diag.Syntax, e.Msg)
		}
		return
	}
	diags.Add(token.Position{}, diag.Syntax, err.Error())
}

// ParsePaths parses the given .go files, or the files of a directory
// that the go command would compile with the gbc build tag (build
// constraints and _GOOS/_GOARCH suffixes apply, _test.go files are
// skipped; internal/gofiles). Explicitly named files are always used, as
// with `go run file.go`.
func ParsePaths(fset *token.FileSet, paths []string, diags *diag.List) []*ast.File {
	return ParsePathsOverlay(fset, paths, nil, diags)
}

// Overlay maps absolute file paths to contents that replace the file on
// disk (Go-source mode: a Go file's lowered GBC text, 0040 decision 1).
// A path in the overlay need not exist on disk.
type Overlay map[string][]byte

func (o Overlay) lookup(name string) ([]byte, bool) {
	if o == nil {
		return nil, false
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, false
	}
	b, ok := o[abs]
	return b, ok
}

// ReadFile returns the overlay's contents for name, or the file on disk.
func (o Overlay) ReadFile(name string) ([]byte, error) {
	if b, ok := o.lookup(name); ok {
		return b, nil
	}
	return os.ReadFile(name)
}

// ParsePathsOverlay is ParsePaths reading files through an overlay.
func ParsePathsOverlay(fset *token.FileSet, paths []string, ov Overlay, diags *diag.List) []*ast.File {
	var files []string
	for _, p := range paths {
		if _, ok := ov.lookup(p); ok {
			files = append(files, p)
			continue
		}
		st, err := os.Stat(p)
		if err != nil {
			diags.Add(token.Position{Filename: p}, diag.Syntax, err.Error())
			continue
		}
		if st.IsDir() {
			names, err := gofiles.List(p, true)
			if err != nil {
				diags.Add(token.Position{Filename: p}, diag.Syntax, err.Error())
				continue
			}
			files = append(files, names...)
		} else {
			files = append(files, p)
		}
	}
	sort.Strings(files)
	var out []*ast.File
	for _, name := range files {
		src, err := ov.ReadFile(name)
		if err != nil {
			diags.Add(token.Position{Filename: name}, diag.Syntax, err.Error())
			continue
		}
		if f := ParseSource(fset, name, src, diags); f != nil {
			out = append(out, f)
		}
	}
	return out
}
