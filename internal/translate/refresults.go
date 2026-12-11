package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
)

var borrowedHereRe = regexp.MustCompile(`borrowed here`)

// Functions returning pointers or sub-slices into their reference
// parameters (docs/design/0025-translator-lifetimes.md decision 3): the
// parameters become views or references and the results reference types
// with elided lifetimes (the result borrows every reference argument).
// When a call site fails to check because of that, the repair loop
// narrows the signature: a named lifetime on exactly the parameters the
// returned values come from.

// refFunc is a function whose slice/pointer results borrow parameters.
type refFunc struct {
	fn       *types.Func
	decl     *ast.FuncDecl
	results  map[int]bool        // result index -> written through by a caller
	sources  map[*types.Var]bool // parameters the returned values come from
	required map[*types.Var]mode // minimum mode of each source parameter
	narrowed bool                // repair decision: named lifetime on sources
	life     string              // the lifetime name when narrowed
}

// planRefFuncs finds functions (not methods) every return of whose slice
// or pointer result derives from a slice or pointer parameter, at least
// one of them through a sub-slice or an address.
func (t *translator) planRefFuncs() {
	t.refFuncs = map[*types.Func]*refFunc{}
	t.resultDirs = map[*ast.FuncDecl]map[*types.Var]bool{}
	directed := map[*types.Func]bool{}
	for _, fn := range t.funcList {
		if fd := t.funcs[fn]; fd.Body != nil && t.planResultBorrows(fn, fd) {
			directed[fn] = true
		}
	}
	// a parameter narrowed by a call of a function planned later
	// (narrowedParam) is seen on the next round
	for round := 0; round < 4; round++ {
		before := len(t.refFuncs)
		t.planRefFuncsRound(directed)
		if len(t.refFuncs) == before {
			break
		}
	}
}

func (t *translator) planRefFuncsRound(directed map[*types.Func]bool) {
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if directed[fn] || t.refFuncs[fn] != nil {
			continue
		}
		if fd.Recv != nil || fd.Type.Results == nil || fd.Type.TypeParams != nil || fd.Body == nil {
			continue
		}
		sig := fn.Type().(*types.Signature)
		rf := &refFunc{fn: fn, decl: fd, results: map[int]bool{}, sources: map[*types.Var]bool{}, required: map[*types.Var]mode{}}
		for i := 0; i < sig.Results().Len(); i++ {
			rty := sig.Results().At(i).Type()
			switch rty.Underlying().(type) {
			case *types.Slice:
			case *types.Pointer:
				if !t.isBox(rty) {
					continue
				}
			default:
				continue
			}
			srcs, ok := t.resultSources(fd, i)
			if !ok {
				continue
			}
			rf.results[i] = t.resultWritten(fn, i)
			for v := range srcs {
				rf.sources[v] = true
				m := mView
				if _, isPtr := v.Type().(*types.Pointer); isPtr {
					m = mRef
				}
				if rf.results[i] {
					m = mutOf(m)
				}
				if prev, ok := rf.required[v]; ok {
					m = joinMode(prev, m)
				}
				rf.required[v] = m
			}
		}
		if len(rf.results) == 0 {
			continue
		}
		for v := range rf.sources {
			if t.escapesOtherwise(fd, v) {
				rf = nil
				break
			}
		}
		if rf != nil {
			t.refFuncs[fn] = rf
		}
	}
}

func mutOf(m mode) mode {
	switch m {
	case mView:
		return mMutView
	case mRef:
		return mMut
	}
	return m
}

// resultSources returns the parameters result i is derived from in every
// return statement of fd, requiring at least one sub-slice or address
// (a function returning only its parameter keeps passing ownership).
func (t *translator) resultSources(fd *ast.FuncDecl, i int) (map[*types.Var]bool, bool) {
	srcs := map[*types.Var]bool{}
	ok, any, interior := true, false, false
	nres := fd.Type.Results.NumFields()
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) != nres {
				ok = false // bare returns of named results, f(g()) returns
				return false
			}
			any = true
			vs, in, good := t.paramDerived(fd, n.Results[i], 0)
			if !good {
				ok = false
			}
			interior = interior || in
			for _, v := range vs {
				srcs[v] = true
			}
		}
		return true
	})
	return srcs, ok && any && interior && len(srcs) > 0
}

