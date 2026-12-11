package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Field and type //gbc:clone (docs/design/0073-borrowing-struct-shapes.md
// decisions 1 (A) and 2, M97 T1): a slice field marked //gbc:clone (in
// source, or "field T.f //gbc:clone" in gbc.hints), or every qualifying
// slice field declared in a struct type marked //gbc:clone ("type T
// //gbc:clone"), owns a copy of each borrowed slice stored into it: a
// sub-slice, a slice parameter, a local still used afterwards, another
// value's field or element. Owned values (make, literals, append
// results, conversions, calls, a local's last use) move in, and an
// in-place re-slice x.f = x.f[i:j] stays in place. The field is then an
// ordinary owned slice: it never makes its struct borrowing (0025,
// 0052). The copy keeps Go's nil-ness and has cap == len (GBC's clone).
// It changes Go's sharing (class 2, 0040 decision 2): -explain lists
// one note per marked field.
//
// A field qualifies when its type is a slice whose elements copy
// exactly and own nothing (booleans, numbers, strings, and structs and
// arrays of them): a copy of other elements would not share them as Go
// does.

// cloneField is a slice field marked //gbc:clone.
type cloneField struct {
	v     *types.Var
	owner *types.TypeName
	dir   int // index in t.directives
	// stores: the values stored into the field (assignments and literal
	// elements), in source order
	stores []ast.Expr
}

// planCloneFields resolves the field and type //gbc:clone directives,
// rejects fields that do not qualify, and plans the copies of the
// stores that are borrowed data.
func (t *translator) planCloneFields() {
	t.cloneFields = map[*types.Var]*cloneField{}
	t.cloneFieldList = nil
	t.fieldClones = map[ast.Expr]*cloneField{}
	t.cloneStores = map[ast.Expr]*cloneField{}
	t.storeClones = map[ast.Expr]bool{}
	add := func(i int, owner *types.TypeName, v *types.Var) {
		if t.cloneFields[v] != nil {
			return
		}
		cf := &cloneField{v: v, owner: owner, dir: i}
		t.cloneFields[v] = cf
		t.cloneFieldList = append(t.cloneFieldList, cf)
	}
	for i, d := range t.directives {
		if d.Name != "clone" {
			continue
		}
		switch n := d.Node.(type) {
		case *ast.Field:
			owner := t.structOfFieldDecl(n)
			if owner == nil {
				t.dirErrorf(d, "the field is not declared in a struct type")
				continue
			}
			for _, nm := range n.Names {
				v, _ := t.info.Defs[nm].(*types.Var)
				if v == nil {
					continue
				}
				if msg := cloneFieldProblem(owner.Name()+"."+nm.Name, v.Type()); msg != "" {
					t.dirErrorf(d, "%s", msg)
					continue
				}
				add(i, owner, v)
			}
		case *ast.TypeSpec:
			obj, _ := t.info.Defs[n.Name].(*types.TypeName)
			st, ok := n.Type.(*ast.StructType)
			if obj == nil || !ok {
				t.dirErrorf(d, "%s is not a struct type", n.Name.Name)
				continue
			}
			found := false
			for _, fl := range st.Fields.List {
				for _, nm := range fl.Names {
					v, _ := t.info.Defs[nm].(*types.Var)
					if v == nil || cloneFieldProblem("", v.Type()) != "" {
						continue
					}
					add(i, obj, v)
					found = true
				}
			}
			if !found {
				t.dirErrorf(d, "%s has no slice field whose elements copy exactly (numbers, booleans, strings, and structs or arrays of them); mark a field or remove it", n.Name.Name)
			}
		}
	}
	if len(t.cloneFields) == 0 {
		return
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) != len(n.Rhs) || n.Tok == token.DEFINE {
					return true
				}
				for i, l := range n.Lhs {
					if cf := t.cloneFieldOf(l); cf != nil {
						t.cloneStore(cf, n.Rhs[i], l)
					}
				}
			case *ast.CompositeLit:
				nt, ok := t.typeOf(n).(*types.Named)
				if !ok {
					return true
				}
				st, ok := nt.Underlying().(*types.Struct)
				if !ok {
					return true
				}
				for i, el := range n.Elts {
					var fv *types.Var
					if kv, isKV := el.(*ast.KeyValueExpr); isKV {
						if id, isID := kv.Key.(*ast.Ident); isID {
							fv, _ = t.info.Uses[id].(*types.Var)
						}
						el = kv.Value
					} else if i < st.NumFields() {
						fv = st.Field(i)
					}
					if cf := t.cloneFields[fv]; cf != nil {
						t.cloneStore(cf, el, nil)
					}
				}
			}
			return true
		})
	}
}

