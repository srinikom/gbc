package translate

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
	"unicode"
)

// Locked shared captures (M56 T2, docs/design/0046-shared-captures.md
// decision 3): //gbc:shared on a Copy-typed local that is not an
// integer or bool,
//
//	//gbc:shared
//	sum := 0.0
//	add := func(x float64) { sum += x } // an owning closure
//
// makes it arc[mutex[T]]. A statement that changes it holds the lock
// for the statement (one guard per statement and handle, LockChecked so
// that a re-entrant use panics instead of deadlocking); every other use
// reads a copy under the lock through a generated helper, so a statement
// that only reads holds nothing:
//
//	sum := arc(mutex(float64(0.0)))
//	_sum := clone(sum)
//	add := &func(x float64) { _g_sum := _sum.LockChecked(); (*_g_sum) += x; _g_sum.Unlock() }
//	fmt.Println(_shared_float64(&sum))

// compoundStmt reports whether s holds other statements: a use whose
// innermost statement is s is in its header (a condition, a tag, a
// range expression, a case), where no guard can be held.
func compoundStmt(s ast.Node) bool {
	switch s.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt,
		*ast.SelectStmt, *ast.CaseClause, *ast.CommClause, *ast.LabeledStmt, *ast.BlockStmt:
		return true
	}
	return false
}

// lockedZero is the zero value of a locked shared variable's type.
func (t *translator) lockedZero(ty types.Type) string {
	switch ty.Underlying().(type) {
	case *types.Struct, *types.Array:
		return t.gbcType(ty) + "{}"
	}
	return t.gbcType(ty) + "(0)"
}

// lockedGetter generates the helper reading a copy of a locked shared
// variable of type ty: func _shared_T(h ref[arc[mutex[T]]]) T.
func (t *translator) lockedGetter(ty types.Type) string {
	gt := t.gbcType(ty)
	var b strings.Builder
	for _, r := range gt {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	name := "_shared_" + b.String()
	t.addHelper(name, fmt.Sprintf("func %s(h ref[arc[mutex[%s]]]) %s {\n\tg := h.LockChecked()\n\tv := *g\n\tg.Unlock()\n\treturn v\n}\n", name, gt, gt))
	return name
}

// genLockedUses rewrites the uses of a locked shared variable; handle
// names the handle in scope at a node.
func (t *translator) genLockedUses(sc *sharedCap, handle func(ast.Node) string) {
	v := sc.v
	type key struct {
		stmt ast.Node
		h    string
	}
	writes := map[key]bool{}
	count := map[key]int{}
	for _, id := range t.uses[v] {
		k := key{t.stmtOf(id), handle(id)}
		count[k]++
		if t.placeEffect(id, id)&(effMut|effLocal|effReassign) != 0 {
			writes[k] = true
		}
	}
	getter := ""
	guards := map[key]string{}
	reported := map[key]bool{}
	for _, id := range t.uses[v] {
		t.handled[id] = true
		h := handle(id)
		k := key{t.stmtOf(id), h}
		if !writes[k] {
			if getter == "" {
				getter = t.lockedGetter(v.Type())
			}
			t.replaceNode(id, getter+"(&"+h+")")
			continue
		}
		if compoundStmt(k.stmt) {
			t.errorf(id.Pos(), "%s is shared (//gbc:shared, arc[mutex[%s]]) and changed in a condition, tag or range clause here: change it in a statement of its own", v.Name(), t.gbcType(v.Type()))
			continue
		}
		g, ok := guards[k]
		if !ok {
			if st, ok2 := t.hoistPoint(id); ok2 && ast.Node(st) == k.stmt {
				g = t.freshName(st, "g_"+v.Name())
				t.insertAt(st.Pos(), g+" := "+h+".LockChecked(); ")
				switch st.(type) {
				case *ast.ReturnStmt, *ast.BranchStmt:
				default:
					t.insertAt(st.End(), "; "+g+".Unlock()")
				}
			}
			guards[k] = g
		}
		if g == "" {
			// no statement can hold the guard (a for post statement, an
			// if or switch init): a temporary guard for the one use
			if count[k] > 1 {
				if reported[k] {
					continue
				}
				reported[k] = true
				t.errorf(id.Pos(), "%s is shared (//gbc:shared, arc[mutex[%s]]): write this statement's uses of %s as separate statements (each takes the lock)", v.Name(), t.gbcType(v.Type()), v.Name())
				continue
			}
			t.replaceNode(id, "(*"+h+".LockChecked())")
			continue
		}
		t.replaceNode(id, "(*"+g+")")
	}
}
