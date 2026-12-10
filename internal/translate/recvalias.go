package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// Arguments that are the receiver (docs/design/0070-math-big.md
// decision 1, the human's rule of 2026-12-06): in z.Add(z, x) GBC lends
// z mut as the receiver and shared as the argument, which the borrow
// checker rejects. The translator copies such an argument into a fresh
// local declared before the statement (gbcAliasN := clone(*z)) and
// passes the copy, so the call holds one mut and distinct refs. Only
// places it can name are detected: a local variable or parameter and
// field selections from it, compared after removing parentheses, & and
// *. Anything else (indexes, maps, calls, globals) is left to GBC's
// borrow checker, which rejects a mut and a ref it cannot prove
// distinct. The copy is exact only when nothing in the statement runs
// before the call that could change the receiver; otherwise the call is
// a translate error.

// placePath is a local variable followed by field selections.
type placePath struct {
	root   *types.Var
	fields []string
}

// pathOf returns the place path of e (parentheses, & and * removed).
func (t *translator) pathOf(e ast.Expr) (placePath, bool) {
	var fields []string
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.StarExpr:
			e = x.X
			continue
		case *ast.UnaryExpr:
			if x.Op != token.AND {
				return placePath{}, false
			}
			e = x.X
			continue
		case *ast.SelectorExpr:
			sel := t.info.Selections[x]
			if sel == nil || sel.Kind() != types.FieldVal {
				return placePath{}, false
			}
			fields = append([]string{x.Sel.Name}, fields...)
			e = x.X
			continue
		case *ast.CallExpr:
			// t.Mul(&t, &t).Mod(...): a receiver-returning call has its
			// receiver's path (0070 decision 2)
			if len(fields) == 0 {
				if r := t.recvReturnRecv(x); r != nil {
					e = r
					continue
				}
			}
			return placePath{}, false
		case *ast.Ident:
			v, ok := t.info.Uses[x].(*types.Var)
			if !ok || v.IsField() || v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
				return placePath{}, false // a package-level variable
			}
			if t.flagBound[v] != "" || t.flagPtrs[v] != "" {
				return placePath{}, false
			}
			return placePath{root: v, fields: fields}, true
		}
		return placePath{}, false
	}
}

// overlaps: one path is a prefix of the other.
func (p placePath) overlaps(q placePath) bool {
	if p.root != q.root {
		return false
	}
	n := min(len(p.fields), len(q.fields))
	for i := 0; i < n; i++ {
		if p.fields[i] != q.fields[i] {
			return false
		}
	}
	return true
}

// recvAliasArgs returns the indexes of call's arguments that alias its
// receiver and are lent shared (ref or view) while the receiver is lent
// mutably or moved.
func (t *translator) recvAliasArgs(call *ast.CallExpr, ms []mode) []int {
	se, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.MethodVal {
		return nil
	}
	fn, _ := sel.Obj().(*types.Func)
	if fn == nil {
		return nil
	}
	if _, iface := sel.Recv().Underlying().(*types.Interface); iface {
		return nil
	}
	rm := t.recvMode(fn)
	switch rm {
	case mMut, mMutView, mMutBox:
	case mOwned:
		recvT := fn.Type().(*types.Signature).Recv().Type()
		if _, ptr := recvT.(*types.Pointer); ptr || isCopy(recvT) {
			return nil
		}
	default:
		return nil
	}
	rp, ok := t.pathOf(se.X)
	if !ok {
		return nil
	}
	var out []int
	for i, a := range call.Args {
		if i >= len(ms) {
			break
		}
		switch ms[i] {
		case mRef, mView:
		default:
			continue
		}
		if ap, ok := t.pathOf(a); ok && ap.overlaps(rp) {
			out = append(out, i)
		}
	}
	return out
}

