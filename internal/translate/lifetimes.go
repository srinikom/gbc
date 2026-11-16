package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Lifetime inference (docs/design/0025-translator-lifetimes.md): Go
// structs whose slice fields only ever hold borrowed data become borrowing
// structs S[a lifetime] (decision 1); methods returning data derived from
// those fields return it with the struct's lifetime (decision 2).

// borrowStruct is a struct type translated to a borrowing struct.
type borrowStruct struct {
	obj    *types.TypeName
	spec   *ast.TypeSpec
	fields map[int]mode // borrowing field index -> mView / mMutView
}

// lifeResult is a method result that carries the receiver's lifetime.
type lifeResult struct {
	mut bool // written through by a caller: mutview / mut
}

// planBorrowStructs decides which struct types borrow, which fields are
// written through and which method results carry the lifetime. It runs
// once per translation.
func (t *translator) planBorrowStructs() {
	t.borrowStructs = map[*types.TypeName]*borrowStruct{}
	t.lifeResults = map[*types.Func]map[int]*lifeResult{}
	var cands []*borrowStruct
	for _, f := range t.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, sp := range gd.Specs {
				ts := sp.(*ast.TypeSpec)
				if ts.TypeParams != nil || ts.Assign.IsValid() {
					continue
				}
				obj, _ := t.info.Defs[ts.Name].(*types.TypeName)
				if obj == nil {
					continue
				}
				st, ok := obj.Type().Underlying().(*types.Struct)
				if !ok {
					continue
				}
				bs := &borrowStruct{obj: obj, spec: ts, fields: map[int]mode{}}
				for i := 0; i < st.NumFields(); i++ {
					fty := st.Field(i).Type()
					if st.Field(i).Embedded() {
						continue
					}
					if _, ok := fty.Underlying().(*types.Slice); ok {
						bs.fields[i] = mView
					} else if _, isPtr := fty.(*types.Pointer); isPtr && t.isBox(fty) {
						bs.fields[i] = mRef // a pointer to a value owned elsewhere
					}
				}
				if len(bs.fields) > 0 {
					cands = append(cands, bs)
				}
			}
		}
	}
	for _, bs := range cands {
		if t.qualifiesBorrowing(bs) {
			t.borrowStructs[bs.obj] = bs
		}
	}
	if len(t.borrowStructs) == 0 {
		return
	}
	t.planFieldWrites()
	t.planLifeResults()
	t.planLifeParams()
	t.checkMutCopies()
}

// checkMutCopies rejects copies of a value of a struct holding a mutable
// reference: Go's copies share the pointee, GBC's exclusive reference
// cannot be duplicated (0025 decision 1).
func (t *translator) checkMutCopies() {
	mutField := func(ty types.Type) (*borrowStruct, string) {
		n, ok := ty.(*types.Named)
		if !ok {
			return nil, ""
		}
		bs := t.borrowStructs[n.Obj()]
		if bs == nil {
			return nil, ""
		}
		st := n.Underlying().(*types.Struct)
		for i := 0; i < st.NumFields(); i++ {
			if bs.fields[i] == mMut {
				return bs, st.Field(i).Name()
			}
		}
		return nil, ""
	}
	check := func(e ast.Expr) {
		switch unparen(e).(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
		default:
			return
		}
		if bs, f := mutField(t.typeOf(e)); bs != nil {
			t.errorf(e.Pos(), "%s holds a mutable reference (field %s) and cannot be copied; Go's copies share *%s.%s", bs.obj.Name(), f, bs.obj.Name(), f)
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for _, r := range n.Rhs {
						check(r)
					}
				}
			case *ast.ValueSpec:
				for _, v := range n.Values {
					check(v)
				}
			case *ast.ReturnStmt:
				for _, r := range n.Results {
					check(r)
				}
			case *ast.CompositeLit:
				for _, el := range n.Elts {
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						el = kv.Value
					}
					check(el)
				}
			case *ast.SendStmt:
				check(n.Value)
			}
			return true
		})
	}
}