// cloneStore records a store of e into cf's field (lhs is the field's
// place for an assignment) and plans its copy when e is borrowed data.
func (t *translator) cloneStore(cf *cloneField, e, lhs ast.Expr) {
	cf.stores = append(cf.stores, e)
	t.cloneStores[e] = cf
	if t.borrowedSlice(e, lhs) {
		t.fieldClones[e] = cf
		t.clones[e] = true
	}
}

// borrowedSlice reports whether e, stored into a marked field (at lhs
// for an assignment), is data Go shares with another place: a sub-slice
// (not x.f = x.f[i:j], an in-place re-slice), a slice parameter, a local
// slice used afterwards, or another value's field or element. Other
// borrowed values (a method's result that borrows) are copied when the
// GBC check reports them (cloneOK).
func (t *translator) borrowedSlice(e, lhs ast.Expr) bool {
	switch x := unparen(e).(type) {
	case *ast.SliceExpr:
		if lhs != nil && t.srcOf(x.X) == t.srcOf(lhs) {
			return false
		}
		switch t.typeOf(x.X).Underlying().(type) {
		case *types.Slice, *types.Array, *types.Pointer:
			return true
		}
	case *ast.Ident:
		v, _ := t.info.Uses[x].(*types.Var)
		if v == nil {
			return false
		}
		if _, isSlice := v.Type().Underlying().(*types.Slice); !isSlice {
			return false
		}
		return t.global(v) || t.isParam(v) || t.usedAfter(x, v)
	case *ast.SelectorExpr:
		if sel := t.info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal {
			return true
		}
		if v, _ := t.info.Uses[x.Sel].(*types.Var); v != nil {
			return true // a package's global
		}
	case *ast.IndexExpr, *ast.StarExpr:
		return true
	}
	return false
}

// cloneFieldOf returns the marked field e selects, or nil.
func (t *translator) cloneFieldOf(e ast.Expr) *cloneField {
	if len(t.cloneFields) == 0 {
		return nil
	}
	se, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.FieldVal {
		return nil
	}
	v, _ := sel.Obj().(*types.Var)
	return t.cloneFields[v]
}

// cloneStoreSite reports whether pos is inside a value stored into a
// marked field: the GBC check's view and move errors there are repaired
// by a copy (cloneOK).
func (t *translator) cloneStoreSite(pos token.Pos) bool {
	for e, cf := range t.cloneStores {
		if e.Pos() <= pos && pos < e.End() {
			t.dirUsed[cf.dir] = true
			return true
		}
	}
	return false
}

// cloneFieldProblem says why a field of type ty cannot own copies of the
// slices stored into it ("" when it can); name is "T.f".
func cloneFieldProblem(name string, ty types.Type) string {
	sl, ok := ty.Underlying().(*types.Slice)
	if !ok {
		return fmt.Sprintf("%s is not a slice; the directive copies the slices stored into a slice field", name)
	}
	if ownsNothingCopy(sl.Elem()) {
		return ""
	}
	return fmt.Sprintf("%s holds %s elements; a copy would not share them as Go does", name, types.TypeString(sl.Elem(), func(p *types.Package) string { return "" }))
}

