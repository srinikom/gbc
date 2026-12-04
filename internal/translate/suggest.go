package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"regexp"
)

// Directive suggestions in diagnostics (M48 T4, docs/design/0040-go-
// source-mode.md decision 3): a diagnostic that a //gbc: directive
// resolves names the directive and the line to put it above, as
// "add //gbc:NAME args above line N" (or "above FILE:N" in another
// file; a type's directive: "above type T (line N)").
// TestSuggestionsResolve applies each fixture's suggestion and checks
// that the program then translates.

// above names the line a directive goes above, relative to the
// diagnostic's file.
func above(at, diag token.Position) string {
	if at.Filename == diag.Filename {
		return fmt.Sprintf("above line %d", at.Line)
	}
	return fmt.Sprintf("above %s:%d", filepath.Base(at.Filename), at.Line)
}

// lineRef names a line relative to the diagnostic's file: "line N" or
// "FILE:N".
func lineRef(at, diag token.Position) string {
	if at.Filename == diag.Filename {
		return fmt.Sprintf("line %d", at.Line)
	}
	return fmt.Sprintf("%s:%d", filepath.Base(at.Filename), at.Line)
}

// sharedType returns the named type a pointer type points to when it is
// declared in a translated package (so //gbc:shared can be put on it).
func (t *translator) sharedType(ty types.Type) *types.TypeName {
	p, ok := ty.Underlying().(*types.Pointer)
	if !ok {
		return nil
	}
	n, ok := types.Unalias(p.Elem()).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return nil
	}
	for _, f := range t.files {
		if t.fset.Position(f.Pos()).Filename == t.fset.Position(n.Obj().Pos()).Filename {
			if _, isStruct := n.Underlying().(*types.Struct); isStruct {
				return n.Obj()
			}
		}
	}
	return nil
}

// resultBorrowsHint suggests //gbc:result borrows(x) for a return
// statement at pos whose result points into parameter or receiver x.
func (t *translator) resultBorrowsHint(pos token.Pos) string {
	var fd *ast.FuncDecl
	var ret *ast.ReturnStmt
	for _, f := range t.files {
		if f.Pos() > pos || pos > f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil || n.Pos() > pos || pos >= n.End() {
				return false
			}
			switch n := n.(type) {
			case *ast.FuncDecl:
				fd = n
			case *ast.FuncLit:
				fd = nil // a literal's return is not the declaration's
			case *ast.ReturnStmt:
				ret = n
			}
			return true
		})
	}
	if fd == nil || ret == nil || len(ret.Results) != 1 {
		return ""
	}
	root := rootIdent(ret.Results[0])
	if root == nil {
		return ""
	}
	var params []*ast.Field
	if fd.Recv != nil {
		params = append(params, fd.Recv.List...)
	}
	params = append(params, fd.Type.Params.List...)
	for _, f := range params {
		for _, n := range f.Names {
			if n.Name == root.Name {
				return fmt.Sprintf("add //gbc:result borrows(%s) %s to return a borrow of %s", n.Name, above(t.fset.Position(fd.Pos()), t.fset.Position(pos)), n.Name)
			}
		}
	}
	return ""
}

// rootIdent is the variable an expression such as &x.f[i] or x[a:b]
// reaches into.
func rootIdent(e ast.Expr) *ast.Ident {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x
		case *ast.UnaryExpr:
			if x.Op != token.AND {
				return nil
			}
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			return nil
		}
	}
}

var unsupportedRe = regexp.MustCompile(`^(?:(\w+\.\w+) is not supported|undefined: (\w+\.\w+))`)

// unsupportedHint suggests //gbc:unsupported for a library feature GBC
// lacks, used in a function other than main or init: if the program
// never calls that function, the directive lets the rest compile (T16).
func (t *translator) unsupportedHint(pos token.Pos, msg string) string {
	m := unsupportedRe.FindStringSubmatch(msg)
	if m == nil {
		return ""
	}
	what := m[1] + m[2]
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || pos < fd.Pos() || pos >= fd.End() {
				continue
			}
			if fd.Recv == nil && (fd.Name.Name == "main" || fd.Name.Name == "init") {
				return ""
			}
			return fmt.Sprintf("if the program never calls %s, add //gbc:unsupported %q %s", fd.Name.Name, "uses "+what, above(t.fset.Position(fd.Pos()), t.fset.Position(pos)))
		}
	}
	return ""
}
