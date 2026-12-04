package types

import (
	"go/ast"

	"gbc/internal/diag"
)

// Struct embedding (M19, docs/design/0021-embedding.md). An embedded field
// T, *T (an owning box) or I (an interface) is an ordinary field named
// after its type; its fields and methods are promoted. A selector x.f that
// names a promoted field or method is rewritten in the AST to the explicit
// path x.T.f (so the borrow checker sees a borrow of x.T only), and
// interface method tables call promoted methods through generated
// receiver adjustments.

// embeddedName returns the field name of an embedded field type
// expression (T, *T, pkg.T, *pkg.T), or "" if it is not one.
func embeddedName(e ast.Expr) string {
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.IndexExpr: // a borrowing struct with lifetime arguments
		return embeddedName(e.X)
	case *ast.IndexListExpr:
		return embeddedName(e.X)
	}
	return ""
}

// embedTarget is the type whose fields and methods an embedded field of
// type ft promotes: a named struct or interface, through one box.
func embedTarget(ft *Type) *Type {
	if ft.Kind == Box {
		return ft.Elem
	}
	return ft
}

// checkEmbedded validates the type of an embedded field: a type name, a
// box of a named non-interface type, or a predeclared basic type or a box
// of one (int, *string; docs/design/0024-go-compat-gaps.md decision 5),
// which promotes nothing.
func (c *checker) checkEmbedded(f *ast.Field, ft *Type) bool {
	if ft.Kind == Invalid {
		return false
	}
	t := embedTarget(ft)
	if IsBasic(t) && t.Kind != Named {
		return true
	}
	if t.Kind != Named || (ft.Kind == Box && IsIface(t)) {
		c.errorf(f.Type.Pos(), diag.Type, "embedded field type %s must be a type name T, a box *T of a named non-interface type, a basic type, or an interface name", ft)
		return false
	}
	return true
}

// embedPath finds the embedded fields through which name (a field or
// method) is promoted in t: the indices of the embedded fields from t to
// the type declaring it. ok is false when name is not promoted; ambiguous
// reports two candidates at the shallowest depth.
func embedPath(t *Type, name string) (path []int, ok, ambiguous bool) {
	type node struct {
		t    *Type
		path []int
	}
	level := []node{{t: t}}
	seen := map[*TypeName]bool{}
	if t.Kind == Named {
		seen[t.Name] = true
	}
	for depth := 0; depth < 16 && len(level) > 0; depth++ {
		var next []node
		var found []node
		for _, n := range level {
			st := StructOf(n.t)
			if st == nil {
				continue
			}
			for i, f := range st.Fields {
				if !f.Embedded {
					continue
				}
				et := embedTarget(f.Type)
				p := append(append([]int(nil), n.path...), i)
				if hasMember(et, name) {
					found = append(found, node{et, p})
					continue
				}
				if et.Kind == Named && !seen[et.Name] {
					seen[et.Name] = true
					next = append(next, node{et, p})
				}
			}
		}
		if len(found) == 1 {
			return found[0].path, true, false
		}
		if len(found) > 1 {
			return nil, false, true
		}
		level = next
	}
	return nil, false, false
}

// hasMember reports whether t itself declares a field or method name.
func hasMember(t *Type, name string) bool {
	if st := StructOf(t); st != nil && st.FieldIndex(name) >= 0 {
		return true
	}
	if IsIface(t) && t.MethodIndex(name) >= 0 {
		return true
	}
	if t.Kind == Named && t.Name.Methods != nil {
		if _, ok := t.Name.Methods[name]; ok {
			return true
		}
	}
	return false
}

// Promoted describes a method of a struct type promoted from an embedded
// field.
type Promoted struct {
	Path  []int // embedded field indices from the outer struct
	Func  *Func // a concrete method (nil for an interface method)
	Iface *Type // the embedded interface type (Func == nil)
	Index int   // the method's index in Under(Iface).Methods
	Recv  *Type // the embedded type declaring the method
}

// PromotedMethod finds method name of t promoted from an embedded field
// (t's own methods and fields take precedence; nil if there is none).
func PromotedMethod(t *Type, name string) *Promoted {
	if t.Kind != Named || hasMember(t, name) {
		return nil
	}
	path, ok, _ := embedPath(t, name)
	if !ok {
		return nil
	}
	cur := t
	for _, i := range path {
		cur = embedTarget(StructOf(cur).Fields[i].Type)
	}
	if IsIface(cur) {
		i := cur.MethodIndex(name)
		if i < 0 {
			// found as a method declared on the named interface type,
			// which is an error reported at the declaration
			return nil
		}
		return &Promoted{Path: path, Iface: cur, Index: i, Recv: cur}
	}
	if cur.Kind == Named && cur.Name.Methods != nil {
		if f, ok := cur.Name.Methods[name]; ok {
			return &Promoted{Path: path, Func: f, Recv: cur}
		}
	}
	return nil // a promoted field
}

// promote rewrites e (x.name, where x has type x.Type and declares no
// field or method name) to the explicit path through embedded fields, and
// returns the type of the new e.X. ok is false if name is not promoted;
// the result is then invalid if an error was reported (ambiguity).
func (c *checker) promote(e *ast.SelectorExpr, x TV) (TV, bool) {
	t, n, _ := derefAll(x.Type)
	if hasMember(t, e.Sel.Name) {
		return x, false
	}
	path, ok, amb := embedPath(t, e.Sel.Name)
	if amb {
		c.errorf(e.Sel.Pos(), diag.Type, "ambiguous selector %s", exprStr(e))
		return invalid, false
	}
	if !ok {
		return x, false
	}
	cur, curTV := e.X, x
	mode := x.Mode
	if n > 0 {
		mode = Variable
	}
	for _, i := range path {
		ct, k, _ := derefAll(curTV.Type)
		if k > 0 {
			mode = Variable
		}
		f := StructOf(ct).Fields[i]
		// As in Go, an exported field or method is promoted through an
		// unexported embedded field of another package's type.
		if ct.Kind == Named && c.foreign(ct.Name.Pkg, f.Name) && !IsExported(e.Sel.Name) {
			c.errorf(e.Sel.Pos(), diag.Type, "%s undefined (embedded field %s of %s is not exported)", exprStr(e), f.Name, ct)
			return invalid, false
		}
		sel := &ast.SelectorExpr{X: cur, Sel: &ast.Ident{NamePos: e.Sel.Pos(), Name: f.Name}}
		if c.promoted == nil {
			c.promoted = map[*ast.SelectorExpr]bool{}
		}
		c.promoted[sel] = true
		if mode != Variable {
			mode = Value
		}
		tv := TV{Mode: mode, Type: f.Type}
		c.info.Fields[sel] = i
		c.info.Types[sel] = tv
		c.info.Types[sel.Sel] = tv
		cur, curTV = sel, tv
	}
	e.X = cur
	return curTV, true
}
