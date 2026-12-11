package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"

	"gbc/internal/directive"
)

// Func specs (docs/design/0048-func-type-directives.md decisions 1-2):
// //gbc:param f=func(mut) gives the parameters of a function-typed
// parameter f borrowed modes, so f lowers to func(it mut[Item]); calls
// of f lend their arguments (argModes), function literals passed to it
// take the modes (callbackRepair), and a named function whose every
// value use is an argument for parameters with the same modes takes them
// itself (planSpecFuncs).

// fnSpec is a func spec resolved against the parameter's signature.
type fnSpec struct {
	params []mode // one per parameter of the function type
	// results: one per result when the spec gives any borrowed (T4),
	// else nil
	results []mode
	sync    bool // func(sync, ...): thread-safe (0048 decision 3)
	// static: func(static, ...), a code pointer with no environment
	// (docs/design/0081-image.md, "Amends 0013 and 0048"): callers pass
	// named functions or function literals that capture nothing
	static bool
	src    string // as written
	// inferred: thread-safe because a wg.Go goroutine captures it, not
	// by a directive (0048 decision 4); -pin writes it
	inferred bool
	// lifes: interface parameters written I[_], given a box of a
	// borrowing struct (0073 decision 7; callbackborrows.go), or nil
	lifes []bool
}

// specParam records the func spec s of parameter v (of fn, or of an
// interface method when fn is nil), reporting a spec its type cannot take.
func (t *translator) specParam(d directive.Directive, fn *types.Func, v *types.Var, s string) {
	if v == nil {
		return
	}
	if fn != nil && t.valueFuncs[fn] {
		t.dirErrorf(d, "%s is used as a function value, so its parameters keep Go's modes", fn.Name())
		return
	}
	sp, err := directive.ParseFuncSpec(s)
	if err != nil {
		t.dirErrorf(d, "%s", err)
		return
	}
	sig, ok := v.Type().Underlying().(*types.Signature)
	if !ok {
		if _, iface := v.Type().Underlying().(*types.Interface); iface && sp.Bare && sp.Sync {
			if fn == nil {
				t.dirErrorf(d, "%s: a thread-safe interface parameter of an interface method is not supported; mark the implementations' parameters", v.Name())
				return
			}
			t.syncIface(v) // ref[I, sync] (0048 decision 5)
			return
		}
		t.dirErrorf(d, "%s (%s) is not a function; a func spec applies to parameters of function type", v.Name(), types.TypeString(v.Type(), types.RelativeTo(t.pkg)))
		return
	}
	n := sig.Params().Len()
	out := &fnSpec{sync: sp.Sync, static: sp.Static, src: s, params: make([]mode, n)}
	if !sp.Bare {
		if len(sp.Params) != n {
			t.dirErrorf(d, "%s takes %d parameter(s), the spec gives %d", v.Name(), n, len(sp.Params))
			return
		}
		for i, m := range sp.Params {
			p := sig.Params().At(i)
			pm, msg := t.specMode(p, m, sig.Variadic() && i == n-1)
			if msg != "" {
				t.dirErrorf(d, "%s", msg)
				return
			}
			out.params[i] = pm
		}
		if sp.Results != nil && len(sp.Results) != sig.Results().Len() {
			t.dirErrorf(d, "%s has %d result(s), the spec gives %d", v.Name(), sig.Results().Len(), len(sp.Results))
			return
		}
		for i, m := range sp.Results {
			if m == "_" {
				continue
			}
			r := sig.Results().At(i)
			if r.Name() == "" {
				r = types.NewVar(r.Pos(), r.Pkg(), "the result", r.Type())
			}
			rm, msg := t.specMode(r, m, false)
			if msg != "" {
				t.dirErrorf(d, "%s", msg)
				return
			}
			if rm == mOwned {
				continue
			}
			if sp.Static {
				t.dirErrorf(d, "%s: a static function cannot return a borrow (its result would borrow from nothing it is given)", v.Name())
				return
			}
			if out.results == nil {
				out.results = make([]mode, len(sp.Results))
			}
			out.results[i] = rm
		}
	}
	if t.fnSpecs == nil {
		t.fnSpecs = map[*types.Var]*fnSpec{}
	}
	t.fnSpecs[v] = out
}

