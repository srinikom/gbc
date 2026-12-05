package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"
)

// Library callbacks (M37): GBC's library functions take callbacks that
// borrow their arguments (slices.SortFunc's cmp is func(a, b ref[T])
// int), while Go's take them by value. A function literal passed to such
// a parameter, directly or through a local variable defined by the
// literal and never reassigned, gets the parameter's modes: its
// parameters become ref[T] / mut[T] and their uses are adapted like a
// borrowed parameter of a declared function. The expected signature is
// read from the GBC diagnostic, so the literal matches the library
// exactly; GBC checks the body against the borrowed parameters.

var funcArgRe = regexp.MustCompile(`^cannot use .* \(type \*?func\(.*\)(?: .*)?\) as type \*?func\((.*?)\)(?: .*)? in argument to `)

// callbackRepair handles "cannot use F (type func(...)) as type
// func(ref[T], ...) in argument to ..." for F a function literal or a
// variable bound to one; it reports whether parameter modes changed.
func (t *translator) callbackRepair(pos token.Pos, msg string) bool {
	m := funcArgRe.FindStringSubmatch(msg)
	if m == nil {
		return false
	}
	want := splitTopLevel(m[1])
	e := t.outermostExprAt(pos)
	if e == nil {
		return false
	}
	lit := t.litOf(e)
	if lit == nil {
		return t.funcAdapterRepair(e, want)
	}
	var vars []*types.Var
	for _, fl := range lit.Type.Params.List {
		if len(fl.Names) == 0 {
			return false
		}
		for _, n := range fl.Names {
			v, _ := t.info.Defs[n].(*types.Var)
			if v == nil {
				return false
			}
			vars = append(vars, v)
		}
	}
	if len(vars) != len(want) {
		return false
	}
	changed := false
	for i, w := range want {
		var md mode
		switch {
		case strings.HasPrefix(w, "ref["):
			md = mRef
		case strings.HasPrefix(w, "mut["):
			md = mMut
		case strings.HasPrefix(w, "view["):
			md = mView // regexp's ReplaceAllFunc (M41 T4)
		default:
			continue
		}
		if t.litModes == nil {
			t.litModes = map[*types.Var]mode{}
		}
		if cur, ok := t.litModes[vars[i]]; !ok || cur != md {
			t.litModes[vars[i]] = md
			changed = true
		}
	}
	return changed
}

// funcAdapterRepair handles a named function of the program passed to a
// library callback that borrows its arguments (filepath.WalkDir(root,
// visit)): visit is a function value, so its parameters keep Go's owned
// modes (0029), and the argument becomes an adapter literal with the
// library's modes that calls visit with copies of the borrowed values,
// which is what Go passes (M40 T7). It reports whether a mode changed.
func (t *translator) funcAdapterRepair(e ast.Expr, want []string) bool {
	id, ok := unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	fn, _ := t.info.Uses[id].(*types.Func)
	if fn == nil || t.funcs[fn] == nil {
		return false
	}
	sig := fn.Type().(*types.Signature)
	if sig.Recv() != nil || sig.TypeParams() != nil || sig.Variadic() || sig.Params().Len() != len(want) {
		return false
	}
	ms := make([]mode, len(want))
	borrowed := false
	for i, w := range want {
		switch {
		case strings.HasPrefix(w, "ref["):
			ms[i], borrowed = mRef, true
		case strings.HasPrefix(w, "mut["):
			// a copy would lose the writes Go makes through the
			// argument (0048 decision 2): no adapter
			return false
		}
		if ms[i] != mOwned {
			if _, ptr := sig.Params().At(i).Type().Underlying().(*types.Pointer); ptr {
				// Go passes the caller's pointer, not a pointer to a
				// copy (0048 decision 2): no adapter
				return false
			}
		}
	}
	if !borrowed {
		return false
	}
	if handled, changed := t.pinCallbackParams(fn, ms); handled {
		return changed
	}
	if t.funcAdapters == nil {
		t.funcAdapters = map[*ast.Ident][]mode{}
	}
	if old, ok := t.funcAdapters[id]; ok && slices.Equal(old, ms) {
		return false
	}
	t.funcAdapters[id] = ms
	return true
}

// pinCallbackParams handles a named function passed to a callback that
// borrows an interface or a pointer (http.HandleFunc(p, hello): hello's
// w http.ResponseWriter and r *http.Request): an adapter cannot copy
// those (Go passes the same writer and request, not copies), so the
// function's own parameters take the library's modes, as a literal's
// do (M34, 0050 decision 5). Its direct calls then lend their
// arguments. It reports whether it applies (a borrowed parameter is an
// interface or a pointer; otherwise the adapter copies) and whether a
// pin was added (the function may be passed several times).
func (t *translator) pinCallbackParams(fn *types.Func, ms []mode) (handled, changed bool) {
	sig := fn.Type().(*types.Signature)
	shared := false
	for i, m := range ms {
		if m != mRef && m != mMut {
			continue
		}
		switch sig.Params().At(i).Type().Underlying().(type) {
		case *types.Interface, *types.Pointer:
			shared = true
		}
	}
	if !shared {
		return false, false
	}
	for i, m := range ms {
		if m != mRef && m != mMut {
			continue
		}
		v := sig.Params().At(i)
		if p, ok := t.pins[v]; !ok || p != m {
			t.pins[v] = m
			changed = true
		}
	}
	return true, changed
}

