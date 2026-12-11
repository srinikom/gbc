package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFreshGlobalsStateless: every freshGlobals entry is a library
// variable initialized with &T{} where T is an empty struct, and its
// constructor returns &T{} too (stdlib/gosrc), so the fresh value is
// equivalent to the global (docs/design/0074-globals-written-after-
// start.md decision 5 (a)).
func TestFreshGlobalsStateless(t *testing.T) {
	for key, ctor := range freshGlobals {
		i := strings.LastIndex(key, ".")
		path, name := key[:i], key[i+1:]
		dir := filepath.Join("..", "..", "stdlib", "gosrc", filepath.FromSlash(path))
		ents, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		structs := map[string]*ast.StructType{}
		var init, ret ast.Expr
		for _, e := range ents {
			if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.GenDecl:
					for _, sp := range d.Specs {
						switch sp := sp.(type) {
						case *ast.TypeSpec:
							if st, ok := sp.Type.(*ast.StructType); ok {
								structs[sp.Name.Name] = st
							}
						case *ast.ValueSpec:
							for j, n := range sp.Names {
								if n.Name == name && j < len(sp.Values) {
									init = sp.Values[j]
								}
							}
						}
					}
				case *ast.FuncDecl:
					if d.Recv == nil && d.Name.Name == ctor && d.Body != nil && len(d.Body.List) == 1 {
						if r, ok := d.Body.List[0].(*ast.ReturnStmt); ok && len(r.Results) == 1 {
							ret = r.Results[0]
						}
					}
				}
			}
		}
		emptyAddr := func(e ast.Expr) string {
			// &T{} or T{} (io.Discard is discard{})
			if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
				e = u.X
			}
			cl, ok := e.(*ast.CompositeLit)
			if !ok || len(cl.Elts) != 0 {
				return ""
			}
			id, ok := cl.Type.(*ast.Ident)
			if !ok {
				return ""
			}
			if st := structs[id.Name]; st == nil || st.Fields.NumFields() != 0 {
				return ""
			}
			return id.Name
		}
		if init == nil || emptyAddr(init) == "" {
			t.Errorf("%s: not initialized with &T{} or T{} of an empty struct T", key)
			continue
		}
		if ret == nil || emptyAddr(ret) != emptyAddr(init) {
			t.Errorf("%s: %s does not return &%s{}", key, ctor, emptyAddr(init))
		}
	}
}
