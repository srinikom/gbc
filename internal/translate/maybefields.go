package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Maybe-owned fields (docs/design/0052-owning-struct-fields.md decision
// 4b, M68 T5): a slice field of a borrowing struct that is stored owned
// data (make, a literal, a dead owned local) and borrowed data (a
// sub-slice), where the owning stores could not be hoisted (decision 4a),
// becomes maybe[T, a] (read only) or mutmaybe[T, a] (written through).
// The checker verifies every use: writes through maybe, moves out of the
// field and values read from it outliving a reassignment are rejected.

// maybeFieldOK reports whether field fi of bs, given its owning stores,
// can be a maybe field: a slice of elements without references or
// destructors, declared alone, in a non-generic struct with its own field
// list, never appended to (a maybe field has no append).
func (t *translator) maybeFieldOK(bs *borrowStruct, fi int, owns []ast.Expr) bool {
	if bs.fields[fi] != mView && bs.fields[fi] != mMutView {
		return false
	}
	st, lit := bs.spec.Type.(*ast.StructType)
	if !lit || bs.spec.TypeParams != nil {
		return false
	}
	k := 0
	for _, fl := range st.Fields.List {
		n := len(fl.Names)
		if n == 0 {
			n = 1
		}
		if fi >= k && fi < k+n && n != 1 {
			return false
		}
		k += n
	}
	sl, ok := bs.obj.Type().Underlying().(*types.Struct).Field(fi).Type().Underlying().(*types.Slice)
	if !ok || !plainElem(sl.Elem()) {
		return false
	}
	for _, e := range owns {
		if call, ok := unparen(e).(*ast.CallExpr); ok {
			if id, ok := unparen(call.Fun).(*ast.Ident); ok && id.Name == "append" {
				return false
			}
		}
	}
	return true
}

// plainElem reports whether values of ty hold no references and need no
// destruction in GBC: booleans and numbers, and arrays of them.
func plainElem(ty types.Type) bool {
	switch u := ty.Underlying().(type) {
	case *types.Basic:
		return u.Info()&(types.IsBoolean|types.IsNumeric) != 0
	case *types.Array:
		return plainElem(u.Elem())
	}
	return false
}

// adaptMaybeStore writes a value stored into a maybe field: borrowed data
// becomes a view (mutable for mutmaybe), owned data moves in unchanged.
func (t *translator) adaptMaybeStore(v ast.Expr, m mode) {
	if t.storeKind(v, m) == storeBorrows {
		t.adaptStore(v, m)
		return
	}
	if id, ok := unparen(v).(*ast.Ident); ok {
		if vr := t.varOf(id); vr != nil && t.isParam(vr) {
			t.adaptStore(v, m) // a parameter: a view
		}
	}
}

// returnedFreshLocal reports whether v, a value stored into a field, is a
// local variable initialized by make or a composite literal and v is an
// element of a literal returned by its function (return &S{f: v}): the
// struct outlives the local, so the field can only own it.
func (t *translator) returnedFreshLocal(v ast.Expr) bool {
	id, ok := unparen(v).(*ast.Ident)
	if !ok {
		return false
	}
	vr, _ := t.info.Uses[id].(*types.Var)
	if vr == nil || t.global(vr) || t.isParam(vr) {
		return false
	}
	var n ast.Node = v
	if kv, ok := t.parent[n].(*ast.KeyValueExpr); ok {
		n = kv
	}
	lit, ok := t.parent[n].(*ast.CompositeLit)
	if !ok {
		return false
	}
	n = lit
	if u, ok := t.parent[n].(*ast.UnaryExpr); ok && u.Op == token.AND {
		n = u
	}
	if _, ok := t.parent[n].(*ast.ReturnStmt); !ok {
		return false
	}
	// its definition: x := make(...) / x := T{...} / var x = ...
	for def, obj := range t.info.Defs {
		if obj != vr {
			continue
		}
		var init ast.Expr
		switch p := t.parent[def].(type) {
		case *ast.AssignStmt:
			for i, l := range p.Lhs {
				if l == def && len(p.Lhs) == len(p.Rhs) {
					init = p.Rhs[i]
				}
			}
		case *ast.ValueSpec:
			for i, nm := range p.Names {
				if nm == def && i < len(p.Values) {
					init = p.Values[i]
				}
			}
		}
		switch x := unparen(init).(type) {
		case *ast.CompositeLit:
			return true
		case *ast.CallExpr:
			fid, ok := unparen(x.Fun).(*ast.Ident)
			return ok && fid.Name == "make" && t.info.Uses[fid] != nil && t.info.Uses[fid].Pkg() == nil
		}
		return false
	}
	return false
}