// upgradeMutCalls marks a pointer field mutable when a method whose
// receiver is inferred mutable is called through it (x.f.M()). It runs
// after mode inference.
func (t *translator) upgradeMutCalls() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
			if !ok {
				return true
			}
			bs, fi := t.borrowField(sel.X)
			if bs == nil || bs.fields[fi] != mRef {
				return true
			}
			fn := t.calleeFunc(call)
			if fd := t.funcs[fn]; fd != nil && fd.Recv != nil && len(fd.Recv.List[0].Names) == 1 {
				if v, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var); v != nil && t.modes[v] == mMut {
					bs.fields[fi] = mMut
				}
			}
			return true
		})
	}
}

// planLifeParams finds slice parameters of methods of borrowing structs
// stored into a borrowing field of the receiver (l.src = src, l.src =
// src[i:]): they take the struct's lifetime, view[T, a].
func (t *translator) planLifeParams() {
	t.lifeParams = map[*types.Var]mode{}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || len(as.Lhs) != len(as.Rhs) {
				return true
			}
			for i, l := range as.Lhs {
				bs, fi := t.borrowField(l)
				if bs == nil {
					continue
				}
				r := unparen(as.Rhs[i])
				if se, isSlice := r.(*ast.SliceExpr); isSlice {
					r = unparen(se.X)
				}
				id, isID := r.(*ast.Ident)
				if !isID {
					continue
				}
				v, _ := t.info.Uses[id].(*types.Var)
				if v != nil && t.isParamOf(v, fd) {
					if m := bs.fields[fi]; m == mMutView || t.lifeParams[v] != mMutView {
						t.lifeParams[v] = m
					}
				}
			}
			return true
		})
	}
}

func (t *translator) isParamOf(v *types.Var, fd *ast.FuncDecl) bool {
	for _, fl := range fd.Type.Params.List {
		for _, n := range fl.Names {
			if t.info.Defs[n] == v {
				return true
			}
		}
	}
	return false
}

// isStruct reports whether ty is the named struct type obj or a pointer to it.
func isStructOf(ty types.Type, obj *types.TypeName) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj() == obj
}

// qualifiesBorrowing: every store into a slice field of bs borrows, no
// literal leaves one unset, there is no zero value, and the type is named
// only in its literals and in receivers.
func (t *translator) qualifiesBorrowing(bs *borrowStruct) bool {
	ok, stores := true, 0
	recvTypes := map[ast.Expr]bool{}
	for _, fn := range t.funcList {
		if fd := t.funcs[fn]; fd.Recv != nil && len(fd.Recv.List) == 1 {
			rt := fd.Recv.List[0].Type
			recvTypes[rt] = true
			if s, isStar := rt.(*ast.StarExpr); isStar {
				recvTypes[s.X] = true
			}
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if !ok {
				return false
			}
			switch n := n.(type) {
			case *ast.Ident:
				if t.info.Uses[n] == bs.obj {
					switch p := t.parent[n].(type) {
					case *ast.CompositeLit:
						if p.Type != n {
							ok = false
						}
					default:
						if !recvTypes[n] {
							ok = false // a parameter, field, element, conversion, ...
						}
					}
				}
			case *ast.CompositeLit:
				if !isStructOf(t.typeOf(n), bs.obj) {
					return true
				}
				if _, boxed := t.parent[n].(*ast.UnaryExpr); boxed {
					ok = false
					return false
				}
				set := map[int]ast.Expr{}
				for i, el := range n.Elts {
					if kv, isKV := el.(*ast.KeyValueExpr); isKV {
						if id, isID := kv.Key.(*ast.Ident); isID {
							set[t.fieldIndex(bs.obj, id.Name)] = kv.Value
						}
					} else {
						set[i] = el
					}
				}
				for i := range bs.fields {
					v, has := set[i]
					if !has || !t.borrowingValue(v, bs.fields[i]) {
						ok = false
					}
					stores++
				}
			case *ast.AssignStmt:
				for i, l := range n.Lhs {
					if fi := t.borrowFieldOf(l, bs); fi >= 0 {
						if len(n.Lhs) != len(n.Rhs) || !t.borrowingValue(n.Rhs[i], bs.fields[fi]) {
							ok = false
						}
						stores++
					}
				}
			case *ast.ValueSpec:
				for _, nm := range n.Names {
					if v, isVar := t.info.Defs[nm].(*types.Var); isVar && isStructOf(v.Type(), bs.obj) && len(n.Values) == 0 {
						ok = false // a zero value has no data to borrow
					}
				}
			}
			return true
		})
	}
	return ok && stores > 0
}

