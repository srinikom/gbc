package translate

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"
)

// A type assertion on an owned call result moves out of it
// (docs/design/0072-translator-corpus-gaps-4.md decision 7j). GBC's
// x.(T) borrows x (0005), so `typed[i] = Add(k, v).(map[string]any)`
// cannot store the borrow. The call's result is an owned temporary
// nobody else sees, so the assertion may move the dynamic value out:
// the call is spilled to a variable of its own in the Go source,
//
//	typed[i] = Add(k, v).(map[string]any)
//	->  _gbctake1 := Add(k, v); typed[i] = _gbctake1.(map[string]any)
//
// and genAssert writes the assertion on such a variable as
// take(*mut(_gbctake1).(T)): a checked assertion (Go's panic on a
// mismatch) whose value is moved out, leaving T's zero value in the
// interface, which is dropped at the end of the block. Only statements
// in a block's list whose other expressions call nothing are rewritten,
// so the call keeps its place in Go's order of evaluation.

const takePrefix = "_gbctake"

// planAssertTakes adds the spills to uses.
func (t *translator) planAssertTakes(uses map[int][]offsetUse) {
	if t.opts.StdPath != "" {
		return
	}
	for id := range t.info.Defs {
		if strings.HasPrefix(id.Name, takePrefix) {
			return // the program's own names: leave it alone
		}
	}
	next := 1
	for fi, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			var list []ast.Stmt
			switch b := n.(type) {
			case *ast.BlockStmt:
				list = b.List
			case *ast.CaseClause:
				list = b.Body
			case *ast.CommClause:
				list = b.Body
			default:
				return true
			}
			for _, s := range list {
				ta := t.takeAssert(s)
				if ta == nil {
					continue
				}
				name := takePrefix + strconv.Itoa(next)
				next++
				s, call := s, ta.X
				uses[fi] = append(uses[fi], offsetUse{node: s, gen: func(r *offsetRender) string {
					return name + " := " + r.node(call) + "; " + r.text(s.Pos(), call.Pos()) + name + r.text(call.End(), s.End())
				}})
			}
			return true
		})
	}
}

// takeAssert is the assertion of statement s to rewrite: s is
// `lhs = call().(T)`, `v := call().(T)` or `return call().(T)` with T a
// type that is neither an interface, a pointer (other than a library
// pointer GBC represents as a value) nor implicitly copyable,
// and nothing else in s calls a function.
func (t *translator) takeAssert(s ast.Stmt) *ast.TypeAssertExpr {
	var rhs ast.Expr
	var rest []ast.Expr
	switch x := s.(type) {
	case *ast.AssignStmt:
		if len(x.Rhs) != 1 || len(x.Lhs) != 1 {
			return nil
		}
		rhs, rest = x.Rhs[0], x.Lhs
	case *ast.ReturnStmt:
		if len(x.Results) != 1 {
			return nil
		}
		rhs = x.Results[0]
	default:
		return nil
	}
	ta, ok := unparen(rhs).(*ast.TypeAssertExpr)
	if !ok || ta.Type == nil {
		return nil
	}
	call, ok := unparen(ta.X).(*ast.CallExpr)
	if !ok || !isIfaceType(t.info.TypeOf(call)) {
		return nil
	}
	if tv, ok := t.info.Types[call.Fun]; ok && tv.IsType() {
		return nil // a conversion, not a call
	}
	ty := t.info.TypeOf(ta)
	if ty == nil || isIfaceType(ty) || isCopy(ty) {
		return nil
	}
	if _, ptr := ty.Underlying().(*types.Pointer); ptr && !t.stdPtr(ty) {
		// (a library pointer GBC hands out as a value moves out as one:
		// st.SysUsage().(*syscall.Rusage), M99 T13)
		return nil
	}
	for _, e := range rest {
		calls := false
		ast.Inspect(e, func(n ast.Node) bool {
			if _, ok := n.(*ast.CallExpr); ok {
				calls = true
			}
			return !calls
		})
		if calls {
			return nil
		}
	}
	return ta
}

// takeAssertVar reports whether x is a variable planAssertTakes made.
func (t *translator) takeAssertVar(x ast.Expr) bool {
	id, ok := unparen(x).(*ast.Ident)
	if !ok || !strings.HasPrefix(id.Name, takePrefix) {
		return false
	}
	v, ok := t.info.Uses[id].(*types.Var)
	return ok && !t.global(v) && isIfaceType(v.Type())
}
