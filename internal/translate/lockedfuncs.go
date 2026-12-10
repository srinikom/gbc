package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Lock-guarded closure fields of the standard library (M75,
// docs/design/0069-net-extras.md decision 7, amended 2026-12-06).
// httputil.ReverseProxy's Rewrite, Director, ModifyResponse and
// ErrorHandler and httptrace.ClientTrace's hooks are function fields Go
// code assigns closures to and shared code (a Handler, a context) calls.
// The library declares each as mutex[*func(...)]: an owning closure
// behind the field's own lock, so a call is exclusive (as HandleFunc's
// routes are). Go code using such a field is rewritten:
//
//	p.Director = f            *p.Director.Lock() = f
//	T{Director: f}            T{Director: mutex(f)}
//	p.Director(r)             (*p.Director.Lock())(mut(*r))
//	p.Director == nil         (*p.Director.Lock()) == nil
//	d := p.Director           d := take(*p.Director.Lock())   (only when
//	                          the function assigns p.Director afterwards:
//	                          the wrap pattern)
//
// A function literal stored in such a field gets the closure's
// parameter modes. Its captures follow the rules of every owning
// closure (moved into its environment, Send); nothing is loosened. A
// hook whose body uses the field it is stored in would lock it again
// and deadlock: that is an error.

// stdLockedFuncs maps "path.Type.Field" to the closure's parameter
// modes (the library's field type is mutex[*func(...)] with them;
// TestStdLockedFuncs checks the summaries agree).
var stdLockedFuncs = map[string][]mode{
	"net/http/httputil.ReverseProxy.Rewrite":              {mMut},
	"net/http/httputil.ReverseProxy.Director":             {mMut},
	"net/http/httputil.ReverseProxy.ModifyResponse":       {mMut},
	"net/http/httputil.ReverseProxy.ErrorHandler":         {mMut, mMut, mOwned},
	"net/http/httptrace.ClientTrace.GetConn":              {},
	"net/http/httptrace.ClientTrace.GotConn":              {},
	"net/http/httptrace.ClientTrace.PutIdleConn":          {},
	"net/http/httptrace.ClientTrace.GotFirstResponseByte": {},
	"net/http/httptrace.ClientTrace.Got100Continue":       {},
	"net/http/httptrace.ClientTrace.Got1xxResponse":       {},
	"net/http/httptrace.ClientTrace.DNSStart":             {},
	"net/http/httptrace.ClientTrace.DNSDone":              {},
	"net/http/httptrace.ClientTrace.ConnectStart":         {},
	"net/http/httptrace.ClientTrace.ConnectDone":          {},
	"net/http/httptrace.ClientTrace.TLSHandshakeStart":    {},
	"net/http/httptrace.ClientTrace.WroteHeaderField":     {},
	"net/http/httptrace.ClientTrace.WroteHeaders":         {},
	"net/http/httptrace.ClientTrace.Wait100Continue":      {},
	"net/http/httptrace.ClientTrace.WroteRequest":         {},
	"flag.FlagSet.Usage":                                  {},
}

// stdLockedVars maps "path.Var" to the closure's parameter modes for the
// standard library's package-level functions behind their own lock
// (mutex[*func(...)], flag.Usage: docs/design/0072-translator-corpus-
// gaps-4.md decision 7a). Their uses are rewritten as the fields' are.
var stdLockedVars = map[string][]mode{
	"flag.Usage": {},
}

// codePtrOnly lists the locked closures that may hold only plain code
// pointers (a named function or a function literal that captures
// nothing): flag's, under the human's 2026-12-06 rule for function
// values in globals (0072 decision 7a).
var codePtrOnly = map[string]bool{
	"flag.Usage":         true,
	"flag.FlagSet.Usage": true,
}

// lockedFuncField returns the modes of the lock-guarded closure field
// that e (a selector) names, or nil.
func (t *translator) lockedFuncField(e ast.Expr) (*ast.SelectorExpr, []mode) {
	sel, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil, nil
	}
	s := t.info.Selections[sel]
	if s == nil {
		if ms := stdLockedVars[t.lockedVarKey(sel)]; ms != nil {
			return sel, ms
		}
		return nil, nil
	}
	if s.Kind() != types.FieldVal || len(s.Index()) != 1 {
		return nil, nil
	}
	return sel, t.lockedFuncOf(s.Recv(), s.Obj().Name())
}

// lockedVarKey is "path.Var" for a qualified package-level variable of
// another package (pkg.V), or "".
func (t *translator) lockedVarKey(sel *ast.SelectorExpr) string {
	v, ok := t.info.Uses[sel.Sel].(*types.Var)
	if !ok || v.Pkg() == nil || t.local(v.Pkg()) || v.Parent() != v.Pkg().Scope() {
		return ""
	}
	return v.Pkg().Path() + "." + v.Name()
}

// lockedKey is the stdLockedFuncs or stdLockedVars key of the locked
// closure sel names.
func (t *translator) lockedKey(sel *ast.SelectorExpr) string {
	s := t.info.Selections[sel]
	if s == nil {
		return t.lockedVarKey(sel)
	}
	recv := s.Recv()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	n, ok := recv.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return ""
	}
	return n.Obj().Pkg().Path() + "." + n.Obj().Name() + "." + s.Obj().Name()
}