func (t *translator) fieldIndex(obj *types.TypeName, name string) int {
	st := obj.Type().Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == name {
			return i
		}
	}
	return -1
}

// borrowFieldOf returns the index of the borrowing field of bs that e
// selects directly (x.f with x of type S or *S), or -1.
func (t *translator) borrowFieldOf(e ast.Expr, bs *borrowStruct) int {
	sel, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return -1
	}
	s := t.info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal || len(s.Index()) != 1 || !isStructOf(s.Recv(), bs.obj) {
		return -1
	}
	if _, isField := bs.fields[s.Index()[0]]; !isField {
		return -1
	}
	return s.Index()[0]
}

// borrowField returns the borrowing struct and field e selects, if any.
func (t *translator) borrowField(e ast.Expr) (*borrowStruct, int) {
	sel, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil, -1
	}
	s := t.info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal || len(s.Index()) != 1 {
		return nil, -1
	}
	ty := s.Recv()
	if p, isPtr := ty.(*types.Pointer); isPtr {
		ty = p.Elem()
	}
	n, isNamed := ty.(*types.Named)
	if !isNamed {
		return nil, -1
	}
	bs := t.borrowStructs[n.Obj()]
	if bs == nil {
		return nil, -1
	}
	if _, isField := bs.fields[s.Index()[0]]; !isField {
		return nil, -1
	}
	return bs, s.Index()[0]
}

// borrowingValue reports whether storing e into a field of kind m (mView:
// a slice field, mRef: a pointer field) borrows storage owned elsewhere:
// a sub-slice of a slice or array, a local slice variable (stored as
// x[:]) or a parameter; for a pointer field, &place.
func (t *translator) borrowingValue(e ast.Expr, m mode) bool {
	if m == mRef || m == mMut {
		u, ok := unparen(e).(*ast.UnaryExpr)
		if !ok || u.Op != token.AND {
			return false
		}
		switch unparen(u.X).(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr:
			return true // &x, &x.f, &x[i] (not &T{...}: that owns)
		}
		return false
	}
	switch x := unparen(e).(type) {
	case *ast.SliceExpr:
		switch t.typeOf(x.X).Underlying().(type) {
		case *types.Slice, *types.Array, *types.Pointer:
			return true
		}
	case *ast.Ident:
		v, _ := t.info.Uses[x].(*types.Var)
		if v == nil || v.Parent() == t.pkg.Scope() {
			return false
		}
		_, isSlice := v.Type().Underlying().(*types.Slice)
		return isSlice
	}
	return false
}

// planFieldWrites marks borrowing fields written through (x.f[i] = v,
// x.f[i]++) as mutable views.
func (t *translator) planFieldWrites() {
	mark := func(lhs ast.Expr) {
		// walk x.f[i].g / x.f.g.h / *x.f down to a borrowing field
		e := unparen(lhs)
		for depth := 0; depth < 8; depth++ {
			var next ast.Expr
			switch x := e.(type) {
			case *ast.IndexExpr:
				next = x.X
			case *ast.SelectorExpr:
				next = x.X
			case *ast.StarExpr:
				next = x.X
			default:
				return
			}
			next = unparen(next)
			if bs, fi := t.borrowField(next); bs != nil {
				switch bs.fields[fi] {
				case mView:
					if _, isIx := e.(*ast.IndexExpr); isIx {
						bs.fields[fi] = mMutView
					}
				case mRef:
					bs.fields[fi] = mMut
				}
				return
			}
			e = next
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if n.Tok != token.DEFINE {
					for _, l := range n.Lhs {
						mark(l)
					}
				}
			case *ast.IncDecStmt:
				mark(n.X)
			}
			return true
		})
	}
}

