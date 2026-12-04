package translate

import (
	"go/ast"
	"go/types"
	"strings"
)

// //gbc:drop on a Drop method (M53 T2, proposal P3;
// docs/design/0040-go-source-mode.md "//gbc:drop"). A method named Drop
// is GBC's destructor: it runs when the value is destroyed, which Go
// never does. A Go file must acknowledge that with //gbc:drop; without
// it the method is an error (rename it, or add the directive). The
// directive is a divergence (-explain lists it). A !gbc Go twin is not
// checked: its gbc-tagged twin is what GBC compiles.

// planDrops runs after planPins (it pins Drop's receiver mutable).
func (t *translator) planDrops() {
	marked := map[*ast.FuncDecl]int{}
	for i, d := range t.directives {
		if fd, ok := d.Node.(*ast.FuncDecl); ok && d.Name == "drop" {
			marked[fd] = i
		}
	}
	for _, f := range t.files {
		if notGBCFile(f) {
			continue
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || fd.Name.Name != "Drop" {
				continue
			}
			i, ok := marked[fd]
			if !ok {
				t.errs = append(t.errs, Diag{Pos: t.fset.Position(fd.Pos()), Msg: "method Drop is GBC's destructor: it runs when the value is destroyed (at the end of its scope, on an early return, while a panic unwinds), where Go never calls it; add //gbc:drop above it to accept that, or rename the method",
					Fix: Fix{File: t.fset.Position(fd.Pos()).Filename, Line: t.fset.Position(fd.Pos()).Line, Directive: "//gbc:drop"}})
				continue
			}
			t.dirUsed[i] = true
			d := t.directives[i]
			if _, star := fd.Recv.List[0].Type.(*ast.StarExpr); !star {
				t.dirErrorf(d, "Drop needs a pointer receiver: it may change the value it destroys")
			} else if fd.Type.Params.NumFields() != 0 || fd.Type.Results.NumFields() != 0 {
				t.dirErrorf(d, "Drop must take no arguments and return nothing")
			} else if rf := fd.Recv.List[0]; len(rf.Names) > 0 {
				if v, _ := t.info.Defs[rf.Names[0]].(*types.Var); v != nil {
					t.pins[v] = mMut // GBC's destructor receives mut[T]
				}
			}
		}
	}
}

// notGBCFile: f is excluded from GBC builds (a //go:build constraint
// with !gbc: the Go twin of a gbc-tagged file).
func notGBCFile(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() >= f.Package {
			break
		}
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "//go:build ") && strings.Contains(c.Text, "!gbc") {
				return true
			}
		}
	}
	return false
}