// specMode checks mode m ("_", "ref", ...) for a parameter p of a
// function type, with //gbc:param's rules; it returns the mode or a
// message.
func (t *translator) specMode(p *types.Var, m string, variadic bool) (mode, string) {
	name := p.Name()
	if name == "" || name == "_" {
		name = "the parameter"
	}
	if m == "_" {
		return mOwned, ""
	}
	pm := pinModes[m]
	if variadic {
		return 0, name + " is variadic; only _ applies"
	}
	if _, ok := t.initialMode(p); !ok {
		return 0, name + " (" + types.TypeString(p.Type(), types.RelativeTo(t.pkg)) + ") is passed by value in GBC; only _ or own applies"
	}
	_, slice := p.Type().Underlying().(*types.Slice)
	switch {
	case slice && (pm == mRef || pm == mMut):
		return 0, name + " is a slice: use view or mutview (or _)"
	case !slice && (pm == mView || pm == mMutView):
		return 0, name + " is not a slice: view and mutview apply to slices"
	}
	return pm, ""
}

// specType is the GBC type of a function-typed parameter with spec sp.
func (t *translator) specType(sig *types.Signature, sp *fnSpec) string {
	var ps []string
	if sp.sync {
		ps = append(ps, "sync")
	}
	if sp.static {
		ps = append(ps, "static")
	}
	named := sig.Params().Len() > 0 && sig.Params().At(0).Name() != ""
	for i := 0; i < sig.Params().Len(); i++ {
		p := sig.Params().At(i)
		var s string
		if sig.Variadic() && i == sig.Params().Len()-1 {
			s = "..." + t.gbcType(p.Type().(*types.Slice).Elem())
		} else {
			s = t.paramType(sp.params[i], p.Type())
			if sp.lifes != nil && sp.lifes[i] {
				s += "[_]" // 0073 decision 7
			}
		}
		if named {
			s = p.Name() + " " + s
		}
		ps = append(ps, s)
	}
	out := "func(" + strings.Join(ps, ", ") + ")"
	var rs []string
	for i := 0; i < sig.Results().Len(); i++ {
		if sp.results != nil && sp.results[i] != mOwned {
			rs = append(rs, t.paramType(sp.results[i], sig.Results().At(i).Type()))
			continue
		}
		rs = append(rs, t.gbcType(sig.Results().At(i).Type()))
	}
	switch len(rs) {
	case 0:
	case 1:
		out += " " + rs[0]
	default:
		out += " (" + strings.Join(rs, ", ") + ")"
	}
	return out
}

// specOf returns the func spec of the function value a call calls (a
// parameter with //gbc:param f=func(...)), or nil.
func (t *translator) specOf(e ast.Expr) *fnSpec {
	id, ok := unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil {
		return nil
	}
	if sp := t.fnSpecs[v]; sp != nil {
		return sp
	}
	return t.namedSpec(v.Type())
}

// specArgModes returns the argument modes of a call of a parameter with
// a func spec, or nil.
func (t *translator) specArgModes(call *ast.CallExpr) []mode {
	if sp := t.specOf(call.Fun); sp != nil {
		return sp.params
	}
	if tv, ok := t.info.Types[call.Fun]; ok && tv.IsType() {
		return nil // a conversion F(f), not a call
	}
	if sp := t.namedSpec(t.typeOf(call.Fun)); sp != nil {
		return sp.params // a value of a defined function type (0063 decision 7)
	}
	return nil
}

