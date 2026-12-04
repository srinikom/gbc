package translate

import (
	"go/ast"
	"go/token"
	"strconv"
)

// Input language detection (docs/design/0040-go-source-mode.md, M47 T1).
//
// Go is GBC's input language. Until M53 retires it, a package written in
// GBC syntax is still accepted without a build tag; this decides which of
// the two a package is, from its syntax alone:
//
//   - GBC, if a file uses a name GBC predeclares and Go does not (ref,
//     mut, view, clone, mutex, rc, ...) without the package declaring it,
//     or takes the address of a function literal or a basic literal
//     (&func(){...}, &"lit"), which Go rejects;
//   - Go otherwise.
//
// A package detected as Go whose Go type check then fails is compiled as
// GBC (the driver's fallback, for GBC programs that use only Go syntax
// but GBC library signatures, such as strconv.Atoi(&s)). -lang=go|gbc
// skips detection; the fixture harness detects without the fallback
// (gosrc.Detect, M53 T6).

// Lang is a package's input language.
type Lang int

const (
	LangGo Lang = iota
	LangGBC
)

func (l Lang) String() string {
	if l == LangGBC {
		return "gbc"
	}
	return "go"
}

// gbcOnlyNames are GBC's predeclared identifiers that Go does not have
// (internal/types universe, plus the lifetime constraint).
var gbcOnlyNames = map[string]bool{
	"ref": true, "mut": true, "view": true, "mutview": true,
	"take": true, "clone": true, "split": true,
	"mutex": true, "rwmutex": true, "cell": true, "rc": true, "arc": true, "weak": true,
	"copyable": true, "cloneable": true, "lifetime": true,
}

// DetectLang reports the input language of one package's files and, for
// GBC, the position of the first GBC-only construct (for diagnostics and
// -explain). The files must be parsed with object resolution (parser
// mode without parser.SkipObjectResolution), so that locally declared
// names are resolved and only free identifiers remain in
// ast.File.Unresolved.
func DetectLang(files []*ast.File) (Lang, token.Pos) {
	declared := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					declared[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						declared[s.Name.Name] = true
					case *ast.ValueSpec:
						for _, n := range s.Names {
							declared[n.Name] = true
						}
					}
				}
			}
		}
	}
	first := token.NoPos
	note := func(p token.Pos) {
		if first == token.NoPos || p < first {
			first = p
		}
	}
	for _, f := range files {
		imported := map[string]bool{}
		for _, s := range f.Imports {
			if s.Name != nil {
				imported[s.Name.Name] = true
			} else if p, err := strconv.Unquote(s.Path.Value); err == nil {
				imported[lastElem(p)] = true
			}
		}
		for _, id := range f.Unresolved {
			if gbcOnlyNames[id.Name] && !declared[id.Name] && !imported[id.Name] {
				note(id.Pos())
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND {
				switch ast.Unparen(u.X).(type) {
				case *ast.FuncLit, *ast.BasicLit:
					note(u.Pos())
				}
			}
			return true
		})
	}
	if first != token.NoPos {
		return LangGBC, first
	}
	return LangGo, token.NoPos
}

func lastElem(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}
