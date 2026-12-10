package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// Go evaluates the calls, method calls and receive operations of an
// expression in lexical left-to-right order (Go spec, "Order of
// evaluation"). A temporary hoisted before its statement (hoist) runs its
// expression ahead of the calls written before it, so those calls are
// hoisted first, into temporaries of their own, in source order:
//
//	fmt.Println(t.A(), errors.Is(t.B(), e))
//	_t1 := t.A(); _t2 := t.B(); fmt.Println(_t1, errors.Is(&_t2, &e))
//
// A call is hoisted this way only when its result is a single owned
// value: a call whose result borrows its receiver or arguments, a
// conversion or a pure builtin (len, new, make, ...) stays in place, and
// the right operand of && and || (evaluated only conditionally) too.

// orderBefore hoists the calls of at.region evaluated before e.
func (t *translator) orderBefore(e ast.Expr, at anchor) {
	if at.region == nil || t.ordering[e] {
		return
	}
	t.ordering[e] = true
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		if n == nil || n.Pos() >= e.Pos() {
			return false // e, or after it
		}
		if n.End() > e.Pos() {
			return true // contains e
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				ast.Inspect(x.X, visit) // Y runs only conditionally
				return false
			}
		case *ast.CallExpr:
			if t.orderUnit(x) {
				t.hoistOrdered(x, at)
				return false
			}
		case *ast.UnaryExpr:
			if x.Op == token.ARROW {
				t.hoistOrdered(x, at)
				return false
			}
		}
		return true
	}
	ast.Inspect(at.region, visit)
}

// orderUnit reports whether call has effects Go orders and a single owned
// result that a temporary can hold.
func (t *translator) orderUnit(call *ast.CallExpr) bool {
	if tv, ok := t.info.Types[call.Fun]; ok && tv.IsType() {
		return false // a conversion
	}
	var b *types.Builtin
	switch f := unparen(call.Fun).(type) {
	case *ast.Ident:
		b, _ = t.info.Uses[f].(*types.Builtin)
	case *ast.SelectorExpr:
		b, _ = t.info.Uses[f.Sel].(*types.Builtin) // unsafe.Sizeof
	}
	if b != nil {
		switch b.Name() {
		case "append", "recover":
		default:
			return false // pure, or no result
		}
	}
	tv, ok := t.info.Types[call]
	if !ok || !tv.IsValue() {
		return false
	}
	if _, tuple := tv.Type.(*types.Tuple); tuple {
		return false
	}
	if t.recvReturnRecv(call) != nil {
		return false
	}
	if fn := t.calleeFunc(call); fn != nil && (t.borrowsReceiver(fn) || t.refFuncs[fn] != nil) {
		return false
	}
	return true
}

// hoistOrdered hoists x before at, for orderBefore.
func (t *translator) hoistOrdered(x ast.Expr, at anchor) {
	if t.hoistNames[x] != "" {
		return
	}
	t.orderBefore(x, at)
	name := t.newTemp()
	t.hoistNames[x] = name
	t.edFor(x).hoistOrder(t.off(at.pos), at.key, t.off(x.Pos()), t.off(x.End()), name)
	if d, ok := at.stmt.(*ast.DeferStmt); ok && t.inLoop(d) {
		t.deferWraps[d] = append(t.deferWraps[d], name+" "+t.gbcType(t.typeOf(x)))
	}
}

// newTemp returns a fresh _tN name.
func (t *translator) newTemp() string {
	t.tmp++
	name := fmt.Sprintf("_t%d", t.tmp)
	for t.usedName(name) {
		t.tmp++
		name = fmt.Sprintf("_t%d", t.tmp)
	}
	return name
}