// planSpecFuncs gives a named function of the program the modes of a
// func spec when it is used as a value only as arguments for parameters
// with that spec (0048 decision 2): its declaration then lowers with the
// borrowed parameters, so it works on the caller's data as in Go, and no
// copying adapter (callbacks.go funcAdapterRepair) is needed.
func (t *translator) planSpecFuncs() {
	t.inferSyncSpecs()
	if len(t.fnSpecs) == 0 {
		return
	}
	t.implSpecs()
	uses := map[*types.Func][]*ast.Ident{}
	var order []*types.Func
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			fn, ok := t.info.Uses[id].(*types.Func)
			if !ok || !t.valueFuncs[fn] || t.calledName(id) {
				return true
			}
			if uses[fn] == nil {
				order = append(order, fn)
			}
			uses[fn] = append(uses[fn], id)
			return true
		})
	}
	for _, fn := range order {
		fd := t.funcs[fn]
		sig, _ := fn.Type().(*types.Signature)
		if fd == nil || sig == nil || sig.Recv() != nil || sig.TypeParams() != nil || sig.Variadic() {
			continue
		}
		var want, wantRes []mode // the result's borrow is inferred (0025); GBC compares it
		ok := true
		for _, id := range uses[fn] {
			sp := t.argSpec(id)
			if sp == nil || sp.sync {
				ok = false
				break
			}
			if want == nil {
				want, wantRes = sp.params, sp.results
			} else if !equalModes(want, sp.params) || !equalModes(wantRes, sp.results) {
				ok = false
				break
			}
		}
		if !ok || want == nil {
			continue
		}
		vars := t.paramVars(fd)
		if len(vars) != len(want) {
			continue
		}
		for i, v := range vars {
			if v != nil && want[i] != mOwned {
				t.pins[v] = want[i]
			}
		}
		if rf := t.refFuncs[fn]; rf != nil {
			for i, m := range wantRes {
				if m == mMut || m == mMutView {
					rf.results[i] = true // the spec lends it mutable
				}
			}
		}
		delete(t.valueFuncs, fn)
		if t.specFuncs == nil {
			t.specFuncs = map[*types.Func]bool{}
		}
		t.specFuncs[fn] = true
	}
}

// inferSyncSpecs (0048 decision 4) makes a function-typed parameter
// thread-safe (func(sync, ...)) when a scoped goroutine of its function's
// body (wg.Go(func() {...}), or the go form that becomes it) captures it:
// GBC rejects the body otherwise, and every caller's argument is checked
// against the marker. Not for a function used as a value (its signature
// keeps Go's modes) nor for a method implementing an interface of the
// program (the interface method's directive decides).
func (t *translator) inferSyncSpecs() {
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || fd.Body == nil || t.valueFuncs[fn] || t.implementsIface(fn) {
			continue
		}
		cands := map[*types.Var]bool{}
		for _, v := range t.paramVars(fd) {
			if v == nil || t.fnSpecs[v] != nil {
				continue
			}
			if _, isPin := t.pins[v]; isPin {
				continue
			}
			if _, ok := v.Type().Underlying().(*types.Signature); ok {
				cands[v] = true
			}
			if _, tp := v.Type().(*types.TypeParam); !tp && types.IsInterface(v.Type()) {
				cands[v] = true // lent as ref[I, sync] (0048 decision 5)
			}
		}
		if len(cands) == 0 {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var lit *ast.FuncLit
			if se, ok := unparen(call.Fun).(*ast.SelectorExpr); ok && se.Sel.Name == "Go" && len(call.Args) == 1 && isWaitGroup(t.typeOf(se.X)) {
				lit, _ = unparen(call.Args[0]).(*ast.FuncLit)
			} else if t.isWGGo(call) {
				lit, _ = unparen(call.Fun).(*ast.FuncLit)
			}
			if lit == nil {
				return true
			}
			ast.Inspect(lit.Body, func(m ast.Node) bool {
				id, ok := m.(*ast.Ident)
				if !ok {
					return true
				}
				v, _ := t.info.Uses[id].(*types.Var)
				if cands[v] && types.IsInterface(v.Type()) {
					t.syncIface(v)
					delete(cands, v)
				} else if cands[v] {
					if t.fnSpecs == nil {
						t.fnSpecs = map[*types.Var]*fnSpec{}
					}
					sig := v.Type().Underlying().(*types.Signature)
					t.fnSpecs[v] = &fnSpec{sync: true, src: "sync", inferred: true, params: make([]mode, sig.Params().Len())}
					delete(cands, v)
				}
				return true
			})
			return true
		})
	}
}