// planLifeResults finds the slice and pointer results of methods of
// borrowing structs that every return derives from a borrowing field of
// the receiver.
func (t *translator) planLifeResults() {
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv == nil || len(fd.Recv.List) != 1 || len(fd.Recv.List[0].Names) != 1 || fd.Type.Results == nil {
			continue
		}
		recv, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
		if recv == nil {
			continue
		}
		rt := recv.Type()
		if p, ok := rt.(*types.Pointer); ok {
			rt = p.Elem()
		}
		n, ok := rt.(*types.Named)
		if !ok || t.borrowStructs[n.Obj()] == nil {
			continue
		}
		sig := fn.Type().(*types.Signature)
		for i := 0; i < sig.Results().Len(); i++ {
			switch sig.Results().At(i).Type().Underlying().(type) {
			case *types.Slice, *types.Pointer:
			default:
				continue
			}
			var fields []fieldRef
			all, any := true, false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					if len(n.Results) != sig.Results().Len() {
						all = false
						return false
					}
					fs, ok := t.derivedFrom(n.Results[i], recv, fd.Body, 0)
					if !ok {
						all = false
					}
					fields = append(fields, fs...)
					any = true
				}
				return true
			})
			if !all || !any {
				continue
			}
			lr := &lifeResult{mut: t.resultWritten(fn, i)}
			if lr.mut {
				for _, fr := range fields {
					fr.bs.fields[fr.i] = mMutView
				}
			}
			if t.lifeResults[fn] == nil {
				t.lifeResults[fn] = map[int]*lifeResult{}
			}
			t.lifeResults[fn][i] = lr
		}
	}
}

type fieldRef struct {
	bs *borrowStruct
	i  int
}

// derivedFrom reports whether e is data of a borrowing field of the
// receiver recv (recv.f, recv.f[a:b], &recv.f[i], &recv.f[i].g, or a local
// assigned only such values), and which fields.
func (t *translator) derivedFrom(e ast.Expr, recv *types.Var, body *ast.BlockStmt, depth int) ([]fieldRef, bool) {
	if depth > 4 {
		return nil, false
	}
	switch x := unparen(e).(type) {
	case *ast.SelectorExpr:
		if bs, fi := t.borrowField(x); bs != nil {
			if id, ok := unparen(x.X).(*ast.Ident); ok && t.info.Uses[id] == recv {
				return []fieldRef{{bs, fi}}, true
			}
		}
		return t.derivedFrom(x.X, recv, body, depth+1) // &recv.f[i].g
	case *ast.SliceExpr:
		return t.derivedFrom(x.X, recv, body, depth+1)
	case *ast.IndexExpr:
		return t.derivedFrom(x.X, recv, body, depth+1)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return t.derivedFrom(x.X, recv, body, depth+1)
		}
	case *ast.Ident:
		v, _ := t.info.Uses[x].(*types.Var)
		if v == nil || v == recv || v.Parent() == t.pkg.Scope() {
			return nil, false
		}
		var fs []fieldRef
		ok, n := true, 0
		ast.Inspect(body, func(nd ast.Node) bool {
			as, isAssign := nd.(*ast.AssignStmt)
			if !isAssign {
				return true
			}
			for k, l := range as.Lhs {
				id, isID := l.(*ast.Ident)
				if !isID || (t.info.Defs[id] != v && t.info.Uses[id] != v) {
					continue
				}
				if len(as.Lhs) != len(as.Rhs) {
					ok = false
					continue
				}
				f, good := t.derivedFrom(as.Rhs[k], recv, body, depth+1)
				ok = ok && good
				fs = append(fs, f...)
				n++
			}
			return true
		})
		return fs, ok && n > 0
	}
	return nil, false
}