// genFuncAdapters writes the adapter literals funcAdapterRepair planned.
func (t *translator) genFuncAdapters(f *ast.File) {
	fi := t.fileIndex(f.Pos())
	ids := make([]*ast.Ident, 0, len(t.funcAdapters))
	for id := range t.funcAdapters {
		if t.fileIndex(id.Pos()) == fi {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b *ast.Ident) int { return int(a.Pos() - b.Pos()) })
	for _, id := range ids {
		ms := t.funcAdapters[id]
		sig := t.info.Uses[id].(*types.Func).Type().(*types.Signature)
		var params, args []string
		for i := 0; i < sig.Params().Len(); i++ {
			ty := t.gbcType(sig.Params().At(i).Type())
			name := fmt.Sprintf("_cb%d", i)
			switch ms[i] {
			case mRef:
				params = append(params, name+" ref["+ty+"]")
				args = append(args, "clone(*"+name+")")
			case mMut:
				params = append(params, name+" mut["+ty+"]")
				args = append(args, "clone(*"+name+")")
			default:
				params = append(params, name+" "+ty)
				args = append(args, name)
			}
		}
		var res []string
		for i := 0; i < sig.Results().Len(); i++ {
			res = append(res, t.gbcType(sig.Results().At(i).Type()))
		}
		call := id.Name + "(" + strings.Join(args, ", ") + ")"
		text := "func(" + strings.Join(params, ", ") + ")"
		switch len(res) {
		case 0:
			text += " { " + call + " }"
		case 1:
			text += " " + res[0] + " { return " + call + " }"
		default:
			text += " (" + strings.Join(res, ", ") + ") { return " + call + " }"
		}
		t.replaceNode(id, text)
	}
}

// litOf returns the function literal e is, or the literal that the local
// variable e is defined by (v := func...{}; v never assigned again).
func (t *translator) litOf(e ast.Expr) *ast.FuncLit {
	switch x := unparen(e).(type) {
	case *ast.FuncLit:
		return x
	case *ast.Ident:
		v, ok := t.info.Uses[x].(*types.Var)
		if !ok {
			return nil
		}
		var lit *ast.FuncLit
		for id, obj := range t.info.Defs {
			if obj != v {
				continue
			}
			as, ok := t.parent[id].(*ast.AssignStmt)
			if !ok || as.Tok != token.DEFINE || len(as.Lhs) != len(as.Rhs) {
				return nil
			}
			for i, l := range as.Lhs {
				if l == ast.Expr(id) {
					lit, _ = unparen(as.Rhs[i]).(*ast.FuncLit)
				}
			}
		}
		if lit == nil {
			return nil
		}
		for _, u := range t.uses[v] {
			if as, ok := t.parent[u].(*ast.AssignStmt); ok {
				for _, l := range as.Lhs {
					if l == ast.Expr(u) {
						return nil // reassigned: another function may be passed
					}
				}
			}
		}
		return lit
	}
	return nil
}

// outermostExprAt returns the largest expression starting at pos.
func (t *translator) outermostExprAt(pos token.Pos) ast.Expr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var best ast.Expr
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if e, ok := n.(ast.Expr); ok && e.Pos() == pos && (best == nil || e.End() > best.End()) {
			best = e
		}
		return n.Pos() <= pos && pos < n.End()
	})
	return best
}

// splitTopLevel splits a GBC parameter list at commas outside brackets.
func splitTopLevel(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range s {
		switch r {
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if strings.TrimSpace(s[start:]) != "" {
		out = append(out, strings.TrimSpace(s[start:]))
	}
	return out
}

// genLitSignatures writes the borrowed parameter types of the function
// literals adapted by callbackRepair.
func (t *translator) genLitSignatures(f *ast.File) {
	if len(t.litModes) == 0 {
		return
	}
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok {
			return true
		}
		for _, fl := range lit.Type.Params.List {
			for _, nm := range fl.Names {
				if v, ok := t.info.Defs[nm].(*types.Var); ok {
					if _, ok := t.litModes[v]; ok {
						t.genFields(lit.Type.Params)
						return true
					}
				}
			}
		}
		return true
	})
}

// litArgModes returns the parameter modes of a call of a variable bound
// to a literal adapted by callbackRepair (lenCmp("ab", "c")).
func (t *translator) litArgModes(call *ast.CallExpr) []mode {
	if len(t.litModes) == 0 {
		return nil
	}
	lit := t.litOf(call.Fun)
	if lit == nil {
		return nil
	}
	var ms []mode
	adapted := false
	for _, fl := range lit.Type.Params.List {
		for _, nm := range fl.Names {
			v, _ := t.info.Defs[nm].(*types.Var)
			m, ok := t.litModes[v]
			if !ok {
				m = mOwned
			}
			adapted = adapted || ok
			ms = append(ms, m)
		}
	}
	if !adapted {
		return nil
	}
	return ms
}