// syncIface marks interface parameter v thread-safe: lent, it lowers to
// ref[I, sync] (an owned one already is).
func (t *translator) syncIface(v *types.Var) {
	if t.syncIfaces == nil {
		t.syncIfaces = map[*types.Var]bool{}
	}
	t.syncIfaces[v] = true
}

// implementsIface reports whether the method fn implements a method of
// an interface type declared in the program.
func (t *translator) implementsIface(fn *types.Func) bool {
	sig := fn.Type().(*types.Signature)
	if sig.Recv() == nil {
		return false
	}
	recv := sig.Recv().Type()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	found := false
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			it, ok := n.(*ast.InterfaceType)
			if !ok || found {
				return !found
			}
			iface, _ := t.typeOf(it).(*types.Interface)
			if iface == nil {
				return true
			}
			for i := 0; i < iface.NumMethods(); i++ {
				if iface.Method(i).Name() == fn.Name() && (types.Implements(recv, iface) || types.Implements(types.NewPointer(recv), iface)) {
					found = true
				}
			}
			return true
		})
	}
	return found
}

// implSpecs gives every implementation of an interface method the func
// specs of the method's parameters (as //gbc:param pins there, M49).
func (t *translator) implSpecs() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			it, ok := n.(*ast.InterfaceType)
			if !ok {
				return true
			}
			for _, fl := range it.Methods.List {
				if len(fl.Names) != 1 {
					continue
				}
				m, _ := t.info.Defs[fl.Names[0]].(*types.Func)
				if m == nil {
					continue
				}
				msig := m.Type().(*types.Signature)
				iface, _ := msig.Recv().Type().Underlying().(*types.Interface)
				for k := 0; k < msig.Params().Len(); k++ {
					sp := t.fnSpecs[msig.Params().At(k)]
					if sp == nil || iface == nil {
						continue
					}
					for _, fn := range t.funcList {
						fd := t.funcs[fn]
						if fn.Name() != m.Name() || fd.Recv == nil {
							continue
						}
						recv := fn.Type().(*types.Signature).Recv().Type()
						if !types.Implements(recv, iface) && !types.Implements(types.NewPointer(recv), iface) {
							continue
						}
						if vars := t.paramVars(fd); k < len(vars) && vars[k] != nil {
							t.fnSpecs[vars[k]] = sp
						}
					}
				}
			}
			return true
		})
	}
}

// argSpec returns the func spec of the parameter that the argument id is
// passed to, when id is an argument of a call of a function of the
// program whose parameter has one.
func (t *translator) argSpec(id ast.Expr) *fnSpec {
	var n ast.Node = id
	for {
		p, ok := t.parent[n].(*ast.ParenExpr)
		if !ok {
			break
		}
		n = p
	}
	call, ok := t.parent[n].(*ast.CallExpr)
	if !ok || call.Fun == n {
		return nil
	}
	fn := t.calleeFunc(call)
	if fn == nil || t.funcs[fn] == nil {
		return nil
	}
	vars := t.paramVars(t.funcs[fn])
	for i, a := range call.Args {
		if a == n && i < len(vars) && vars[i] != nil {
			return t.fnSpecs[vars[i]]
		}
	}
	return nil
}