// resultWritten reports whether a caller writes through result i of fn
// (v, ... := x.M(); *v = ..., v[i] = ..., v.f = ..., ++ and op=).
func (t *translator) resultWritten(fn *types.Func, i int) bool {
	written := false
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && i == 0 && t.calleeFunc(call) == fn && t.exprWritten(call) {
				written = true // *x.M() = v
			}
			as, ok := n.(*ast.AssignStmt)
			if !ok || len(as.Rhs) != 1 || i >= len(as.Lhs) {
				return true
			}
			call, ok := unparen(as.Rhs[0]).(*ast.CallExpr)
			if !ok || t.calleeFunc(call) != fn {
				return true
			}
			id, ok := as.Lhs[i].(*ast.Ident)
			if !ok {
				return true
			}
			v, _ := t.info.Defs[id].(*types.Var)
			if v == nil {
				v, _ = t.info.Uses[id].(*types.Var)
			}
			for _, u := range t.uses[v] {
				if t.writesThrough(u) {
					written = true
				}
			}
			return true
		})
	}
	return written
}

// writesThrough reports whether the use id of a pointer or slice variable
// writes the data it refers to (*v = x, v[i]++, v.f += x).
func (t *translator) writesThrough(id *ast.Ident) bool { return t.exprWritten(id) }

// exprWritten reports whether the data pointer or slice e refers to is
// written through it.
func (t *translator) exprWritten(e ast.Expr) bool {
	var n ast.Node = e
	switch p := t.parent[n].(type) {
	case *ast.StarExpr, *ast.IndexExpr, *ast.SelectorExpr:
		n = p
	default:
		return false
	}
	for {
		switch p := t.parent[n].(type) {
		case *ast.ParenExpr, *ast.SelectorExpr, *ast.IndexExpr:
			n = p
			continue
		case *ast.AssignStmt:
			if p.Tok == token.DEFINE {
				return false
			}
			for _, l := range p.Lhs {
				if l == n {
					return true
				}
			}
			return false
		case *ast.IncDecStmt:
			return true
		}
		return false
	}
}

// genBorrowStructs rewrites the declarations, stores and method results
// of borrowing structs.
func (t *translator) genBorrowStructs(f *ast.File) {
	if len(t.borrowStructs) == 0 {
		return
	}
	t.upgradeMutCalls()
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, sp := range gd.Specs {
			ts := sp.(*ast.TypeSpec)
			obj, _ := t.info.Defs[ts.Name].(*types.TypeName)
			bs := t.borrowStructs[obj]
			if bs == nil {
				continue
			}
			t.insertAt(ts.Name.End(), "[a lifetime]")
			st := ts.Type.(*ast.StructType)
			k := 0
			for _, fl := range st.Fields.List {
				n := len(fl.Names)
				if n == 0 {
					n = 1
				}
				m, isB := bs.fields[k]
				for j := 1; j < n; j++ {
					if bs.fields[k+j] == mMutView || bs.fields[k+j] == mMut {
						m = bs.fields[k+j]
					}
				}
				if isB {
					var w string
					switch u := t.typeOf(fl.Type).Underlying().(type) {
					case *types.Slice:
						w = "view[" + t.gbcType(u.Elem()) + ", a]"
						if m == mMutView {
							w = "mut" + w
						}
					case *types.Pointer:
						w = "ref[" + t.gbcType(u.Elem()) + ", a]"
						if m == mMut {
							w = "mut[" + t.gbcType(u.Elem()) + ", a]"
						}
					}
					t.replaceNode(fl.Type, w)
				}
				k += n
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			ty := t.typeOf(n)
			nt, ok := ty.(*types.Named)
			if !ok {
				return true
			}
			bs := t.borrowStructs[nt.Obj()]
			if bs == nil {
				return true
			}
			for i, el := range n.Elts {
				fi, v := i, el
				if kv, isKV := el.(*ast.KeyValueExpr); isKV {
					fi, v = t.fieldIndex(bs.obj, kv.Key.(*ast.Ident).Name), kv.Value
				}
				if m, isB := bs.fields[fi]; isB {
					t.adaptStore(v, m)
				}
			}
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if bs, fi := t.borrowField(l); bs != nil && i < len(n.Rhs) {
					t.adaptStore(n.Rhs[i], bs.fields[fi])
				}
			}
		case *ast.FuncDecl:
			t.genLifeResults(n)
		}
		return true
	})
}

