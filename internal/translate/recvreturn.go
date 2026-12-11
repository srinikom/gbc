package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// Receiver-returning methods and temporary receivers
// (docs/design/0070-math-big.md decision 2). A method with a pointer
// receiver z whose every return returns z, or a call of a
// receiver-returning method on z, and that never assigns z, returns its
// receiver: its result borrows the receiver (as with //gbc:result
// borrows(z)); one that also stores z (escapesOtherwise) does not. A
// call of such a method on a temporary box (new(T),
// &T{...}, a call returning an owned *T) would leave the result
// borrowing a value dropped at the end of the statement; in the
// statement forms x := R.M(...), var x = R.M(...), x = R.M(...) and
// return R.M(...) the translator binds the temporary first:
// x := R; x.M(...). Other methods whose result borrows the receiver
// (SetString's z or nil) get a hidden variable in definitions:
// gbcRecvN := R; x, ok := gbcRecvN.M(...).

// planRecvReturns finds the package's receiver-returning methods (a
// greatest fixed point: methods returning each other's calls on z
// stay receiver-returning).
func (t *translator) planRecvReturns() {
	t.recvReturns = map[*types.Func]bool{}
	cands := map[*types.Func]*types.Var{}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv == nil || fd.Body == nil || len(fd.Recv.List) != 1 || len(fd.Recv.List[0].Names) != 1 || fd.Type.TypeParams != nil {
			continue
		}
		sig := fn.Type().(*types.Signature)
		if _, ptr := sig.Recv().Type().(*types.Pointer); !ptr || sig.Results().Len() != 1 || !types.Identical(sig.Results().At(0).Type(), sig.Recv().Type()) {
			continue
		}
		if t.hasResultDir(fd) || t.unsupportedFns[fn] != nil { // a stripped body returns nothing
			continue
		}
		z, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
		// a method that also stores its receiver (r.byName[n] = r) or
		// reassigns it does not just return it: its result is not a
		// borrow of the receiver, and the store is the checker's to
		// report (0072 decision 3)
		if z == nil || t.assignsVar(fd.Body, z) || t.escapesOtherwise(fd, z) {
			continue
		}
		cands[fn] = z
		t.recvReturns[fn] = true
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range t.funcList {
			z := cands[fn]
			if z == nil || !t.recvReturns[fn] {
				continue
			}
			if !t.returnsRecv(t.funcs[fn].Body, z) {
				t.recvReturns[fn] = false
				changed = true
			}
		}
	}
	for fn, ok := range t.recvReturns {
		if !ok {
			delete(t.recvReturns, fn)
		}
	}
}

func (t *translator) hasResultDir(fd *ast.FuncDecl) bool {
	for _, d := range t.directives {
		if d.Name == "result" && d.Node == ast.Node(fd) {
			return true
		}
	}
	return false
}

// assignsVar: body assigns v or takes its address.
func (t *translator) assignsVar(body *ast.BlockStmt, v *types.Var) bool {
	found := false
	is := func(e ast.Expr) bool {
		id, ok := unparen(e).(*ast.Ident)
		return ok && t.info.Uses[id] == v
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				if is(l) {
					found = true
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && is(n.X) {
				found = true
			}
		case *ast.IncDecStmt:
			if is(n.X) {
				found = true
			}
		}
		return !found
	})
	return found
}

// returnsRecv: every return in body (outside function literals)
// returns z or a receiver-returning call on z.
func (t *translator) returnsRecv(body *ast.BlockStmt, z *types.Var) bool {
	ok := true
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) != 1 || !t.isRecvOf(n.Results[0], z) {
				ok = false
			}
		}
		return ok
	})
	return ok
}

// isRecvOf: e is z, or a receiver-returning call whose receiver is.
func (t *translator) isRecvOf(e ast.Expr, z *types.Var) bool {
	switch x := unparen(e).(type) {
	case *ast.Ident:
		return t.info.Uses[x] == z
	case *ast.CallExpr:
		if r := t.recvReturnRecv(x); r != nil {
			return t.isRecvOf(r, z)
		}
	}
	return false
}

