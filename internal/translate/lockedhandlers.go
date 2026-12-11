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
//	srv.ConnState = func(c, s) { n++ }    ->  srv.ConnState = http.LockedConnState(&func(c, s) { n++ })
//	t.Proxy = func(r) (*url.URL, error)   ->  t.Proxy = http.LockedProxy(&func(r) (*url.URL, error) {...})

// A lockedWrapper is a library function that makes a thread-safe owning
// closure of one that is not, by calling it under its own lock.
type lockedWrapper struct {
	sig  string // the thread-safe closure type, as the checker spells it
	conv string // the defined type converted to ("http.HandlerFunc"), or ""
	name string // the wrapper, in pkg
	pkg  string // the wrapper's package
	what string // -explain: what the closure is
	runs string // -explain: what is serialized
}

// lockedWrappers are the library's thread-safe owning closure types with
// a lock-guarded fallback (0078 decision 3 (C)): http.HandlerFunc
// (M99 T3), Server.ConnState (M99 T8), Transport.Proxy (M99 T9) and
// slog's HandlerOptions.ReplaceAttr (M99 T12).
var lockedWrappers = []lockedWrapper{
	{"*func(sync, mut[http.ResponseWriter], mut[http.Request])", "http.HandlerFunc", "LockedHandlerFunc", "net/http", "handler", "its requests are serialized"},
	{"*func(sync, ref[net.Conn], http.ConnState)", "", "LockedConnState", "net/http", "ConnState hook", "the connections' calls are serialized"},
	{"*func(sync, ref[http.Request]) (*url.URL, error)", "", "LockedProxy", "net/http", "Proxy function", "the requests' calls are serialized"},
	{"*func(sync, view[string], slog.Attr) slog.Attr", "", "LockedReplaceAttr", "log/slog", "ReplaceAttr function", "the handlers' calls are serialized"},
}

// lockedHandlerRepair handles the checker's rejection of a value given
// for one of lockedWrappers' types: a function literal that is not
// thread-safe ("cannot use this function literal as a thread-safe owning
// closure (*func(sync, mut[http.ResponseWriter], mut[http.Request]))")
// or a value whose captures are not known ("cannot use h (type
// *func(...)) as type http.HandlerFunc ...: its captures are not known
// here").
func (t *translator) lockedHandlerRepair(pos token.Pos, msg string) bool {
	var e ast.Expr
	var lw *lockedWrapper
	for i := range lockedWrappers {
		w := &lockedWrappers[i]
		switch {
		case strings.HasPrefix(msg, "cannot use this function literal as a thread-safe owning closure ("+w.sig+")"):
			e = t.funcLitAt(pos)
		case strings.Contains(msg, "its captures are not known here") &&
			(w.conv != "" && strings.Contains(msg, " as type "+w.conv+" in ") || strings.Contains(msg, " as type "+w.sig[1:]+" in ")):
			e = t.outermostExprAt(pos)
		default:
			continue
		}
		lw = w
		break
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
	if t.lockedHandlers[e] != nil {
		return false
	}
	if t.lockedHandlers == nil {
		t.lockedHandlers = map[ast.Expr]*lockedWrapper{}
	}
	t.lockedHandlers[e] = lw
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

// genLockedHandler writes the lockedWrapper for a value
// lockedHandlerRepair marked: a conversion http.HandlerFunc(x) becomes
// http.LockedHandlerFunc(x), any other value x is wrapped.
func (t *translator) genLockedHandler(e ast.Expr) {
	lw := t.lockedHandlers[e]
	if lw == nil {
		return
	}
	q := t.importName(t.files[t.fileIndex(e.Pos())], lw.pkg)
	if c, ok := e.(*ast.CallExpr); ok && t.stdOwnFnConv(c) {
		t.replaceNode(c.Fun, q+"."+lw.name)
		return
	}
	t.wrapNode(e, q+"."+lw.name+"(", ")", lvClone) // outside the & of an owning literal
}

// lockedNote is -explain's note for a value wrapped in lw.
func lockedNote(lw *lockedWrapper) string {
	return pkgBase(lw.pkg) + "." + lw.name + ": this " + lw.what + " changes what it captures, or its captures are not known, so it is not thread-safe: each call holds its own lock and " + lw.runs + ", where Go runs them at once"
}

// pkgBase is the last element of an import path.
func pkgBase(path string) string { return path[strings.LastIndex(path, "/")+1:] }