// adaptStore makes a value stored into a borrowing field a view of the
// right mutability.
func (t *translator) adaptStore(v ast.Expr, m mode) {
	if m == mRef || m == mMut {
		if u, ok := unparen(v).(*ast.UnaryExpr); ok && u.Op == token.AND && m == mMut {
			t.replaceRange(u.Pos(), u.X.Pos(), "mut(")
			t.insertAt(u.End(), ")")
		}
		return
	}
	if id, ok := unparen(v).(*ast.Ident); ok {
		if bm, b := t.borrowMode(t.varOf(id)); b && (bm == mView || bm == mMutView) {
			return // already a view
		}
		if m == mMutView {
			t.wrapNode(v, "mut(", "[:])", lvAdapt)
		} else {
			t.wrapNode(v, "", "[:]", lvAdapt)
		}
		return
	}
	if m == mMutView {
		t.wrapNode(v, "mut(", ")", lvAdapt)
	}
}

// genLifeResults gives method results derived from borrowing fields the
// receiver's lifetime.
func (t *translator) genLifeResults(fd *ast.FuncDecl) {
	fn, _ := t.info.Defs[fd.Name].(*types.Func)
	lrs := t.lifeResults[fn]
	if lrs == nil {
		return
	}
	k := 0
	for _, fl := range fd.Type.Results.List {
		n := len(fl.Names)
		if n == 0 {
			n = 1
		}
		if lr := lrs[k]; lr != nil && n == 1 {
			ty := t.typeOf(fl.Type)
			var w string
			switch u := ty.Underlying().(type) {
			// a mutable result borrows the receiver (elided): exclusive
			// access through it lasts only as long as that borrow (0008)
			case *types.Slice:
				w = "view[" + t.gbcType(u.Elem()) + ", a]"
				if lr.mut {
					w = "mutview[" + t.gbcType(u.Elem()) + "]"
				}
			case *types.Pointer:
				w = "ref[" + t.gbcType(u.Elem()) + ", a]"
				if lr.mut {
					w = "mut[" + t.gbcType(u.Elem()) + "]"
				}
			}
			t.replaceNode(fl.Type, w)
			if lr.mut {
				t.mutReturns(fd, k)
			}
		}
		k += n
	}
}

// mutReturns writes &x as mut(x) in the returns of result i.
func (t *translator) mutReturns(fd *ast.FuncDecl, i int) {
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if i < len(n.Results) {
				if u, ok := unparen(n.Results[i]).(*ast.UnaryExpr); ok && u.Op == token.AND {
					t.replaceRange(u.Pos(), u.X.Pos(), "mut(")
					t.insertAt(u.End(), ")")
				}
			}
		}
		return true
	})
}

// borrowStructName is the GBC spelling of a borrowing struct type in a
// receiver or method signature.
func (t *translator) borrowStructName(n *types.Named) (string, bool) {
	if t.borrowStructs[n.Obj()] == nil {
		return "", false
	}
	return strings.TrimSpace(t.typeString(n)) + "[a]", true
}