// returnsReceiver reports whether method fn returns its receiver: a
// method of a translated package (planRecvReturns) or of the standard
// library (its summary).
func (t *translator) returnsReceiver(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	if t.recvReturns[fn] {
		return true
	}
	if fn.Pkg() != nil && !t.localPkgs[fn.Pkg()] {
		if s := stdSigFor(qualifiedName(fn)); s != nil {
			return s.recvResult
		}
	}
	return false
}

// recvReturnRecv returns the receiver expression of call when call is
// a method call of a receiver-returning method.
func (t *translator) recvReturnRecv(call *ast.CallExpr) ast.Expr {
	se, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.MethodVal {
		return nil
	}
	fn, _ := sel.Obj().(*types.Func)
	if fn == nil || !t.returnsReceiver(fn.Origin()) {
		return nil
	}
	return se.X
}

// borrowsReceiver reports whether method fn's first result borrows its
// receiver without being the receiver (SetString: z or nil).
func (t *translator) borrowsReceiver(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	if rf := t.refFuncs[fn]; rf != nil {
		if fd := t.funcs[fn]; fd != nil && fd.Recv != nil && len(fd.Recv.List[0].Names) == 1 {
			z, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
			_, first := rf.results[0]
			return z != nil && rf.sources[z] && first
		}
		return false
	}
	if fn.Pkg() != nil && !t.localPkgs[fn.Pkg()] {
		if s := stdSigFor(qualifiedName(fn)); s != nil {
			return s.recvBorrow
		}
	}
	return false
}

// tempBox: e is a temporary owned box (new(T), &T{...}, or a call
// returning an owned *T), or a temporary arc handle of a //gbc:shared
// arc type (new(expvar.Map).Init(), M81 T5).
func (t *translator) tempBox(e ast.Expr) bool {
	e = unparen(e)
	if ty := t.typeOf(e); !t.isBox(ty) && !t.arcElem(ty) {
		return false
	}
	switch x := e.(type) {
	case *ast.UnaryExpr:
		_, lit := unparen(x.X).(*ast.CompositeLit)
		return x.Op == token.AND && lit
	case *ast.CallExpr:
		if b, ok := t.builtinName(x); ok {
			return b == "new"
		}
		if tv, ok := t.info.Types[x.Fun]; ok && tv.IsType() {
			return false
		}
		if t.recvReturnRecv(x) != nil {
			return false // a borrow of its receiver
		}
		fn := t.calleeFunc(x)
		if fn == nil {
			return false
		}
		if _, borrowed := t.refFuncs[fn]; borrowed {
			return false
		}
		if fn.Pkg() != nil && !t.localPkgs[fn.Pkg()] {
			if s := stdSigFor(qualifiedName(fn)); s == nil || s.recvBorrow {
				return false
			}
		}
		return true
	}
	return false
}

// chainTemp returns the innermost receiver of a chain of
// receiver-returning calls ending in call, and whether it is a
// temporary box.
func (t *translator) chainTemp(call *ast.CallExpr) (ast.Expr, bool) {
	r := t.recvReturnRecv(call)
	if r == nil {
		return nil, false
	}
	for {
		c, ok := unparen(r).(*ast.CallExpr)
		if !ok {
			break
		}
		inner := t.recvReturnRecv(c)
		if inner == nil {
			break
		}
		r = inner
	}
	return r, t.tempBox(r)
}