// specValueHint explains GBC's "cannot use F (type func(...)) as type
// func(mut[T]) in argument to ..." for F a named function of the program
// that keeps Go's modes because it is also used as a value elsewhere
// (0048 decision 2), or "".
func (t *translator) specValueHint(pos token.Pos, msg string) string {
	if m := stdOwnFnRe.FindStringSubmatch(msg); !funcArgRe.MatchString(msg) && (m == nil || stdOwnFnParams[m[1]] == nil) {
		return ""
	}
	id, ok := unparen(t.outermostExprAt(pos)).(*ast.Ident)
	if !ok {
		return ""
	}
	fn, _ := t.info.Uses[id].(*types.Func)
	if fn == nil || t.funcs[fn] == nil || !t.valueFuncs[fn] {
		return ""
	}
	return fmt.Sprintf("%s is also used as a function value elsewhere, so its parameters keep Go's owned modes, and an adapter would hand it a copy of the borrowed argument, not the caller's value; use %s as a value only for parameters with the same func spec, or write this callback as a function literal", id.Name, id.Name)
}

var specArgRe = regexp.MustCompile(`^cannot use .* \(type (ref|mut)\[.*\]\) as type .* in argument to ([A-Za-z_][A-Za-z_0-9]*)$`)

// funcSpecHint suggests //gbc:param f=func(...) when a borrow is passed
// to f, a function-typed parameter of the enclosing function without a
// func spec (0048 decision 2), or returns "".
func (t *translator) funcSpecHint(pos token.Pos, msg string) (string, Fix) {
	m := specArgRe.FindStringSubmatch(msg)
	if m == nil {
		return "", Fix{}
	}
	var call *ast.CallExpr
	var fd *ast.FuncDecl
	for _, f := range t.files {
		if f.Pos() > pos || pos > f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil || n.Pos() > pos || pos >= n.End() {
				return false
			}
			switch n := n.(type) {
			case *ast.FuncDecl:
				fd = n
			case *ast.CallExpr:
				call = n
			}
			return true
		})
	}
	if fd == nil || call == nil {
		return "", Fix{}
	}
	id, ok := unparen(call.Fun).(*ast.Ident)
	if !ok || id.Name != m[2] {
		return "", Fix{}
	}
	v, _ := t.info.Uses[id].(*types.Var)
	sig, _ := types.Unalias(t.typeOf(id)).Underlying().(*types.Signature)
	if v == nil || sig == nil || t.fnSpecs[v] != nil || !t.isParamOf(v, fd) {
		return "", Fix{}
	}
	ai := -1
	for i, a := range call.Args {
		if a.Pos() <= pos && pos < a.End() {
			ai = i
		}
	}
	if ai < 0 || ai >= sig.Params().Len() || sig.Variadic() {
		return "", Fix{}
	}
	ms := make([]string, sig.Params().Len())
	for i := range ms {
		ms[i] = "_"
	}
	ms[ai] = m[1]
	at := t.fset.Position(fd.Pos())
	fix := Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:param " + v.Name() + "=func(" + strings.Join(ms, ",") + ")"}
	h := fix.add(t.fset.Position(pos)) + " to lend the argument to " + v.Name()
	if m[1] == "ref" {
		ms[ai] = "mut"
		h += ", or func(" + strings.Join(ms, ",") + ") if the callbacks write through it"
	}
	return h, fix
}