// checkCodePtr reports a value stored in a locked closure that may hold
// only plain code pointers (codePtrOnly) when it is not a named function
// or a function literal that captures nothing.
func (t *translator) checkCodePtr(key, name string, v ast.Expr) {
	if !codePtrOnly[key] || t.fnPtrInit(v) {
		return
	}
	t.errorf(v.Pos(), "%s can hold only a named function or a function literal that captures nothing (docs/design/0072-translator-corpus-gaps-4.md decision 7a, as package-level function values): this value is neither; move what it captures into package-level variables, or call a named function", name)
}

// lockedFuncOf: the modes of field name of (a pointer to) a named type,
// when it is a lock-guarded closure field.
func (t *translator) lockedFuncOf(recv types.Type, name string) []mode {
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	n, ok := recv.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || t.local(n.Obj().Pkg()) {
		return nil
	}
	return stdLockedFuncs[n.Obj().Pkg().Path()+"."+n.Obj().Name()+"."+name]
}

// planLockedFuncs gives the parameters of literals stored in
// lock-guarded closure fields the closure's modes, and records the
// locals the wrap pattern takes a field into (before mode inference
// reads litModes).
func (t *translator) planLockedFuncs() {
	t.lockedLocals = map[*types.Var][]mode{}
	setLit := func(v ast.Expr, ms []mode) {
		lit, ok := unparen(v).(*ast.FuncLit)
		if !ok {
			return
		}
		i := 0
		for _, fl := range lit.Type.Params.List {
			names := fl.Names
			if len(names) == 0 {
				i++
				continue
			}
			for _, nm := range names {
				if pv, ok := t.info.Defs[nm].(*types.Var); ok && i < len(ms) && ms[i] != mOwned {
					if t.litModes == nil {
						t.litModes = map[*types.Var]mode{}
					}
					t.litModes[pv] = ms[i]
				}
				i++
			}
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, l := range x.Lhs {
					if i >= len(x.Rhs) {
						break
					}
					if _, ms := t.lockedFuncField(l); ms != nil && x.Tok == token.ASSIGN {
						setLit(x.Rhs[i], ms)
					}
					if x.Tok == token.DEFINE && len(x.Lhs) == len(x.Rhs) {
						if sel, ms := t.lockedFuncField(x.Rhs[i]); ms != nil && t.wrapPattern(x, sel) {
							if v, ok := t.info.Defs[l.(*ast.Ident)].(*types.Var); ok {
								t.lockedLocals[v] = ms
							}
						}
					}
				}
			case *ast.CompositeLit:
				for _, el := range x.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if ms := t.lockedLitField(x, kv); ms != nil {
						setLit(kv.Value, ms)
					}
				}
			}
			return true
		})
	}
}

// lockedLitField: the modes of the field kv sets in lit, when it is a
// lock-guarded closure field.
func (t *translator) lockedLitField(lit *ast.CompositeLit, kv *ast.KeyValueExpr) []mode {
	key, ok := kv.Key.(*ast.Ident)
	if !ok {
		return nil
	}
	ty := t.typeOf(lit)
	if ty == nil {
		return nil
	}
	return t.lockedFuncOf(ty, key.Name)
}

// wrapPattern reports whether d := x.F (as) is followed, in the same
// function, by an assignment to x.F: Go's
//
//	orig := proxy.Director
//	proxy.Director = func(r *http.Request) { orig(r); ... }
//
// which moves the old closure into the new one.
func (t *translator) wrapPattern(as *ast.AssignStmt, sel *ast.SelectorExpr) bool {
	var body ast.Node
	for p := t.parent[as]; p != nil; p = t.parent[p] {
		if fd, ok := p.(*ast.FuncDecl); ok {
			body = fd.Body
			break
		}
		if fl, ok := p.(*ast.FuncLit); ok {
			body = fl.Body
			break
		}
	}
	if body == nil {
		return false
	}
	want := t.srcOf(sel)
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		if a, ok := n.(*ast.AssignStmt); ok && a.Pos() > as.End() && a.Tok == token.ASSIGN {
			for _, l := range a.Lhs {
				if s, ms := t.lockedFuncField(l); ms != nil && t.srcOf(s) == want {
					found = true
				}
			}
		}
		return true
	})
	return found
}

// lockedLocalModes: the parameter modes of a call of a local taken out
// of a lock-guarded closure field (the wrap pattern).
func (t *translator) lockedLocalModes(call *ast.CallExpr) []mode {
	if len(t.lockedLocals) == 0 {
		return nil
	}
	if v := t.varOf(call.Fun); v != nil {
		return t.lockedLocals[v]
	}
	return nil
}

// lockedCallModes: the parameter modes of a call of a lock-guarded
// closure field.
func (t *translator) lockedCallModes(call *ast.CallExpr) []mode {
	if _, ms := t.lockedFuncField(call.Fun); ms != nil {
		return ms
	}
	return t.lockedLocalModes(call)
}

