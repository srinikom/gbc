package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Box fields (docs/design/0052-owning-struct-fields.md decision 5): a
// field p *S of a struct P, S a borrowing struct, that is only ever set
// by P's literals to a fresh &S{...} owns that box. P then holds S's
// loans: it becomes a borrowing struct P[a] with the field *S[a], and
// the rules for borrowing structs (no containers, no globals, elided
// signatures) apply to P. The borrow checker re-verifies every use: a
// box keeps its struct's buffers borrowed (borrow_boxes.go fixtures).
//
// Only the simplest shape is translated: a non-generic struct P with a
// field list of its own whose box field is declared alone, set in every
// literal of P (no var p P, no assignment to the field), S non-generic
// with the single lifetime a. Anything else keeps the existing
// rejections.

// boxFieldStore reports whether u (&S{...}, S borrowing) is the value of
// a box field in a literal of another struct; it records the store so a
// struct that does not get the box field reports it.
func (t *translator) boxFieldStore(u *ast.UnaryExpr) bool {
	p, fi := t.literalFieldOf(u)
	if p == nil {
		return false
	}
	if t.boxStores == nil {
		t.boxStores = map[*ast.UnaryExpr]boxStore{}
	}
	t.boxStores[u] = boxStore{p, fi}
	return true
}

type boxStore struct {
	p  *types.TypeName
	fi int
}

// literalFieldOf: the struct and field index whose value in a composite
// literal e is (nil if e is not a literal element).
func (t *translator) literalFieldOf(e ast.Expr) (*types.TypeName, int) {
	var cl *ast.CompositeLit
	var key *ast.Ident
	switch par := t.parent[e].(type) {
	case *ast.KeyValueExpr:
		if par.Value != e {
			return nil, -1
		}
		key, _ = par.Key.(*ast.Ident)
		cl, _ = t.parent[par].(*ast.CompositeLit)
	case *ast.CompositeLit:
		cl = par
	}
	if cl == nil {
		return nil, -1
	}
	n, ok := t.typeOf(cl).(*types.Named)
	if !ok {
		return nil, -1
	}
	st, ok := n.Underlying().(*types.Struct)
	if !ok {
		return nil, -1
	}
	if key == nil {
		for i, el := range cl.Elts {
			if el == e {
				return n.Obj(), i
			}
		}
		return nil, -1
	}
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == key.Name {
			return n.Obj(), i
		}
	}
	return nil, -1
}

// planBoxFields promotes ordinary structs with box fields to borrowing
// structs until no more change (a box of a struct that itself got a box
// field), then reports the box stores of structs that were not promoted.
func (t *translator) planBoxFields(cands []*borrowStruct) []*borrowAnalysis {
	var rejected []*borrowAnalysis
	for changed := true; changed; {
		changed = false
		for _, bs := range cands {
			if t.borrowStructs[bs.obj] != nil || bs.boxes != nil {
				continue
			}
			boxes := t.boxFieldsOf(bs)
			if len(boxes) == 0 {
				continue
			}
			// P's other candidate fields: analyzed as before (they must
			// own their data), with P's uses checked as a borrowing struct
			saved := bs.fields
			bs.fields = map[int]mode{}
			for i, m := range saved {
				if !boxes[i] {
					bs.fields[i] = m
				}
			}
			a := t.analyzeBorrowing(bs)
			if len(a.borrows) > 0 {
				bs.fields = saved
				continue // P borrows itself: the one-level rule stands
			}
			bs.fields = map[int]mode{}
			bs.boxes = boxes
			if len(a.problems) > 0 {
				rejected = append(rejected, a)
				continue
			}
			t.borrowStructs[bs.obj] = bs
			changed = true
		}
	}
	for _, u := range sortedBoxStores(t) {
		s := t.boxStores[u]
		if n, ok := t.typeOf(u.X).(*types.Named); !ok || t.borrowStructs[n.Obj()] == nil {
			continue // S does not borrow: an ordinary box
		}
		if bs := t.borrowStructs[s.p]; bs == nil || !bs.boxes[s.fi] {
			t.errorf(u.Pos(), "%s borrows and cannot be stored in a box (&%s{...}) here: %s.%s is a box field only when every %s literal sets it to a new &%s{...} and nothing else assigns it", t.typeName(u), t.typeName(u), s.p.Name(), s.p.Type().Underlying().(*types.Struct).Field(s.fi).Name(), s.p.Name(), t.typeName(u))
		}
	}
	return rejected
}