// ownsNothingCopy: booleans, numbers, strings, and structs and arrays of
// them; their copy is exact and owns nothing a Go copy would share.
func ownsNothingCopy(ty types.Type) bool {
	switch u := ty.Underlying().(type) {
	case *types.Basic:
		return u.Info()&(types.IsNumeric|types.IsBoolean|types.IsString) != 0
	case *types.Array:
		return ownsNothingCopy(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !ownsNothingCopy(u.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

// structOfFieldDecl finds the named struct type declaring field fl.
func (t *translator) structOfFieldDecl(fl *ast.Field) *types.TypeName {
	for _, f := range t.files {
		if fl.Pos() < f.Pos() || fl.Pos() >= f.End() {
			continue
		}
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, sp := range gd.Specs {
				ts := sp.(*ast.TypeSpec)
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, x := range st.Fields.List {
					if x == fl {
						obj, _ := t.info.Defs[ts.Name].(*types.TypeName)
						return obj
					}
				}
			}
		}
	}
	return nil
}

// cloneFieldNotes are -explain's notes for marked fields: one per field,
// at its directive, with the number of stores copied.
func (t *translator) cloneFieldNotes() []Diag {
	var out []Diag
	for _, cf := range t.cloneFieldList {
		n := 0
		for _, e := range cf.stores {
			if t.clones[e] {
				n++
			}
		}
		if n == 0 {
			continue
		}
		d := t.directives[cf.dir]
		s := "s"
		if n == 1 {
			s = ""
		}
		out = append(out, Diag{Pos: t.fset.Position(d.Pos), Msg: fmt.Sprintf("%s: %s.%s owns a copy of each slice stored into it (%d store%s), where Go shares the array: a write through one is not seen through the other", d.String(), cf.owner.Name(), cf.v.Name(), n, s)})
	}
	sort.SliceStable(out, func(i, j int) bool { return lessPos(out[i].Pos, out[j].Pos) })
	return out
}

// Suggestions and store-site copies for borrowing structs (0073
// decision 3, M97 T2).

// sliceBorrowFields returns the fields (sorted) a rejected struct's
// borrowed stores go into when every one is a slice field, else nil.
func (t *translator) sliceBorrowFields(a *borrowAnalysis) []int {
	if len(a.borrows) == 0 {
		return nil
	}
	st := a.bs.obj.Type().Underlying().(*types.Struct)
	seen := map[int]bool{}
	var out []int
	for _, b := range a.borrows {
		fi := t.storeField(b, a.bs)
		if fi < 0 {
			return nil
		}
		if _, ok := st.Field(fi).Type().Underlying().(*types.Slice); !ok {
			return nil
		}
		if !seen[fi] {
			seen[fi] = true
			out = append(out, fi)
		}
	}
	sort.Ints(out)
	return out
}

// planStoreClones copies every borrowed store of a rejected struct
// whose borrowed stores are all slice stores, under -clone or
// //gbc:clone on each storing statement: the struct is then an ordinary
// struct.
func (t *translator) planStoreClones(a *borrowAnalysis) {
	for _, b := range a.borrows {
		if t.clones[b] {
			continue
		}
		t.clones[b] = true
		t.storeClones[b] = true
		if !t.cloneSite(b.Pos()) {
			t.warnf(b.Pos(), "-clone: %s is copied here (Go shares the elements; the copies differ if either is modified afterwards)", t.srcOf(b))
		}
	}
}

// suggestCloneFields reports the rejections of a struct whose borrowed
// stores all go into slice fields with the directives that fix them
// all: the field directive for each field whose elements copy exactly
// (it owns copies of every store), the statement directive at each
// borrowed store into another field. A //gbc:clone above one of its uses
// (not a store) is stale.
func (t *translator) suggestCloneFields(a *borrowAnalysis, fields []int) {
	if len(a.problems) == 0 {
		return
	}
	bs := a.bs
	st := bs.obj.Type().Underlying().(*types.Struct)
	first := a.problems[0]
	for _, p := range a.problems[1:] {
		if p.pos < first.pos && t.fileIndex(p.pos) == t.fileIndex(first.pos) {
			first = p
		}
	}
	diag := t.fset.Position(first.pos)
	var msgs []string
	var fixes []Fix
	var hint string
	// a field whose elements copy exactly: the field directive, once
	for _, fi := range fields {
		f := st.Field(fi)
		if cloneFieldProblem("", f.Type()) != "" {
			continue
		}
		at := t.fset.Position(f.Pos())
		fix := Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:clone"}
		h := fmt.Sprintf("add //gbc:clone above field %s.%s (%s)", bs.obj.Name(), f.Name(), lineRef(at, diag))
		if hint == "" {
			hint = h
		}
		msgs = append(msgs, h+" to own copies of the slices stored into it, which changes behavior if either is modified afterwards")
		fixes = append(fixes, fix)
	}
	// other fields (a copy would not share their elements): the
	// statement directive at each store, which copies it (-clone's copy)
	lines := map[string]bool{}
	for _, b := range a.borrows {
		fi := t.storeField(b, bs)
		if cloneFieldProblem("", st.Field(fi).Type()) == "" {
			continue
		}
		at := t.fset.Position(b.Pos())
		if s := t.stmtOf(b); s != nil {
			at = t.fset.Position(s.Pos())
		}
		key := fmt.Sprintf("%s:%d", at.Filename, at.Line)
		if lines[key] {
			continue
		}
		lines[key] = true
		fix := Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:clone"}
		if hint == "" {
			hint = fix.add(diag)
		}
		msgs = append(msgs, fmt.Sprintf("%s to copy the slice stored into %s.%s there, which changes behavior if either is modified afterwards", fix.add(diag), bs.obj.Name(), st.Field(fi).Name()))
		fixes = append(fixes, fix)
	}
	// every rejection names the first suggestion (gbc translate's report
	// lists a directive once, with the rejections it fixes); the others
	// go with the first rejection
	for _, p := range a.problems {
		t.errs = append(t.errs, Diag{Pos: t.fset.Position(p.pos), Msg: fmt.Sprintf("cannot translate: %s (%s)", p.msg, msgs[0]), Fix: fixes[0]})
	}
	for i := 1; i < len(msgs); i++ {
		t.errs = append(t.errs, Diag{Pos: diag, Msg: fmt.Sprintf("cannot translate: %s borrows (%s)", bs.obj.Name(), msgs[i]), Fix: fixes[i]})
	}
	// a //gbc:clone above a use of the struct is not above a store
	stores := func(c cloneSite) bool {
		for _, b := range a.borrows {
			if c.from <= b.Pos() && b.Pos() < c.to {
				return true
			}
		}
		return false
	}
	reported := map[int]bool{}
	for _, p := range a.problems {
		for _, c := range t.cloneSites {
			if c.from <= p.pos && p.pos < c.to && !stores(c) && !reported[c.dir] {
				reported[c.dir] = true
				// an error: the translation fails here anyway, and a
				// failing translation reports no warnings
				t.errs = append(t.errs, Diag{Pos: t.fset.Position(t.directives[c.dir].Pos), Msg: fmt.Sprintf("stale directive //gbc:clone: it is above a use of %s, not a store into its slice fields (%s instead)", bs.obj.Name(), hint)})
			}
		}
	}
}

// cloneStoreAt returns the value stored into a marked field that
// contains pos (the innermost), or nil.
func (t *translator) cloneStoreAt(pos token.Pos) ast.Expr {
	var best ast.Expr
	for e := range t.cloneStores {
		if e.Pos() <= pos && pos < e.End() && (best == nil || e.Pos() >= best.Pos() && e.End() <= best.End()) {
			best = e
		}
	}
	return best
}