// genRecvAlias copies the arguments of call that alias its receiver
// (recvAliasArgs) and reports whether it handled argument i.
func (t *translator) genRecvAlias(call *ast.CallExpr, ms []mode) map[int]bool {
	idx := t.recvAliasArgs(call, ms)
	if len(idx) == 0 {
		return nil
	}
	se := unparen(call.Fun).(*ast.SelectorExpr)
	recvName := t.srcOf(se.X)
	method := se.Sel.Name
	st, why := t.recvAliasStmt(call)
	if st == nil {
		t.errorf(call.Pos(), "%s is both the receiver and an argument of %s; GBC copies the argument before the statement, which is only exact when the call is the statement's first effect (%s; move the call into its own statement)", recvName, method, why)
		return nil
	}
	done := map[int]bool{}
	copies := map[string]string{}
	if ret, ok := st.(*ast.ReturnStmt); ok && len(ret.Results) == 1 && unparen(ret.Results[0]) == ast.Expr(call) && t.recvReturnRecv(call) != nil {
		// return z.Add(z, x): the result would borrow the copy too (a
		// method's result borrows every reference argument), so call
		// and return the receiver: z.Add(&gbcAliasN, x); return z
		t.replaceRange(ret.Pos(), call.Pos(), "")
		t.insertAt(ret.End(), "; return "+t.srcOf(se.X))
	}
	for _, i := range idx {
		a := call.Args[i]
		ty := t.typeOf(a)
		place := stripAddr(a)
		placeTy := t.typeOf(place)
		elem := placeTy
		deref := false
		if p, ok := placeTy.(*types.Pointer); ok {
			elem = p.Elem()
			deref = true
			if v := t.varOf(place); v != nil && t.valueVars[v] != nil {
				deref = false // a box local held as a value (0052 decision 3)
			}
		}
		if !t.cloneable(elem) {
			t.errorf(a.Pos(), "%s is both the receiver and an argument of %s, and %s cannot be copied", recvName, method, types.TypeString(elem, func(p *types.Package) string { return p.Name() }))
			continue
		}
		src := t.srcOf(place)
		if deref {
			src = "*" + src
		}
		name, seen := copies[src]
		if !seen {
			// one copy for each place, however often it is passed
			t.aliasTmp++
			name = fmt.Sprintf("gbcAlias%d", t.aliasTmp)
			for t.usedName(name) {
				t.aliasTmp++
				name = fmt.Sprintf("gbcAlias%d", t.aliasTmp)
			}
			copies[src] = name
			t.edFor(st).insertKey(t.off(st.Pos()), keyHoist+2, name+" := clone("+src+")\n")
		}
		arg := name
		switch {
		case ms[i] == mView:
			if _, ok := ty.Underlying().(*types.Slice); ok {
				arg = name + "[:]"
			}
		default:
			arg = "&" + name
		}
		t.replaceNode(a, arg)
		t.markHandled(a)
		done[i] = true
	}
	return done
}

func stripAddr(e ast.Expr) ast.Expr {
	e = unparen(e)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		return unparen(u.X)
	}
	return e
}

// cloneable: GBC's clone accepts a value of type ty (no destructor, no
// handle): numbers, strings, slices, arrays and structs of them, and
// boxes of such structs.
func (t *translator) cloneable(ty types.Type) bool {
	seen := map[types.Type]bool{}
	var ok func(ty types.Type) bool
	ok = func(ty types.Type) bool {
		if seen[ty] {
			return true
		}
		seen[ty] = true
		switch u := ty.Underlying().(type) {
		case *types.Basic:
			return u.Kind() != types.UnsafePointer
		case *types.Slice:
			return ok(u.Elem())
		case *types.Array:
			// a zero-length array holds no value (Go's incomparable
			// [0]func() field, which GBC's library drops: M76)
			return u.Len() == 0 || ok(u.Elem())
		case *types.Pointer:
			return t.isBox(ty) && ok(u.Elem())
		case *types.Struct:
			if n, isNamed := ty.(*types.Named); isNamed && t.hasDrop(n) {
				return false
			}
			for i := 0; i < u.NumFields(); i++ {
				if !ok(u.Field(i).Type()) {
					return false
				}
			}
			return true
		}
		return false
	}
	return ok(ty)
}

// hasDrop: the named type has a destructor in GBC (a Close method made
// its destructor by //gbc:closer, or a guarded mutex).
func (t *translator) hasDrop(n *types.Named) bool {
	for _, c := range t.closers {
		if c.typ == n.Obj() {
			return true
		}
	}
	return n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sync"
}

