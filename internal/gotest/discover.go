// Package gotest implements gbc test (M52, docs/design/0040-go-source-mode.md
// "gbc test"): it finds a package's tests, builds them with a generated
// runner, runs the binary and reports like go test.
package gotest

import (
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gbc/internal/gofiles"
)

// Func is a test, benchmark, fuzz target or example function.
type Func struct {
	Name string
	Pos  token.Position
	// External: declared in the external test package (package x_test).
	External bool
	// Examples: Run is set when the example has an output comment
	// ("// Output:" or "// Unordered output:", possibly empty), which
	// gives Output; go test compiles the others without running them.
	Run       bool
	Output    string
	Unordered bool
}

// Package is a package's test files and the functions in them.
type Package struct {
	Dir  string
	Name string // the package's name (from its non-test files)
	// Internal and External are the _test.go files go test compiles
	// (gofiles.Tests), without the gbc tag. GBCInternal and GBCExternal
	// are those of a gbc build: gbc-tagged files replace their !gbc
	// twins.
	Internal, External       []string
	GBCInternal, GBCExternal []string
	// The functions go test runs, in go test's order (internal files
	// first, then external, each in file and declaration order), from
	// the Go files; GBCTests, GBCBenchmarks and GBCFuzz from the gbc
	// build's files.
	Tests, Benchmarks, Fuzz, Examples []Func
	GBCTests, GBCBenchmarks, GBCFuzz  []Func
	TestMain                          *Func
}

// Discover reads the test files of the package in dir. An error is a
// package go test would also reject (a test file in another package, a
// test function with the wrong signature).
func Discover(dir string) (*Package, error) {
	names, err := gofiles.List(dir, false)
	if err != nil {
		return nil, err
	}
	p := &Package{Dir: dir}
	fset := token.NewFileSet()
	if len(names) > 0 {
		f, err := parser.ParseFile(fset, names[0], nil, parser.PackageClauseOnly)
		if err != nil {
			return nil, err
		}
		p.Name = f.Name.Name
	}
	if p.Name == "" {
		// a directory of test files only: go test names it after the
		// first (an external test file's name without _test)
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		ctx := gofiles.Context(false)
		for _, e := range ents {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, "_test.go") {
				continue
			}
			if ok, _ := ctx.MatchFile(dir, n); !ok {
				continue
			}
			if f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.PackageClauseOnly); err == nil {
				p.Name = strings.TrimSuffix(f.Name.Name, "_test")
				break
			}
		}
	}
	if p.Internal, p.External, err = gofiles.Tests(dir, p.Name, false); err != nil {
		return nil, err
	}
	if p.GBCInternal, p.GBCExternal, err = gofiles.Tests(dir, p.Name, true); err != nil {
		return nil, err
	}
	scan := func(files []string, external, gbc bool) error {
		for _, n := range files {
			f, err := parser.ParseFile(fset, n, nil, parser.SkipObjectResolution|parser.ParseComments)
			if err != nil {
				return err
			}
			testing := importName(f, "testing")
			outputs := map[string]*doc.Example{}
			for _, ex := range doc.Examples(f) {
				outputs["Example"+ex.Name] = ex
			}
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Recv != nil {
					continue
				}
				name := fd.Name.Name
				fn := Func{Name: name, Pos: fset.Position(fd.Name.Pos()), External: external}
				switch {
				case name == "TestMain" && isParamOf(fd, testing, "M"):
					if !gbc {
						fm := fn
						p.TestMain = &fm
					}
				case isTestName(name, "Test"):
					if !isParamOf(fd, testing, "T") {
						return fmt.Errorf("%s: wrong signature for %s, must be: func %s(t *testing.T)", fn.Pos, name, name)
					}
					if gbc {
						p.GBCTests = append(p.GBCTests, fn)
					} else {
						p.Tests = append(p.Tests, fn)
					}
				case isTestName(name, "Benchmark"):
					if !isParamOf(fd, testing, "B") {
						return fmt.Errorf("%s: wrong signature for %s, must be: func %s(b *testing.B)", fn.Pos, name, name)
					}
					if gbc {
						p.GBCBenchmarks = append(p.GBCBenchmarks, fn)
					} else {
						p.Benchmarks = append(p.Benchmarks, fn)
					}
				case isTestName(name, "Fuzz"):
					if !isParamOf(fd, testing, "F") {
						return fmt.Errorf("%s: wrong signature for %s, must be: func %s(f *testing.F)", fn.Pos, name, name)
					}
					if gbc {
						p.GBCFuzz = append(p.GBCFuzz, fn)
					} else {
						p.Fuzz = append(p.Fuzz, fn)
					}
				case gbc:
				case isTestName(name, "Example"):
					if fd.Type.Params.NumFields() != 0 || fd.Type.Results.NumFields() != 0 || fd.Type.TypeParams != nil {
						return fmt.Errorf("%s: %s should be niladic", fn.Pos, name)
					}
					if ex := outputs[name]; ex != nil && (ex.Output != "" || ex.EmptyOutput) {
						fn.Run, fn.Output, fn.Unordered = true, ex.Output, ex.Unordered
					}
					p.Examples = append(p.Examples, fn)
				}
			}
		}
		return nil
	}
	for _, g := range []struct {
		files         []string
		external, gbc bool
	}{{p.Internal, false, false}, {p.External, true, false}, {p.GBCInternal, false, true}, {p.GBCExternal, true, true}} {
		if err := scan(g.files, g.external, g.gbc); err != nil {
			return nil, err
		}
	}
	for _, fs := range [][]Func{p.Tests, p.GBCTests, p.Benchmarks, p.GBCBenchmarks, p.Fuzz, p.GBCFuzz, p.Examples} {
		sort.SliceStable(fs, func(i, j int) bool { return !fs[i].External && fs[j].External })
	}
	return p, nil
}

// HasTests reports whether the package has any test file.
func (p *Package) HasTests() bool {
	return len(p.Internal)+len(p.External)+len(p.GBCInternal)+len(p.GBCExternal) > 0
}

// isTestName reports whether name is prefix followed by nothing or by a
// character that is not a lower-case letter (go test's rule: TestX and
// Test_x are tests, Testx is not).
func isTestName(name, prefix string) bool {
	if len(name) < len(prefix) || name[:len(prefix)] != prefix {
		return false
	}
	if len(name) == len(prefix) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(name[len(prefix):])
	return !unicode.IsLower(r)
}

// isParamOf reports whether fd has one parameter of type *testing.<typ>
// (or, in a GBC file, mut[testing.<typ>]) and no results or type
// parameters.
func isParamOf(fd *ast.FuncDecl, testing, typ string) bool {
	ft := fd.Type
	if ft.TypeParams != nil || ft.Results.NumFields() != 0 || ft.Params.NumFields() != 1 {
		return false
	}
	t := ft.Params.List[0].Type
	switch x := t.(type) {
	case *ast.StarExpr:
		t = x.X
	case *ast.IndexExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Name == "mut" {
			t = x.Index
		} else {
			return false
		}
	default:
		return false
	}
	se, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := se.X.(*ast.Ident)
	return ok && testing != "" && id.Name == testing && se.Sel.Name == typ
}

// importName returns the name a file imports package path under ("" if
// it does not import it).
func importName(f *ast.File, path string) string {
	for _, s := range f.Imports {
		if p, _ := strconv.Unquote(s.Path.Value); p == path {
			if s.Name != nil {
				return s.Name.Name
			}
			return path[len(path)-len(lastElem(path)):]
		}
	}
	return ""
}

func lastElem(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}