// paramDerived reports whether e is data of slice or pointer parameters
// of fd (p, p[a:b], &p[i], &p[i].f, &p.f, or a local assigned only such
// values), which parameters, and whether it is an interior part (a
// sub-slice or an address) rather than the parameter itself.
func (t *translator) paramDerived(fd *ast.FuncDecl, e ast.Expr, depth int) ([]*types.Var, bool, bool) {
	if depth > 6 {
		return nil, false, false
	}
	switch x := unparen(e).(type) {
	case *ast.Ident:
		v, _ := t.info.Uses[x].(*types.Var)
		if v == nil {
			return nil, false, false
		}
		if t.resultDirs[fd][v] {
			return []*types.Var{v}, false, true // //gbc:result borrows(v)
		}
		if t.isParamOf(v, fd) {
			switch v.Type().Underlying().(type) {
			case *types.Slice:
				// a parameter narrowed only to views of itself is an
				// interior part (0072 decision 8: tlog's leafProof)
				return []*types.Var{v}, t.narrowedParam(fd, v), true
			case *types.Pointer:
				if t.isBox(v.Type()) {
					return []*types.Var{v}, false, true
				}
			}
			return nil, false, false
		}
		if t.global(v) {
			return nil, false, false
		}
		// a local assigned only derived values
		var out []*types.Var
		ok, n, interior := true, 0, false
		ast.Inspect(fd.Body, func(nd ast.Node) bool {
			switch as := nd.(type) {
			case *ast.AssignStmt:
				for k, l := range as.Lhs {
					id, isID := l.(*ast.Ident)
					if !isID || (t.info.Defs[id] != v && t.info.Uses[id] != v) {
						continue
					}
					if len(as.Lhs) != len(as.Rhs) {
						// th, rest := f(lo, hi, p): a result borrowing
						// a derived argument (0072 decision 8)
						vs, good := t.callDerived(fd, as, k, depth+1)
						ok = ok && good
						interior = interior || good
						out = append(out, vs...)
						n++
						continue
					}
					vs, in, good := t.paramDerived(fd, as.Rhs[k], depth+1)
					ok = ok && good
					interior = interior || in
					out = append(out, vs...)
					n++
				}
			case *ast.ValueSpec:
				for k, nm := range as.Names {
					if t.info.Defs[nm] == v {
						if k >= len(as.Values) {
							ok = false
							continue
						}
						vs, in, good := t.paramDerived(fd, as.Values[k], depth+1)
						ok = ok && good
						interior = interior || in
						out = append(out, vs...)
						n++
					}
				}
			}
			return true
		})
		return out, interior, ok && n > 0
	case *ast.SelectorExpr:
		// a slice or pointer field of the //gbc:result source (x.items):
		// data the source owns (not inferred without the directive)
		if len(t.resultDirs[fd]) == 0 {
			return nil, false, false
		}
		vs, ok := t.placeOfParam(fd, x, depth+1)
		return vs, false, ok
	case *ast.SliceExpr:
		if _, isStr := t.typeOf(x.X).Underlying().(*types.Basic); isStr {
			return nil, false, false
		}
		if len(t.resultDirs[fd]) == 0 && t.resizes(x) {
			return nil, false, false // return s[:hi]: moved and resized (0066 decision 1)
		}
		vs, _, ok := t.paramDerived(fd, x.X, depth+1)
		return vs, true, ok
	case *ast.IndexExpr:
		// an element holding a pointer or a slice, of a map, slice or
		// array of the //gbc:result source (x[k], x.byName[k]): data
		// the source owns, lent in place (0045 decision 6; not inferred
		// without the directive)
		if len(t.resultDirs[fd]) == 0 || entryKind(t.typeOf(x)) == "" {
			return nil, false, false
		}
		switch u := t.typeOf(x.X).Underlying().(type) {
		case *types.Map, *types.Slice:
		case *types.Array:
			vs, ok := t.placeOfParam(fd, x.X, depth+1)
			return vs, true, ok
		case *types.Pointer:
			if _, isArr := u.Elem().Underlying().(*types.Array); !isArr {
				return nil, false, false
			}
		default:
			return nil, false, false
		}
		vs, _, ok := t.paramDerived(fd, x.X, depth+1)
		return vs, true, ok
	case *ast.UnaryExpr:
		if x.Op != token.AND {
			return nil, false, false
		}
		vs, ok := t.placeOfParam(fd, x.X, depth+1)
		return vs, true, ok
	case *ast.CallExpr:
		// z.Set(x) of a receiver-returning method: data of z
		// (0070 decision 2)
		if r := t.recvReturnRecv(x); r != nil {
			return t.paramDerived(fd, r, depth+1)
		}
		return nil, false, false
	case *ast.StarExpr:
		// the slice or pointer a pointer source points to ((*xs)[i]
		// with xs *[]T): data of the //gbc:result source (not inferred
		// without the directive)
		if len(t.resultDirs[fd]) == 0 {
			return nil, false, false
		}
		vs, ok := t.placeOfParam(fd, x, depth+1)
		return vs, true, ok
	}
	return nil, false, false
}

