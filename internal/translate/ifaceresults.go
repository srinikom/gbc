package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Interface values of borrowing structs
// (docs/design/0052-owning-struct-fields.md decision 6).
//
// A declared function with a single result of a named interface type I
// (io.Reader, image.Image, any, error) that returns &S{...} for a
// borrowing struct S returns I[_] in GBC: an owned interface value whose
// dynamic value borrows, with the elided lifetime of 0008 (the result
// borrows the receiver and every reference argument). A local
// `var x I = &S{...}` is declared I[_] likewise. Everything else about
// the value is the checker's: it cannot become a lifetime-free I, be
// stored in a slice, map, channel or global, or be captured by a
// goroutine or an owning closure, and it keeps the borrowed data
// borrowed while it lives.

// ifaceBoxSite reports whether &S{...} (u) is returned as the single
// named-interface result of its declared function, or initializes a
// local `var x I = &S{...}` of a named interface type.
func (t *translator) ifaceBoxSite(u *ast.UnaryExpr) bool {
	switch p := t.parent[u].(type) {
	case *ast.ReturnStmt:
		fd := t.enclosingFunc(u)
		if fd == nil || len(p.Results) != 1 || t.insideFuncLit(u, fd) {
			return false
		}
		return t.ifaceResultField(fd) != nil
	case *ast.ValueSpec:
		return len(p.Names) == 1 && len(p.Values) == 1 && p.Type != nil && namedIfaceExpr(t, p.Type) && t.enclosingFunc(u) != nil
	}
	return false
}

// ifaceResultField is fd's single result field when its type is a named
// interface type.
func (t *translator) ifaceResultField(fd *ast.FuncDecl) *ast.Field {
	rs := fd.Type.Results
	if rs == nil || len(rs.List) != 1 || len(rs.List[0].Names) > 1 || fd.Body == nil {
		return nil
	}
	if !namedIfaceExpr(t, rs.List[0].Type) {
		return nil
	}
	return rs.List[0]
}

// namedIfaceExpr reports whether the type expression e names an
// interface type (I, pkg.I, any, error): the forms I[_] can be written
// for.
func namedIfaceExpr(t *translator, e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
	case *ast.SelectorExpr:
		if _, ok := x.X.(*ast.Ident); !ok {
			return false
		}
	default:
		return false
	}
	ty := t.typeOf(e)
	if ty == nil || !isIfaceType(ty) {
		return false
	}
	if n, ok := ty.(*types.Named); ok && n.TypeParams().Len() > 0 {
		return false
	}
	return true
}

// boxesBorrowing reports whether e is &S{...} of a borrowing struct.
func (t *translator) boxesBorrowing(e ast.Expr) bool {
	u, ok := unparen(e).(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return false
	}
	cl, ok := unparen(u.X).(*ast.CompositeLit)
	if !ok {
		return false
	}
	n, ok := t.typeOf(cl).(*types.Named)
	return ok && t.borrowStructs[n.Obj()] != nil
}

// genIfaceLifes writes I[_] for the results and locals that receive a
// box of a borrowing struct (after the borrowing structs are decided).
func (t *translator) genIfaceLifes(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			field := t.ifaceResultField(n)
			if field == nil {
				return true
			}
			found := t.resultDirs[n] != nil
			ast.Inspect(n.Body, func(x ast.Node) bool {
				switch r := x.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					if len(r.Results) == 1 && t.boxesBorrowing(r.Results[0]) {
						found = true
					}
				}
				return !found
			})
			if found {
				t.insertAt(field.Type.End(), "[_]")
			}
		case *ast.ValueSpec:
			if len(n.Names) == 1 && len(n.Values) == 1 && n.Type != nil && namedIfaceExpr(t, n.Type) && t.boxesBorrowing(n.Values[0]) && t.enclosingFunc(n) != nil {
				t.insertAt(n.Type.End(), "[_]")
			}
		}
		return true
	})
}