// genTempRecv binds the temporary receiver of a receiver-returning call
// in the statement forms of 0070 decision 2.
func (t *translator) genTempRecv(n ast.Node) {
	switch s := n.(type) {
	case *ast.AssignStmt:
		if len(s.Rhs) != 1 {
			return
		}
		call, ok := unparen(s.Rhs[0]).(*ast.CallExpr)
		if !ok {
			return
		}
		if host := t.initHost(s); host != nil {
			// if x := new(T).M(); ...: R is the header's first effect,
			// so it is bound just before the header statement
			if r, tmp := t.chainTemp(call); tmp {
				t.edFor(host).hoistAt(t.off(host.Pos()), keyHoist, t.off(r.Pos()), t.off(r.End()), t.recvTempName())
			} else if s.Tok == token.DEFINE {
				t.hiddenTempAt(host, call)
			}
			return
		}
		if len(s.Lhs) == 1 && (s.Tok == token.DEFINE || s.Tok == token.ASSIGN) && !isBlank(s.Lhs[0]) {
			if _, isID := s.Lhs[0].(*ast.Ident); s.Tok == token.ASSIGN && !t.isPath(s.Lhs[0]) || s.Tok == token.DEFINE && !isID {
				return
			}
			if r, tmp := t.chainTemp(call); tmp {
				if t.mentionsName(call, r, rootName(s.Lhs[0])) {
					t.bindTempVia(s, r)
				} else {
					t.bindTemp(s, r, t.srcOf(s.Lhs[0]), "")
				}
				return
			}
		}
		if s.Tok == token.DEFINE {
			t.hiddenTemp(s, call)
		}
	case *ast.DeclStmt:
		gd, ok := s.Decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR || len(gd.Specs) != 1 {
			return
		}
		vs := gd.Specs[0].(*ast.ValueSpec)
		if len(vs.Values) != 1 {
			return
		}
		call, ok := unparen(vs.Values[0]).(*ast.CallExpr)
		if !ok {
			return
		}
		if len(vs.Names) == 1 && vs.Names[0].Name != "_" {
			if r, tmp := t.chainTemp(call); tmp {
				if t.mentionsName(call, r, vs.Names[0].Name) {
					t.bindTempVia(s, r)
				} else {
					t.bindTemp(s, r, vs.Names[0].Name, "")
				}
				return
			}
		}
		t.hiddenTemp(s, call)
	case *ast.ReturnStmt:
		if len(s.Results) != 1 {
			return
		}
		call, ok := unparen(s.Results[0]).(*ast.CallExpr)
		if !ok {
			return
		}
		if _, ok := t.parent[s].(*ast.BlockStmt); !ok {
			if _, ok := t.parent[s].(*ast.CaseClause); !ok {
				return
			}
		}
		if r, tmp := t.chainTemp(call); tmp {
			t.bindTempVia(s, r) // return R.M(args) -> name := R; name.M(args); return name
		}
	}
}

// bindTemp splits stmt after the temporary receiver r: "R; name.M(...)"
// and appends post after the statement.
func (t *translator) bindTemp(stmt ast.Stmt, r ast.Expr, name, post string) {
	p := t.parent[r]
	for {
		if pe, ok := p.(*ast.ParenExpr); ok {
			p = t.parent[pe]
			continue
		}
		break
	}
	se, ok := p.(*ast.SelectorExpr)
	if !ok {
		return
	}
	// the "." between R (with any parentheses around it) and the method
	t.replaceRange(se.X.End(), se.Sel.Pos(), "; "+name+".")
	if post != "" {
		t.insertAt(stmt.End(), post)
	}
}

// bindTempVia binds the temporary receiver r of stmt to a fresh name
// and completes the statement with it: "x = R.M(args)" becomes
// "name := R; name.M(args); x = name" (used when the call names x, and
// for return).
func (t *translator) bindTempVia(stmt ast.Stmt, r ast.Expr) {
	switch t.parent[stmt].(type) {
	case *ast.BlockStmt, *ast.CaseClause:
	default:
		return
	}
	name := t.recvTempName()
	head := string(t.srcs[t.fileIndex(stmt.Pos())][t.off(stmt.Pos()):t.off(r.Pos())])
	t.replaceRange(stmt.Pos(), r.Pos(), name+" := ")
	t.bindTemp(stmt, r, name, "; "+head+name)
}

// hiddenTemp: x, ok := R.M(...) with M's first result borrowing its
// temporary receiver R becomes gbcRecvN := R; x, ok := gbcRecvN.M(...).
func (t *translator) hiddenTemp(stmt ast.Stmt, call *ast.CallExpr) {
	t.hiddenTempAt(stmt, call)
}

// initHost: s is the init statement of an if, switch or for statement
// that is itself in a block or case clause (not an else-if); it returns
// that statement, before which the init's temporary receiver is bound
// (the receiver is the header's first evaluation).
func (t *translator) initHost(s ast.Stmt) ast.Stmt {
	var host ast.Stmt
	switch h := t.parent[s].(type) {
	case *ast.IfStmt:
		if h.Init == s {
			host = h
		}
	case *ast.SwitchStmt:
		if h.Init == s {
			host = h
		}
	case *ast.TypeSwitchStmt:
		if h.Init == s {
			host = h
		}
	case *ast.ForStmt:
		if h.Init == s {
			host = h
		}
	}
	if host == nil {
		return nil
	}
	switch t.parent[host].(type) {
	case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
		return host
	}
	return nil
}