// placeOfParam: a place inside a slice or pointer parameter (p[i], p[i].f,
// p.f, (*p).f).
func (t *translator) placeOfParam(fd *ast.FuncDecl, e ast.Expr, depth int) ([]*types.Var, bool) {
	if depth > 8 {
		return nil, false
	}
	switch x := unparen(e).(type) {
	case *ast.IndexExpr:
		if _, isMap := t.typeOf(x.X).Underlying().(*types.Map); isMap {
			return nil, false
		}
		if _, isArr := t.typeOf(x.X).Underlying().(*types.Array); isArr {
			return t.placeOfParam(fd, x.X, depth+1)
		}
		vs, _, ok := t.paramDerived(fd, x.X, depth+1)
		return vs, ok
	case *ast.SelectorExpr:
		if s := t.info.Selections[x]; s == nil || s.Kind() != types.FieldVal {
			return nil, false
		}
		if _, isPtr := t.typeOf(x.X).Underlying().(*types.Pointer); isPtr {
			vs, _, ok := t.paramDerived(fd, x.X, depth+1)
			return vs, ok
		}
		return t.placeOfParam(fd, x.X, depth+1)
	case *ast.StarExpr:
		vs, _, ok := t.paramDerived(fd, x.X, depth+1)
		return vs, ok
	}
	return nil, false
}

// escapesOtherwise reports whether parameter v is stored, appended or
// assigned outside the return statements of fd: then it stays owned.
func (t *translator) escapesOtherwise(fd *ast.FuncDecl, v *types.Var) bool {
	for _, u := range t.uses[v] {
		if u.Pos() < fd.Pos() || u.End() > fd.End() {
			continue
		}
		inReturn := false
		for n := t.parent[u]; n != nil; n = t.parent[n] {
			if _, ok := n.(*ast.ReturnStmt); ok {
				inReturn = true
				break
			}
			if _, ok := n.(ast.Stmt); ok {
				break
			}
		}
		if inReturn {
			continue
		}
		switch p := t.parent[u].(type) {
		case *ast.AssignStmt:
			for _, r := range p.Rhs {
				if r == ast.Expr(u) {
					// x := p as a derived local is fine; x = p into
					// anything else (a field, a global) escapes
					if len(p.Lhs) == len(p.Rhs) {
						if id, ok := p.Lhs[0].(*ast.Ident); ok && (p.Tok == token.DEFINE || t.info.Uses[id] != nil) {
							if lv, _ := t.info.ObjectOf(id).(*types.Var); lv != nil && !t.global(lv) {
								continue
							}
						}
					}
					return true
				}
			}
			for _, l := range p.Lhs {
				if l == ast.Expr(u) && !t.narrowedParam(fd, v) {
					return true // the parameter is reassigned
				}
			}
		case *ast.CompositeLit, *ast.KeyValueExpr, *ast.SendStmt:
			return true
		case *ast.CallExpr:
			if b, ok := t.builtinName(p); ok && b == "append" {
				return true
			}
			if _, isGo := t.parent[p].(*ast.GoStmt); isGo {
				return true
			}
		}
	}
	return false
}

// forcedMode is the minimum mode of a parameter a reference result comes
// from; its escape through the returns does not make it owned.
func (t *translator) forcedMode(v *types.Var) (mode, bool) {
	for _, fn := range t.funcList {
		if x := t.idxFuncs[fn]; x != nil && x.param == v {
			return mView, true // returns an index into v (decision 4)
		}
		if rf := t.refFuncs[fn]; rf != nil {
			if m, ok := rf.required[v]; ok {
				return m, true
			}
		}
	}
	return 0, false
}

