package translate

import (
	"go/ast"
	"go/types"
)

// Consuming receivers (docs/design/0044-consuming-receivers.md decisions
// 1-3): //gbc:recv own pins a value receiver owned, so the method lowers
// to GBC's by-value receiver and a call moves the receiver (copies a
// Copy one). Go copies the receiver; a later use of a moved one is "use
// of moved value", never a silent difference.

// consumesRecv reports whether method fn takes its receiver by value in
// GBC: a //gbc:recv own pin on a non-Copy value receiver.
func (t *translator) consumesRecv(fn *types.Func) bool {
	fd := t.funcs[fn]
	if fd == nil || fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
		return false
	}
	v, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
	if v == nil || isCopy(v.Type()) {
		return false
	}
	if m, ok := t.pins[v]; ok {
		return m == mOwned
	}
	_, slice := v.Type().Underlying().(*types.Slice)
	return slice && t.returnsResize(v) // return z[:n] (0066 decision 1)
}

// recvOwnAdvice is the advice for a move out of the borrowed value
// receiver v (GBC's "cannot move out of *v"): pin it owned. "" if v is
// not a value receiver.
func (t *translator) recvOwnAdvice(v *types.Var) string {
	if v == nil {
		return ""
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 || t.info.Defs[fd.Recv.List[0].Names[0]] != v {
			continue
		}
		if _, ptr := fd.Recv.List[0].Type.(*ast.StarExpr); ptr {
			return ""
		}
		return "the receiver " + v.Name() + " is borrowed; add //gbc:recv own above " + fd.Name.Name + " if " + fd.Name.Name + " consumes it (its callers then move it)"
	}
	return ""
}
