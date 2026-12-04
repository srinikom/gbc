package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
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

var funcArgRe = regexp.MustCompile(`^cannot use .* \(type \*?func\(.*\)(?: .*)?\) as type func\((.*?)\)(?: .*)? in argument to `)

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
		return false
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