// refParamEffects: the effects of a source parameter's uses outside the
// return statements; what the returns do to it is its required mode.
func (t *translator) refParamEffects(v *types.Var) effect {
	var e effect
	for _, id := range t.uses[v] {
		inReturn, called := false, false
		for n := t.parent[id]; n != nil; n = t.parent[n] {
			if se, ok := n.(*ast.SelectorExpr); ok {
				if c, ok := t.parent[se].(*ast.CallExpr); ok && c.Fun == ast.Expr(se) && t.recvReturnRecv(c) != nil {
					called = true // return z.Add(x, y): the call's effect on z (0070)
				}
			}
			if _, ok := n.(*ast.ReturnStmt); ok {
				inReturn = true
				break
			}
			if _, ok := n.(ast.Stmt); ok {
				break
			}
		}
		if inReturn && !called {
			e |= effRead
			continue
		}
		e |= t.useEffect(id)
	}
	return e &^ effEscape
}

// sortedRefFuncs lists the planned functions in source order.
func (t *translator) sortedRefFuncs() []*refFunc {
	var out []*refFunc
	for _, fn := range t.funcList {
		if rf := t.refFuncs[fn]; rf != nil {
			out = append(out, rf)
		}
	}
	return out
}

// genRefFuncs rewrites the result types and returns of planned functions,
// and their lifetime when narrowed.
func (t *translator) genRefFuncs(f *ast.File) {
	for _, rf := range t.sortedRefFuncs() {
		fd := rf.decl
		if t.fileIndex(fd.Pos()) != t.fileIndex(f.Pos()) {
			continue
		}
		life := ""
		if rf.narrowed {
			life = rf.life
			t.insertLifeParams(fd, life+" lifetime")
		}
		k := 0
		for _, fl := range fd.Type.Results.List {
			n := len(fl.Names)
			if n == 0 {
				n = 1
			}
			mut, isRef := rf.results[k]
			if isRef && n == 1 {
				t.replaceNode(fl.Type, t.refResultType(t.typeOf(fl.Type), mut, life))
				if mut {
					t.mutRefReturns(fd, k)
				}
				t.placeReturns(fd, k, mut)
			}
			k += n
		}
	}
}

func (t *translator) refResultType(ty types.Type, mut bool, life string) string {
	suffix := "]"
	if life != "" {
		suffix = ", " + life + "]"
	}
	switch u := ty.Underlying().(type) {
	case *types.Slice:
		if mut {
			return "mutview[" + t.gbcType(u.Elem()) + suffix
		}
		return "view[" + t.gbcType(u.Elem()) + suffix
	case *types.Pointer:
		if mut {
			return "mut[" + t.gbcType(u.Elem()) + suffix
		}
		return "ref[" + t.gbcType(u.Elem()) + suffix
	}
	return t.gbcType(ty)
}

// mutRefReturns writes the returns of a mutable result i as mut(...):
// &x becomes mut(x), a sub-slice mut(x[a:b]).
func (t *translator) mutRefReturns(fd *ast.FuncDecl, i int) {
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if i >= len(n.Results) {
				return true
			}
			switch r := unparen(n.Results[i]).(type) {
			case *ast.UnaryExpr:
				if r.Op == token.AND {
					t.replaceRange(r.Pos(), r.X.Pos(), "mut(")
					t.insertAt(r.End(), ")")
				}
			case *ast.SliceExpr:
				t.wrapNode(r, "mut(", ")", lvAdapt)
			}
		}
		return true
	})
}

// entryKind: "box" for a pointer an element or field owns (a box in
// GBC), "slice" for a slice, "" otherwise.
func entryKind(ty types.Type) string {
	switch ty.Underlying().(type) {
	case *types.Pointer:
		return "box"
	case *types.Slice:
		return "slice"
	}
	return ""
}

