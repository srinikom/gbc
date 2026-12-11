package translate

import (
	"go/ast"
	"go/token"
	"strings"
)

// Handlers that are not thread-safe (M99 T3,
// docs/design/0078-os-net-http-slog-coverage.md decision 3 (C)).
// http.HandlerFunc is a thread-safe owning closure *func(sync, ...):
// GBC's checker accepts a function literal for it only when the
// literal's captures are only read and all thread-safe, and a value of
// unknown captures (a func parameter) not at all. A Go handler that
// changes what it captures (a data race in Go once requests run
// concurrently) or whose captures are unknown is still accepted: the
// translation wraps it in http.LockedHandlerFunc, which calls it under
// its own lock, so its requests are serialized (as 0050's HandleFunc
// routes were). The repair reacts to the checker's rejection, so a
// thread-safe handler is never locked; each wrapped handler is listed
// by -explain and gbc translate's report.
//
//	http.HandlerFunc(func(w, r) { n++ })  ->  http.LockedHandlerFunc(&func(w, r) { n++ })
//	mux.HandleFunc("/", h)                ->  mux.HandleFunc(&"/", http.LockedHandlerFunc(h))

// lockedHandlerRepair handles the checker's rejection of a value given
// for an http.HandlerFunc: a function literal that is not thread-safe
// ("cannot use this function literal as a thread-safe owning closure
// (*func(sync, mut[http.ResponseWriter], mut[http.Request]))") or a
// value whose captures are not known ("cannot use h (type *func(...))
// as type http.HandlerFunc ...: its captures are not known here").
func (t *translator) lockedHandlerRepair(pos token.Pos, msg string) bool {
	var e ast.Expr
	switch {
	case strings.HasPrefix(msg, "cannot use this function literal as a thread-safe owning closure (*func(sync, mut[http.ResponseWriter], mut[http.Request]))"):
		e = t.funcLitAt(pos)
	case strings.Contains(msg, " as type http.HandlerFunc in ") && strings.Contains(msg, "its captures are not known here"):
		e = t.outermostExprAt(pos)
	default:
		return false
	}
	if e == nil {
		return false
	}
	for {
		p, ok := t.parent[e].(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p
	}
	if c, ok := t.parent[e].(*ast.CallExpr); ok && t.stdOwnFnConv(c) {
		e = c // http.HandlerFunc(lit): the conversion becomes the wrapper
	}
	if t.lockedHandlers[e] {
		return false
	}
	if t.lockedHandlers == nil {
		t.lockedHandlers = map[ast.Expr]bool{}
	}
	t.lockedHandlers[e] = true
	return true
}

// funcLitAt returns the function literal starting at pos.
func (t *translator) funcLitAt(pos token.Pos) *ast.FuncLit {
	var lit *ast.FuncLit
	for _, f := range t.files {
		if pos < f.Pos() || pos >= f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit != nil || n == nil || n.Pos() > pos || n.End() <= pos {
				return false
			}
			if fl, ok := n.(*ast.FuncLit); ok && fl.Pos() == pos {
				lit = fl
				return false
			}
			return true
		})
	}
	return lit
}

// genLockedHandler writes http.LockedHandlerFunc for a value
// lockedHandlerRepair marked: a conversion http.HandlerFunc(x) becomes
// http.LockedHandlerFunc(x), any other value x is wrapped.
func (t *translator) genLockedHandler(e ast.Expr) {
	if !t.lockedHandlers[e] {
		return
	}
	q := t.importName(t.files[t.fileIndex(e.Pos())], "net/http")
	if c, ok := e.(*ast.CallExpr); ok && t.stdOwnFnConv(c) {
		t.replaceNode(c.Fun, q+".LockedHandlerFunc")
		return
	}
	t.wrapNode(e, q+".LockedHandlerFunc(", ")", lvClone) // outside the & of an owning literal
}
