package translate

import (
	"go/ast"
	"go/types"
	"sort"
)

// Lists of exclusive borrows (docs/design/0076-database-sql.md decision
// 1 (A)): a variadic ...any parameter pinned //gbc:param dest=mut becomes
// GBC's dest ...mut[any]. The list and its elements are the caller's
// borrows, lent for the call: checkMutLists reports, in Go's words, the
// uses that would keep or copy them, before GBC's checker reports the
// rest (an element reborrowed twice, the same variable passed twice).

// checkMutLists reports uses of a ...mut[any] parameter other than
// dest[i], dest[i:j] passed on with ..., len(dest), range dest and
// f(dest...), and elements dest[i] stored, sent, returned or appended.
func (t *translator) checkMutLists() {
	var vs []*types.Var
	for v := range t.mutLists {
		vs = append(vs, v)
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Pos() < vs[j].Pos() })
	for _, v := range vs {
		for _, id := range t.uses[v] {
			t.checkMutListUse(v, id)
		}
	}
}

func (t *translator) checkMutListUse(v *types.Var, id *ast.Ident) {
	e := t.outerParen(id)
	switch p := t.parent[e].(type) {
	case *ast.IndexExpr:
		if p.X == e {
			t.checkMutListElem(v, p)
			return
		}
	case *ast.SliceExpr:
		if p.X == e && t.spreadArg(t.outerParen(p)) {
			return
		}
	case *ast.RangeStmt:
		if p.X == e {
			if p.Value != nil && !isBlank(p.Value) {
				t.errorf(p.Value.Pos(), "%s is a list of borrows lent for the call (//gbc:param %s=mut, ...mut[any]): range over its indexes (for i := range %s) and use %s[i]", v.Name(), v.Name(), v.Name(), v.Name())
			}
			return
		}
	case *ast.CallExpr:
		if b, ok := t.builtinName(p); ok && b == "len" {
			return
		}
		if t.spreadArg(e) {
			return
		}
	}
	t.errorf(id.Pos(), "%s is a list of borrows lent for the call (//gbc:param %s=mut, ...mut[any]): it cannot be stored, copied, returned or captured; use %s[i], len(%s), range %s or pass it on with f(%s...)", v.Name(), v.Name(), v.Name(), v.Name(), v.Name(), v.Name())
}

// checkMutListElem reports an element dest[i] of a ...mut[any] list that
// is stored, sent, returned or appended: it is a borrow of the caller's
// variable, valid for the call.
func (t *translator) checkMutListElem(v *types.Var, ix *ast.IndexExpr) {
	e := t.outerParen(ix)
	kept := false
	switch p := t.parent[e].(type) {
	case *ast.AssignStmt:
		for _, r := range p.Rhs {
			if r == e {
				kept = true
			}
		}
	case *ast.ValueSpec, *ast.ReturnStmt, *ast.CompositeLit, *ast.KeyValueExpr:
		kept = true
	case *ast.SendStmt:
		kept = p.Value == e
	case *ast.CallExpr:
		if b, ok := t.builtinName(p); ok && b == "append" {
			kept = len(p.Args) > 0 && p.Args[0] != e
		}
	}
	if kept {
		t.errorf(ix.Pos(), "%s[...] is a borrow the caller lent for the call (//gbc:param %s=mut, ...mut[any]): it cannot be stored, sent or returned; pass it to a function that writes through it", v.Name(), v.Name())
	}
}

// outerParen returns e or the outermost parenthesized expression around
// it.
func (t *translator) outerParen(e ast.Expr) ast.Expr {
	for {
		p, ok := t.parent[e].(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p
	}
}

// spreadArg reports whether e is the spread argument of a call, f(e...).
func (t *translator) spreadArg(e ast.Expr) bool {
	call, ok := t.parent[e].(*ast.CallExpr)
	return ok && call.Ellipsis.IsValid() && len(call.Args) > 0 && call.Args[len(call.Args)-1] == e
}