// sharedSpecHint explains a write through a shared reference inside a
// function literal passed to a parameter whose func spec lends it shared
// (func(ref)), or returns "".
func (t *translator) sharedSpecHint(pos token.Pos) string {
	var lit *ast.FuncLit
	for _, f := range t.files {
		if f.Pos() > pos || pos > f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil || n.Pos() > pos || pos >= n.End() {
				return false
			}
			if l, ok := n.(*ast.FuncLit); ok {
				lit = l
			}
			return true
		})
	}
	if lit == nil {
		return ""
	}
	var n ast.Node = lit
	for {
		p, ok := t.parent[n].(*ast.ParenExpr)
		if !ok {
			break
		}
		n = p
	}
	call, ok := t.parent[n].(*ast.CallExpr)
	if !ok {
		return ""
	}
	fn := t.calleeFunc(call)
	if fn == nil || t.funcs[fn] == nil {
		return ""
	}
	vars := t.paramVars(t.funcs[fn])
	for i, a := range call.Args {
		if a != n || i >= len(vars) || vars[i] == nil || t.fnSpecs[vars[i]] == nil {
			continue
		}
		for _, d := range t.directives {
			if d.Name == "param" && d.Node == ast.Node(t.funcs[fn]) {
				return fmt.Sprintf("%s lends its arguments to the callback shared (%s at %s); use mut there for an argument the callback writes through", vars[i].Name(), d.String(), lineRef(t.fset.Position(d.Pos), t.fset.Position(pos)))
			}
		}
	}
	return ""
}

var syncParamRe = regexp.MustCompile(`^cannot use ([A-Za-z_][A-Za-z_0-9]*) \(type func\(.*\) as a thread-safe func .*its captures are not known here`)

// syncIfaceRe: a borrowed interface lent where ref[I, sync] is wanted
// (0048 decision 5).
var syncIfaceRe = regexp.MustCompile(`^cannot use ([A-Za-z_][A-Za-z_0-9]*) \(type (?:ref|mut)\[.*\]\) as ref\[.*, sync\] value .*a borrowed interface may refer`)

// syncSpecHint suggests //gbc:param f=sync when f, a function-typed
// parameter of the enclosing function, is passed where a thread-safe
// func is wanted (0048 decision 4), or returns "".
func (t *translator) syncSpecHint(pos token.Pos, msg string) (string, Fix) {
	m := syncParamRe.FindStringSubmatch(msg)
	if m == nil {
		m = syncIfaceRe.FindStringSubmatch(msg)
	}
	if m == nil {
		return "", Fix{}
	}
	id, ok := unparen(t.outermostExprAt(pos)).(*ast.Ident)
	if !ok || id.Name != m[1] {
		return "", Fix{}
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || t.fnSpecs[v] != nil {
		return "", Fix{}
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || pos < fd.Pos() || pos >= fd.End() || !t.isParamOf(v, fd) {
			continue
		}
		at := t.fset.Position(fd.Pos())
		fix := Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:param " + v.Name() + "=sync"}
		return fix.add(t.fset.Position(pos)) + " to make " + v.Name() + " thread-safe (its callers' arguments are then checked)", fix
	}
	return "", Fix{}
}

// genLitResults gives a function literal passed to a parameter whose
// func spec borrows results (func(ref)ref, T4) the borrowed result
// types; GBC checks that what it returns is data of its arguments or
// captures (0008).
func (t *translator) genLitResults(f *ast.File) {
	if len(t.fnSpecs) == 0 {
		return
	}
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok || lit.Type.Results == nil {
			return true
		}
		sp := t.argSpec(lit)
		if sp == nil || sp.results == nil {
			return true
		}
		k := 0
		for _, fl := range lit.Type.Results.List {
			names := len(fl.Names)
			if names == 0 {
				names = 1
			}
			if names == 1 && k < len(sp.results) && sp.results[k] != mOwned {
				t.replaceNode(fl.Type, t.paramType(sp.results[k], t.typeOf(fl.Type)))
			}
			k += names
		}
		ast.Inspect(lit.Body, func(m ast.Node) bool {
			switch m := m.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				if len(m.Results) == len(sp.results) {
					for k, r := range m.Results {
						if sp.results[k] != mOwned {
							t.adaptArg(r, sp.results[k]) // lent like an argument
						}
					}
				}
			}
			return true
		})
		return true
	})
}

func equalModes(a, b []mode) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
