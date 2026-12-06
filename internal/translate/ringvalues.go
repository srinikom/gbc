package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// ringMovers are the Ring methods that consume the ring.
var ringMovers = map[string]bool{"Next": true, "Prev": true, "Move": true, "Link": true}

// isRingType reports whether ty is container/ring's Ring or *Ring.
func isRingType(ty types.Type) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	return isStdNamed(ty, "container/ring", "Ring")
}

// genRingValues rewrites one file's uses of container/ring (0067
// decision 9): the Ring value owns the ring and a cursor, so r.Value is
// r.Value() (ref[any]), r.ValueMut() when written through, r.Value = x
// is r.SetValue(x); r == nil is r.IsNil(); a nil *ring.Ring is
// ring.New(0). Next, Prev, Move and Link consume the ring (GBC's
// signatures), so a second pointer into one ring is a use of a moved
// value.
func (t *translator) genRingValues(f *ast.File) {
	q := ""
	for _, is := range f.Imports {
		if is.Path.Value == `"container/ring"` {
			q = "ring"
			if is.Name != nil {
				q = is.Name.Name
			}
		}
	}
	if q == "" || q == "_" || q == "." {
		return
	}
	isRingPtr := func(ty types.Type) bool {
		_, ok := ty.(*types.Pointer)
		return ok && isRingType(ty)
	}
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			if n.Op != token.EQL && n.Op != token.NEQ {
				return true
			}
			x, y := n.X, n.Y
			if isNilIdent(t, x) {
				x, y = y, x
			}
			if !isNilIdent(t, y) || !isRingPtr(t.typeOf(x)) {
				return true
			}
			if n.Op == token.NEQ {
				t.wrapNode(n, "!", "", lvAdapt)
			}
			if y == n.Y {
				t.replaceRange(x.End(), n.End(), ".IsNil()")
			} else {
				t.replaceRange(n.Pos(), x.Pos(), "")
				t.wrapNode(x, "", ".IsNil()", lvClone+1)
			}
			ast.Inspect(x, visit)
			return false
		case *ast.Ident:
			if n.Name == "nil" && isNilIdent(t, n) {
				if ty := t.contextType(n); ty != nil && isRingPtr(ty) {
					t.replaceNode(n, q+".New(0)")
				}
			}
		case *ast.AssignStmt:
			if len(n.Lhs) == 1 && len(n.Rhs) == 1 && n.Tok == token.ASSIGN {
				// x.f = x.f.Next() with x.f a place behind a reference:
				// the cursor move takes the ring out and puts it back
				if c, ok := unparen(n.Rhs[0]).(*ast.CallExpr); ok {
					if se, ok := unparen(c.Fun).(*ast.SelectorExpr); ok && isRingType(t.typeOf(se.X)) && ringMovers[se.Sel.Name] {
						if _, field := unparen(se.X).(*ast.SelectorExpr); field && t.srcOf(se.X) == t.srcOf(n.Lhs[0]) {
							t.wrapNode(se.X, "take(", ")", lvClone+1)
						}
					}
				}
				if se, ok := unparen(n.Lhs[0]).(*ast.SelectorExpr); ok && se.Sel.Name == "Value" && isRingType(t.typeOf(se.X)) {
					t.replaceRange(se.Sel.Pos(), n.Rhs[0].Pos(), "SetValue(")
					t.wrapNode(n.Rhs[0], "", ")", lvClone+1)
					ast.Inspect(se.X, visit)
					ast.Inspect(n.Rhs[0], visit)
					return false
				}
			}
		case *ast.SelectorExpr:
			if n.Sel.Name != "Value" || !isRingType(t.typeOf(n.X)) {
				return true
			}
			if _, ok := t.info.Selections[n]; !ok {
				return true
			}
			acc := "Value()"
			if t.listValueWritten(n) {
				acc = "ValueMut()"
			}
			t.replaceNode(n.Sel, acc)
			ast.Inspect(n.X, visit)
			return false
		}
		return true
	}
	ast.Inspect(f, visit)
}