// placeReturns lends the places returned as result i of a //gbc:result
// function: an element or field holding a box is returned as &*e
// (mut(*e)), one holding a slice as e[:] (mut(e[:])), so the result
// borrows the data in place (0045 decision 6).
func (t *translator) placeReturns(fd *ast.FuncDecl, i int, mut bool) {
	if len(t.resultDirs[fd]) == 0 {
		return
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if i >= len(n.Results) {
				return true
			}
			r := unparen(n.Results[i])
			switch r := r.(type) {
			case *ast.IndexExpr:
			case *ast.SelectorExpr:
				if s := t.info.Selections[r]; s == nil || s.Kind() != types.FieldVal {
					return true
				}
			default:
				return true
			}
			switch entryKind(t.typeOf(r)) {
			case "box":
				if !t.isBox(t.typeOf(r)) {
					return true
				}
				if mut {
					t.wrapNode(r, "mut(*", ")", lvAdapt)
				} else {
					t.wrapNode(r, "&*", "", lvAdapt)
				}
			case "slice":
				if mut {
					t.wrapNode(r, "mut(", "[:])", lvAdapt)
				} else {
					t.wrapNode(r, "", "[:]", lvAdapt)
				}
			}
		}
		return true
	})
}

// paramLifetime is the lifetime a parameter's type names, if any: the
// receiver's struct lifetime (0025 decision 1) or a narrowed function's.
func (t *translator) paramLifetime(v *types.Var) string {
	if l := t.reflHelperParamLife(v); l != "" {
		return l // a reflect helper's MutValue[a] result (0075 decision 2)
	}
	if _, ok := t.lifeParams[v]; ok {
		if l := t.lifeParamNames[v]; l != "" {
			return l
		}
		return "a"
	}
	for _, rf := range t.sortedRefFuncs() {
		if rf.narrowed && rf.sources[v] {
			return rf.life
		}
	}
	return ""
}

// narrowFor is the repair step: a GBC diagnostic whose note says a value
// "is borrowed here" at an argument of a planned function, for a
// parameter its results do not come from, narrows that function.
func (t *translator) narrowFor(outs []*rendered, d gbcDiag) bool {
	changed := false
	for _, note := range d.notes {
		if !borrowedHereRe.MatchString(note.msg) {
			continue
		}
		pos := t.goPos(outs, note.file, note.off)
		if !pos.IsValid() {
			continue
		}
		call, idx := t.callArgAt(pos)
		if call == nil {
			continue
		}
		rf := t.refFuncs[t.calleeFunc(call)]
		if rf == nil || rf.narrowed || rf.decl.Recv != nil {
			continue
		}
		sig := rf.fn.Type().(*types.Signature)
		if idx >= sig.Params().Len() || rf.sources[sig.Params().At(idx)] {
			continue // the result does borrow this argument
		}
		t.narrow(rf)
		changed = true
	}
	return changed
}

// narrow names a lifetime on the source parameters of rf: the first of
// a, b, c, ... that is not the name of a parameter.
func (t *translator) narrow(rf *refFunc) {
	taken := map[string]bool{}
	sig := rf.fn.Type().(*types.Signature)
	for i := 0; i < sig.Params().Len(); i++ {
		taken[sig.Params().At(i).Name()] = true
	}
	for i := 0; i < sig.TypeParams().Len(); i++ {
		taken[sig.TypeParams().At(i).Obj().Name()] = true
	}
	for c := 'a'; c <= 'z'; c++ {
		if !taken[string(c)] {
			rf.life = string(c)
			break
		}
	}
	rf.narrowed = true
}

// insertLifeParams declares lifetimes on fd: after its type parameters
// when it is generic (0026 decision 1), else in a list of their own.
func (t *translator) insertLifeParams(fd *ast.FuncDecl, decl string) {
	if fd.Type.TypeParams != nil {
		t.insertAt(fd.Type.TypeParams.Closing, ", "+decl)
		return
	}
	t.insertAt(fd.Name.End(), "["+decl+"]")
}

// narrowedParams lists, in parameter order, the parameters a narrowed
// function names its lifetime on (for tests).
func (rf *refFunc) narrowedParams() []string {
	var out []string
	sig := rf.fn.Type().(*types.Signature)
	for i := 0; i < sig.Params().Len(); i++ {
		if rf.sources[sig.Params().At(i)] {
			out = append(out, sig.Params().At(i).Name())
		}
	}
	return out
}

// callArgAt finds the call one of whose arguments contains pos, and the
// argument's index.
func (t *translator) callArgAt(pos token.Pos) (*ast.CallExpr, int) {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil, -1
	}
	var best *ast.CallExpr
	idx := -1
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if n == nil || pos < n.Pos() || pos >= n.End() {
			return false
		}
		if c, ok := n.(*ast.CallExpr); ok {
			for i, a := range c.Args {
				if pos >= a.Pos() && pos < a.End() {
					best, idx = c, i
				}
			}
		}
		return true
	})
	return best, idx
}