// genLockedFuncs rewrites the uses of lock-guarded closure fields in f.
func (t *translator) genLockedFuncs(f *ast.File) {
	var hooks []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit:
			for _, el := range x.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok || t.lockedLitField(x, kv) == nil {
					continue
				}
				if key, ok := kv.Key.(*ast.Ident); ok {
					if n, ok := t.typeOf(x).(*types.Named); ok && n.Obj().Pkg() != nil {
						t.checkCodePtr(n.Obj().Pkg().Path()+"."+n.Obj().Name()+"."+key.Name, n.Obj().Name()+"."+key.Name, kv.Value)
					} else if p, ok := t.typeOf(x).(*types.Pointer); ok {
						if n, ok := p.Elem().(*types.Named); ok && n.Obj().Pkg() != nil {
							t.checkCodePtr(n.Obj().Pkg().Path()+"."+n.Obj().Name()+"."+key.Name, n.Obj().Name()+"."+key.Name, kv.Value)
						}
					}
				}
				t.wrapNode(kv.Value, "mutex(", ")", lvClone+1)
				if lit, ok := unparen(kv.Value).(*ast.FuncLit); ok {
					t.checkReentry(lit, "", t.fieldOfLit(x, kv))
				}
			}
		case *ast.SelectorExpr:
			sel, ms := t.lockedFuncField(x)
			if ms == nil {
				return true
			}
			hooks = append(hooks, sel)
		}
		return true
	})
	for _, n := range hooks {
		sel := n.(*ast.SelectorExpr)
		t.genLockedUse(sel)
	}
}

// fieldOfLit: the field object kv sets in lit.
func (t *translator) fieldOfLit(lit *ast.CompositeLit, kv *ast.KeyValueExpr) *types.Var {
	key, _ := kv.Key.(*ast.Ident)
	if key == nil {
		return nil
	}
	v, _ := t.info.Uses[key].(*types.Var)
	return v
}

// genLockedUse rewrites one use of a lock-guarded closure field.
func (t *translator) genLockedUse(sel *ast.SelectorExpr) {
	var n ast.Node = sel
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	name := t.srcOf(sel)
	switch p := t.parent[n].(type) {
	case *ast.CallExpr:
		if p.Fun == n {
			t.wrapNode(sel, "(*", ".Lock())", lvClone+1)
			return
		}
	case *ast.BinaryExpr:
		if (p.Op == token.EQL || p.Op == token.NEQ) && (isNilExpr(t, unparen(p.X)) || isNilExpr(t, unparen(p.Y))) {
			t.wrapNode(sel, "(*", ".Lock())", lvClone+1)
			return
		}
	case *ast.AssignStmt:
		for i, l := range p.Lhs {
			if l != n {
				continue
			}
			if p.Tok != token.ASSIGN {
				break
			}
			t.wrapNode(sel, "*", ".Lock()", lvClone+1)
			if i < len(p.Rhs) {
				t.checkCodePtr(t.lockedKey(sel), name, p.Rhs[i])
				if lit, ok := unparen(p.Rhs[i]).(*ast.FuncLit); ok {
					if s := t.info.Selections[sel]; s != nil {
						t.checkReentry(lit, t.srcOf(sel.X), s.Obj().(*types.Var))
					} else if v, ok := t.info.Uses[sel.Sel].(*types.Var); ok {
						t.checkReentry(lit, "", v)
					}
				}
			}
			return
		}
		for i, r := range p.Rhs {
			if r != n || p.Tok != token.DEFINE || len(p.Lhs) != len(p.Rhs) {
				continue
			}
			if v, ok := t.info.Defs[p.Lhs[i].(*ast.Ident)].(*types.Var); ok && t.lockedLocals[v] != nil {
				t.wrapNode(sel, "take(*", ".Lock())", lvClone+1)
				return
			}
		}
	}
	t.errorf(sel.Pos(), "%s is an owning closure behind its own lock (docs/design/0069-net-extras.md decision 7): it can be assigned, called and compared with nil, and moved out by orig := %s when the function assigns %s afterwards; it cannot be copied", name, name, name)
}

// checkReentry reports a hook whose body uses the field it is stored in
// (base.F, or any F of the field's struct when base is ""): its call
// holds the field's lock, so the use would wait for itself.
func (t *translator) checkReentry(lit *ast.FuncLit, base string, field *types.Var) {
	if field == nil {
		return
	}
	var bad []*ast.SelectorExpr
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		var obj types.Object
		if s := t.info.Selections[sel]; s != nil {
			obj = s.Obj()
		} else {
			obj = t.info.Uses[sel.Sel] // pkg.V
		}
		if obj != types.Object(field) {
			return true
		}
		if base == "" || t.srcOf(sel.X) == base {
			bad = append(bad, sel)
		}
		return true
	})
	sort.Slice(bad, func(i, j int) bool { return bad[i].Pos() < bad[j].Pos() })
	for _, sel := range bad {
		t.errorf(sel.Pos(), "%s is used inside the closure stored in it: a call of the closure holds the field's lock, so this use would wait for itself (deadlock)", t.srcOf(sel))
	}
}