// hiddenTempAt binds call's temporary receiver to a hidden variable
// declared before stmt.
func (t *translator) hiddenTempAt(stmt ast.Stmt, call *ast.CallExpr) {
	se, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return
	}
	fn := t.calleeFunc(call)
	if fn == nil || t.returnsReceiver(fn) || !t.borrowsReceiver(fn) || !t.tempBox(se.X) {
		return
	}
	if _, ok := t.parent[stmt].(*ast.BlockStmt); !ok {
		if _, ok := t.parent[stmt].(*ast.CaseClause); !ok {
			return
		}
	}
	name := t.recvTempName()
	t.edFor(stmt).hoistAt(t.off(stmt.Pos()), keyHoist, t.off(se.X.Pos()), t.off(se.X.End()), name)
}

func (t *translator) recvTempName() string {
	t.aliasTmp++
	name := fmt.Sprintf("gbcRecv%d", t.aliasTmp)
	for t.usedName(name) {
		t.aliasTmp++
		name = fmt.Sprintf("gbcRecv%d", t.aliasTmp)
	}
	return name
}

// isPath: e is a place path (pathOf).
func (t *translator) isPath(e ast.Expr) bool {
	_, ok := t.pathOf(e)
	return ok
}

// rootName is the variable name a place path starts with.
func rootName(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// mentionsName: call, outside its temporary receiver r, names an
// identifier name; binding the temporary to name first would change
// what that identifier denotes (x = new(T).Neg(x)).
func (t *translator) mentionsName(call *ast.CallExpr, r ast.Expr, name string) bool {
	found := false
	ast.Inspect(call, func(n ast.Node) bool {
		if n == ast.Node(r) || found {
			return false
		}
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			if _, sel := t.parent[id].(*ast.SelectorExpr); sel && t.parent[id].(*ast.SelectorExpr).Sel == id {
				return true // a field or method name
			}
			found = true
		}
		return true
	})
	return found
}

// tempRecvAt returns the temporary receiver (its Go source) of a
// receiver-returning call starting at pos, or "".
func (t *translator) tempRecvAt(pos token.Pos) string {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return ""
	}
	out := ""
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if out != "" || n == nil || n.Pos() > pos || n.End() <= pos {
			return out == "" && n != nil && n.Pos() <= pos && pos < n.End()
		}
		if c, ok := n.(*ast.CallExpr); ok && c.Pos() == pos {
			if r, tmp := t.chainTemp(c); tmp {
				out = t.srcOf(r)
			}
		}
		return true
	})
	return out
}

// genGlobalTempRecv: a package-level variable initialized by a
// receiver-returning call on a temporary box (var X = (&T{}).M(...),
// new(T).M(...).N(...)) gets an initializer function binding the
// temporary, so the global owns its box (docs/design/0072 decision 2):
// var X = func() *T { gbcRecvN := &T{}; gbcRecvN.M(...); return gbcRecvN }()
// (condhoist.go's initializer literal, with the call as a statement).
func (t *translator) genGlobalTempRecv(gd *ast.GenDecl) {
	if gd.Tok != token.VAR {
		return
	}
	if _, top := t.parent[gd].(*ast.File); !top {
		return
	}
	for _, sp := range gd.Specs {
		vs := sp.(*ast.ValueSpec)
		if len(vs.Names) != 1 || len(vs.Values) != 1 || vs.Names[0].Name == "_" {
			continue
		}
		call, ok := unparen(vs.Values[0]).(*ast.CallExpr)
		if !ok {
			continue
		}
		r, tmp := t.chainTemp(call)
		if !tmp {
			continue
		}
		at, ok := t.hoistAnchor(call)
		if !ok {
			continue
		}
		name := t.recvTempName()
		t.edFor(call).hoistAt(t.off(at.pos), at.key, t.off(r.Pos()), t.off(r.End()), name)
		t.ch.vrecv[vs.Values[0]] = name
	}
}