// narrowedParam reports whether slice parameter v of fd is reassigned,
// and only to views of itself: v = v[a:b], or "..., v, ... = f(..., v,
// ...)" with f's result borrowing the parameter v is passed for (a
// refFunc, or fd itself: recursion, verified by the checker). A
// parameter only ever resized (v = v[:hi], 0066 decision 1's in-place
// resize of an owned slice, regexp/syntax's cleanClass) is not narrowed:
// it stays owned, and so does a result returning it.
func (t *translator) narrowedParam(fd *ast.FuncDecl, v *types.Var) bool {
	n, ok, resizes := 0, true, 0
	ast.Inspect(fd.Body, func(nd ast.Node) bool {
		as, isAs := nd.(*ast.AssignStmt)
		if !isAs || !ok {
			return ok
		}
		for k, l := range as.Lhs {
			id, isID := unparen(l).(*ast.Ident)
			if !isID || t.info.Uses[id] != types.Object(v) {
				continue
			}
			n++
			switch {
			case as.Tok != token.ASSIGN && as.Tok != token.DEFINE:
				ok = false
			case len(as.Lhs) == len(as.Rhs):
				se, isSE := unparen(as.Rhs[k]).(*ast.SliceExpr)
				x, isX := ast.Expr(nil), false
				if isSE {
					x = unparen(se.X)
					_, isX = x.(*ast.Ident)
				}
				if !isX || t.info.Uses[x.(*ast.Ident)] != types.Object(v) {
					ok = false
				} else if t.resizeForm(se) {
					resizes++
				}
			case len(as.Rhs) == 1:
				if !t.callNarrows(fd, as, k, v) {
					ok = false
				}
			default:
				ok = false
			}
		}
		return ok
	})
	return ok && n > resizes
}

// callNarrows: as is "... = f(...)", Lhs[k] is v, f's result k borrows
// the parameter v is passed for.
func (t *translator) callNarrows(fd *ast.FuncDecl, as *ast.AssignStmt, k int, v *types.Var) bool {
	call, ok := unparen(as.Rhs[0]).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := t.calleeFunc(call)
	if fn == nil {
		return false
	}
	sig := fn.Type().(*types.Signature)
	if sig.Results().Len() != len(as.Lhs) || sig.Variadic() {
		return false
	}
	rf := t.refFuncs[fn]
	self := t.funcs[fn] == fd
	if !self && (rf == nil || rf.narrowed) {
		return false
	}
	if rf != nil {
		if _, ok := rf.results[k]; !ok {
			return false
		}
	}
	for j, a := range call.Args {
		id, ok := unparen(a).(*ast.Ident)
		if !ok || t.info.Uses[id] != types.Object(v) || j >= sig.Params().Len() {
			continue
		}
		if self || rf.sources[sig.Params().At(j)] {
			return true
		}
	}
	return false
}

// callDerived: as is "... = f(...)" with Lhs[k] taking a result of f that
// borrows its source parameters (a refFunc, or fd itself), and the
// arguments passed for them are data of fd's parameters.
func (t *translator) callDerived(fd *ast.FuncDecl, as *ast.AssignStmt, k, depth int) ([]*types.Var, bool) {
	if len(as.Rhs) != 1 {
		return nil, false
	}
	call, ok := unparen(as.Rhs[0]).(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	fn := t.calleeFunc(call)
	if fn == nil {
		return nil, false
	}
	sig := fn.Type().(*types.Signature)
	if sig.Results().Len() != len(as.Lhs) || sig.Variadic() {
		return nil, false
	}
	rf := t.refFuncs[fn]
	self := t.funcs[fn] == fd
	if !self && (rf == nil || rf.narrowed) {
		return nil, false
	}
	if rf != nil {
		if _, ok := rf.results[k]; !ok {
			return nil, false
		}
	}
	var out []*types.Var
	for j, a := range call.Args {
		if j >= sig.Params().Len() {
			return nil, false
		}
		p := sig.Params().At(j)
		if self {
			if _, isSlice := p.Type().Underlying().(*types.Slice); !isSlice {
				continue
			}
		} else if !rf.sources[p] {
			continue
		}
		vs, _, good := t.paramDerived(fd, a, depth)
		if !good {
			return nil, false
		}
		out = append(out, vs...)
	}
	return out, len(out) > 0
}
