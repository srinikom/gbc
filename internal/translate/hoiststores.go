package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Maybe-owned fields, statically (docs/design/0052-owning-struct-fields.md
// decision 4a): an owned value (make, append, a literal, new) stored into
// a borrowing field while a struct value that stays in its function is
// built (x := &S{f: make(...)}, x := S{f: make(...)}) is hoisted into a
// temporary declared before the statement, and the field borrows it
// (f: mut(_t1[:])). The temporary lives in the enclosing block, which the
// struct's variable does not outlive; the checker verifies it.

// genHoists hoists the owning stores of file f's borrowing structs.
func (t *translator) genHoists(f *ast.File) {
	fi := t.fileIndex(f.Pos())
	for _, obj := range t.sortedBorrowStructs() {
		bs := t.borrowStructs[obj]
		for _, h := range bs.hoists {
			if t.fileIndex(h.e.Pos()) == fi {
				t.adaptHoisted(h.e)
			}
		}
	}
}

// hoistableStore reports whether v, an owning store into a field of bs,
// can be hoisted: v is an element of a literal of S that initializes a
// local (x := S{...} or x := &S{...}) used only through fields, methods
// and arguments, v has no calls but make/new/len/cap, and the elements
// before it have no calls (hoisting v evaluates it first).
func (t *translator) hoistableStore(v ast.Expr, bs *borrowStruct) bool {
	kv, ok := t.parent[v].(*ast.KeyValueExpr)
	if !ok || kv.Value != v {
		return false
	}
	cl, ok := t.parent[kv].(*ast.CompositeLit)
	if !ok {
		return false
	}
	if n, ok := t.typeOf(cl).(*types.Named); !ok || n.Obj() != bs.obj {
		return false
	}
	var at ast.Node = cl
	if u, ok := t.parent[cl].(*ast.UnaryExpr); ok && u.Op == token.AND {
		at = u
	}
	as, ok := t.parent[at].(*ast.AssignStmt)
	if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return false
	}
	id, _ := as.Lhs[0].(*ast.Ident)
	x, _ := t.info.Defs[id].(*types.Var)
	if x == nil || !t.staysLocal(x) {
		return false
	}
	if !t.callFree(v) {
		return false
	}
	for _, el := range cl.Elts {
		if el == ast.Expr(kv) {
			break
		}
		if !t.callFree(el) {
			return false
		}
	}
	return true
}

// staysLocal reports whether every use of local x is x.f, x.M(...), an
// argument (x, or &x) of a call, or x = ... is never written.
func (t *translator) staysLocal(x *types.Var) bool {
	for _, u := range t.uses[x] {
		var n ast.Node = u
		if p, ok := t.parent[n].(*ast.UnaryExpr); ok && p.Op == token.AND {
			n = p
		}
		switch p := t.parent[n].(type) {
		case *ast.SelectorExpr:
			if p.X != n {
				return false
			}
		case *ast.CallExpr:
			isArg := false
			for _, a := range p.Args {
				isArg = isArg || a == n
			}
			if !isArg {
				return false
			}
		default:
			return false
		}
		for q := t.parent[u]; q != nil; q = t.parent[q] {
			if _, top := q.(*ast.FuncDecl); top {
				break
			}
			switch q.(type) {
			case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
				return false
			}
		}
	}
	return true
}

// adaptHoisted hoists the owned value v stored into a borrowing field
// into a temporary (_t1 := make(...)); adaptStore then makes the field
// borrow it.
func (t *translator) adaptHoisted(v ast.Expr) {
	if u, ok := unparen(v).(*ast.UnaryExpr); ok && u.Op == token.AND {
		v = u.X
	}
	if t.hoist(v) != "" {
		t.hoisted[v] = true
	}
}

// adaptHoistedStore makes a field borrow the temporary of a hoisted
// store v (mode m): _t1[:], mut(_t1[:]), &_t1, mut(_t1). The edits wrap
// the hoisted range from outside, so they stay at the field.
func (t *translator) adaptHoistedStore(v ast.Expr, m mode) bool {
	if u, ok := unparen(v).(*ast.UnaryExpr); ok && u.Op == token.AND && t.hoisted[u.X] {
		if m == mMut {
			t.replaceRange(u.Pos(), u.X.Pos(), "mut(")
			t.wrapNode(u, "", ")", lvClone)
		}
		return true
	}
	if !t.hoisted[v] {
		return false
	}
	switch m {
	case mMutView:
		t.wrapNode(v, "mut(", "[:])", lvClone)
	case mView:
		t.wrapNode(v, "", "[:]", lvClone)
	}
	return true
}