// recvAliasStmt returns the statement before which the copy of an
// argument of call can be declared, or nil and the reason.
func (t *translator) recvAliasStmt(call *ast.CallExpr) (ast.Stmt, string) {
	var prev ast.Node = call
	var st ast.Stmt
	var scope ast.Node // the part of the statement evaluated before the call
loop:
	for n := t.parent[call]; n != nil; prev, n = n, t.parent[n] {
		switch s := n.(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return nil, "not in a statement"
		case *ast.CaseClause:
			for _, x := range s.List {
				if prev == x {
					return nil, "a case expression"
				}
			}
		case *ast.ForStmt:
			if prev == s.Cond || prev == s.Post {
				return nil, "a for loop's condition or post statement"
			}
		case *ast.RangeStmt:
			if prev == s.X {
				st, scope = s, s.X
				break loop
			}
		case *ast.IfStmt:
			if prev == s.Cond || prev == s.Init {
				if _, elseIf := t.parent[s].(*ast.IfStmt); elseIf {
					return nil, "an else-if condition"
				}
				if prev == s.Cond && s.Init != nil {
					return nil, "an if condition after an init statement"
				}
				st, scope = s, prev
				break loop
			}
		case *ast.SwitchStmt:
			if prev == s.Tag || prev == s.Init {
				if prev == s.Tag && s.Init != nil {
					return nil, "a switch tag after an init statement"
				}
				st, scope = s, prev
				break loop
			}
		case *ast.BinaryExpr:
			if (s.Op == token.LAND || s.Op == token.LOR) && prev == s.Y {
				return nil, "the right operand of " + s.Op.String()
			}
		case *ast.GoStmt, *ast.DeferStmt, *ast.SelectStmt, *ast.CommClause:
			return nil, "a go, defer or select statement"
		case *ast.ExprStmt, *ast.AssignStmt, *ast.ReturnStmt, *ast.DeclStmt, *ast.SendStmt, *ast.IncDecStmt:
			stmt := n.(ast.Stmt)
			switch p := t.parent[n].(type) {
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
				st, scope = stmt, n
				break loop
			case *ast.IfStmt:
				if p.Init == stmt {
					if _, elseIf := t.parent[p].(*ast.IfStmt); elseIf {
						return nil, "an else-if init statement"
					}
					st, scope = p, n
					break loop
				}
			case *ast.SwitchStmt:
				if p.Init == stmt {
					st, scope = p, n
					break loop
				}
			case *ast.TypeSwitchStmt:
				if p.Init == stmt {
					st, scope = p, n
					break loop
				}
			case *ast.ForStmt:
				if p.Init == stmt {
					st, scope = p, n
					break loop
				}
				return nil, "a for loop's post statement"
			}
			return nil, "a statement header"
		}
	}
	if st == nil {
		return nil, "not in a statement"
	}
	if why := t.earlierEffect(scope, call); why != "" {
		return nil, why
	}
	return st, ""
}

// earlierEffect reports a call in scope evaluated before call (to its
// left, or inside it) that could change a variable: one whose callee,
// receiver or arguments mention a variable.
func (t *translator) earlierEffect(scope ast.Node, call *ast.CallExpr) string {
	ancestors := map[ast.Node]bool{}
	for n := ast.Node(call); n != nil && n != scope; n = t.parent[n] {
		ancestors[n] = true
	}
	why := ""
	ast.Inspect(scope, func(n ast.Node) bool {
		if why != "" {
			return false
		}
		c, ok := n.(*ast.CallExpr)
		if !ok || c == call || ancestors[c] || c.End() > call.End() {
			return true
		}
		if tv, ok := t.info.Types[c.Fun]; ok && tv.IsType() {
			return true // a conversion
		}
		if _, ok := t.builtinName(c); ok {
			return true
		}
		if t.callMentionsVar(c) {
			why = t.srcOf(c.Fun) + " runs before it"
		}
		return true
	})
	return why
}

// callMentionsVar: call's callee, receiver or arguments name a variable
// other than one of a basic type (big.NewInt(i)): a number, string or
// bool, read or even written by the call, gives it no way to reach the
// receiver's storage; a variable of any other type might (a pointer,
// slice, map, struct holding one, or a func value), and so does a
// function literal (0070 decision 1, amended 2026-12-06).
func (t *translator) callMentionsVar(c *ast.CallExpr) bool {
	found := false
	ast.Inspect(c, func(n ast.Node) bool {
		if found {
			return false
		}
		if id, ok := n.(*ast.Ident); ok {
			if v, ok := t.info.Uses[id].(*types.Var); ok && !v.IsField() {
				if b, basic := v.Type().Underlying().(*types.Basic); !basic || b.Kind() == types.UnsafePointer || b.Kind() == types.UntypedNil {
					found = true
				}
			}
		}
		if _, ok := n.(*ast.FuncLit); ok {
			found = true
		}
		return true
	})
	return found
}