func (t *translator) typeName(u *ast.UnaryExpr) string {
	if n, ok := t.typeOf(u.X).(*types.Named); ok {
		return n.Obj().Name()
	}
	return "?"
}

func sortedBoxStores(t *translator) []*ast.UnaryExpr {
	var out []*ast.UnaryExpr
	for u := range t.boxStores {
		out = append(out, u)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Pos() < out[j-1].Pos(); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// boxFieldsOf: the fields of bs that can own a box of a borrowing struct
// (nil if bs does not qualify).
func (t *translator) boxFieldsOf(bs *borrowStruct) map[int]bool {
	if bs.spec == nil || bs.spec.TypeParams != nil {
		return nil
	}
	stx, ok := bs.spec.Type.(*ast.StructType)
	if !ok {
		return nil
	}
	st := bs.obj.Type().Underlying().(*types.Struct)
	alone := map[int]bool{}
	k := 0
	for _, fl := range stx.Fields.List {
		n := len(fl.Names)
		if n == 0 {
			n = 1
		}
		if n == 1 && len(fl.Names) == 1 {
			alone[k] = true
		}
		k += n
	}
	var boxes map[int]bool
	for i := 0; i < st.NumFields(); i++ {
		p, ok := st.Field(i).Type().(*types.Pointer)
		if !ok || !alone[i] {
			continue
		}
		n, ok := p.Elem().(*types.Named)
		if !ok || n.TypeArgs().Len() > 0 {
			continue
		}
		s := t.borrowStructs[n.Obj()]
		if s == nil || len(t.lifeNames(n.Obj())) != 1 || s.spec == nil || s.spec.TypeParams != nil {
			continue
		}
		if !t.onlyBoxStores(bs.obj, i, n.Obj()) {
			continue
		}
		if boxes == nil {
			boxes = map[int]bool{}
		}
		boxes[i] = true
	}
	return boxes
}

// onlyBoxStores reports whether field fi of P is set by every literal of
// P to a new &S{...} and never assigned, its address never taken, and P
// never declared without a value.
func (t *translator) onlyBoxStores(p *types.TypeName, fi int, s *types.TypeName) bool {
	field := p.Type().Underlying().(*types.Struct).Field(fi)
	ok := true
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if !ok {
				return false
			}
			switch n := n.(type) {
			case *ast.CompositeLit:
				nt, isN := t.typeOf(n).(*types.Named)
				if !isN || nt.Obj() != p {
					return true
				}
				set := false
				for i, el := range n.Elts {
					v := el
					if kv, isKV := el.(*ast.KeyValueExpr); isKV {
						if id, _ := kv.Key.(*ast.Ident); id == nil || id.Name != field.Name() {
							continue
						}
						v = kv.Value
					} else if i != fi {
						continue
					}
					u, isU := unparen(v).(*ast.UnaryExpr)
					lit, isL := (*ast.CompositeLit)(nil), false
					if isU && u.Op == token.AND {
						lit, isL = unparen(u.X).(*ast.CompositeLit)
					}
					if !isL {
						ok = false
						return false
					}
					if ln, isLN := t.typeOf(lit).(*types.Named); !isLN || ln.Obj() != s {
						ok = false
						return false
					}
					set = true
				}
				if !set {
					ok = false
				}
			case *ast.SelectorExpr:
				if sel := t.info.Selections[n]; sel == nil || sel.Obj() != field {
					return true
				}
				switch par := t.parent[n].(type) {
				case *ast.AssignStmt:
					for _, l := range par.Lhs {
						if l == n {
							ok = false
						}
					}
				case *ast.UnaryExpr:
					if par.Op == token.AND {
						ok = false
					}
				case *ast.IncDecStmt:
					ok = false
				}
			case *ast.ValueSpec:
				if len(n.Values) == 0 && n.Type != nil && isStructOf(t.typeOf(n.Type), p) {
					ok = false
				}
			}
			return ok
		})
	}
	return ok
}