// callFree reports whether e calls nothing but make, new, len and cap.
func (t *translator) callFree(e ast.Node) bool {
	ok := true
	ast.Inspect(e, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			return ok
		}
		if id, isID := unparen(call.Fun).(*ast.Ident); isID {
			if b, isB := t.info.Uses[id].(*types.Builtin); isB && strings.Contains(" make new len cap ", " "+b.Name()+" ") {
				return ok
			}
		}
		if tv, has := t.info.Types[call.Fun]; has && tv.IsType() {
			return ok // a conversion
		}
		ok = false
		return false
	})
	return ok
}

// sortedBorrowStructs returns the borrowing structs in source order.
func (t *translator) sortedBorrowStructs() []*types.TypeName {
	var objs []*types.TypeName
	for obj := range t.borrowStructs {
		objs = append(objs, obj)
	}
	sort.Slice(objs, func(i, j int) bool { return objs[i].Pos() < objs[j].Pos() })
	return objs
}

// aliasFieldsOK reports whether S, declared as type S T, can be written
// with T's field list: T is a non-generic struct type declared in S's
// file without embedded fields, and no conversion between S and T (or
// their pointers) is written in the package.
func (t *translator) aliasFieldsOK(bs *borrowStruct) bool {
	id, ok := bs.spec.Type.(*ast.Ident)
	if !ok || bs.spec.TypeParams != nil {
		return false
	}
	tn, _ := t.info.Uses[id].(*types.TypeName)
	if tn == nil || tn.Pkg() != bs.obj.Pkg() || t.fileIndex(tn.Pos()) != t.fileIndex(bs.spec.Pos()) {
		return false
	}
	nt, _ := tn.Type().(*types.Named)
	if nt == nil || nt.TypeParams() != nil {
		return false
	}
	st, _ := nt.Underlying().(*types.Struct)
	if st == nil {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Embedded() {
			return false
		}
	}
	base := func(ty types.Type) types.Object {
		if p, ok := ty.(*types.Pointer); ok {
			ty = p.Elem()
		}
		if n, ok := ty.(*types.Named); ok {
			return n.Obj()
		}
		return nil
	}
	conv := false
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || conv || len(call.Args) != 1 {
				return !conv
			}
			tv, ok := t.info.Types[call.Fun]
			if !ok || !tv.IsType() {
				return true
			}
			from, to := base(t.typeOf(call.Args[0])), base(tv.Type)
			if from != to && (from == tn || from == bs.obj) && (to == tn || to == bs.obj) {
				conv = true
			}
			return !conv
		})
	}
	return !conv
}

// aliasStructText is S's field list for type S T (aliasFieldsOK), with
// S's borrowing fields.
func (t *translator) aliasStructText(bs *borrowStruct) string {
	st := bs.obj.Type().Underlying().(*types.Struct)
	var b strings.Builder
	b.WriteString("struct {")
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		ty := t.gbcType(f.Type())
		if m, isB := bs.fields[i]; isB {
			ty = t.borrowFieldType(bs, i, m, f.Type())
		}
		if i > 0 {
			b.WriteString(";")
		}
		b.WriteString(" " + f.Name() + " " + ty)
	}
	b.WriteString(" }")
	return b.String()
}

// borrowFieldType is the GBC type of borrowing field i of bs (mode m,
// Go type ty): view/mutview or ref/mut with the field's lifetime.
func (t *translator) borrowFieldType(bs *borrowStruct, i int, m mode, ty types.Type) string {
	life := t.fieldLife(bs.obj, i)
	switch u := ty.Underlying().(type) {
	case *types.Slice:
		w := "view[" + t.gbcType(u.Elem()) + ", " + life + "]"
		if bs.maybe[i] {
			w = "maybe[" + t.gbcType(u.Elem()) + ", " + life + "]" // 0052 decision 4b
		}
		if m == mMutView {
			w = "mut" + w
		}
		return w
	case *types.Pointer:
		if m == mMut {
			return "mut[" + t.gbcType(u.Elem()) + ", " + life + "]"
		}
		return "ref[" + t.gbcType(u.Elem()) + ", " + life + "]"
	case *types.Interface:
		if m == mMut {
			return "mut[" + t.gbcType(ty) + ", " + life + "]"
		}
		return "ref[" + t.gbcType(ty) + ", " + life + "]"
	}
	return t.gbcType(ty)
}
