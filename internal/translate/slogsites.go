package translate

import (
	"fmt"
	"go/ast"
	"go/types"
	"path/filepath"
	"strconv"
)

// slog's call sites and ReplaceAttr (M99 T12,
// docs/design/0078-os-net-http-slog-coverage.md decision 8).
//
// GBC records no call frames, so a logging call's source position
// (Record.PC, Record.Source, HandlerOptions.AddSource) is resolved where
// the call is written, as runtime.Caller(0) is (callers.go): each direct
// call of a slog logging function or *Logger method becomes its GBC-only
// ...At form with the call's site as a first argument, the enclosing
// function's Go name, the file's absolute path and the line:
//
//	slog.Info("m", "k", v)   ->  slog.InfoAt(slog.Source{Function: "main.main", File: "/abs/main.go", Line: 12}, "m", "k", v)
//	l.LogAttrs(ctx, lv, ...) ->  l.LogAttrsAt(slog.Source{...}, ctx, lv, ...)
//
// Method values and expressions, calls through an interface, and the
// standard library's own calls keep the plain form (their records have
// no source, as Go's with a zero PC).
//
// HandlerOptions.ReplaceAttr is a thread-safe owning closure shared by
// the handlers behind an arc (slog.ShareReplaceAttr); the value a Go
// program gives the field is wrapped, and a literal that is not
// thread-safe gets lockedhandlers.go's slog.LockedReplaceAttr inside:
//
//	&slog.HandlerOptions{ReplaceAttr: f}  ->  &slog.HandlerOptions{ReplaceAttr: slog.ShareReplaceAttr(f)}
//	opts.ReplaceAttr = f                  ->  opts.ReplaceAttr = slog.ShareReplaceAttr(f)

// slogSiteFuncs are the logging functions and Logger methods with an
// ...At form.
var slogSiteFuncs = map[string]bool{
	"Debug": true, "Info": true, "Warn": true, "Error": true,
	"DebugContext": true, "InfoContext": true, "WarnContext": true, "ErrorContext": true,
	"Log": true, "LogAttrs": true,
}

// lvShare wraps outside every other wrapping of a value (lockedhandlers'
// lvClone included).
const lvShare = lvClone + 1

// genSlogSites rewrites the logging calls and ReplaceAttr values of f.
func (t *translator) genSlogSites(f *ast.File) {
	if t.opts.StdPath != "" {
		return
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			t.genSlogSite(f, n)
		case *ast.CompositeLit:
			if !isSlogOptions(t.typeOf(n)) {
				return true
			}
			for _, el := range n.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "ReplaceAttr" {
						t.shareReplaceAttr(f, kv.Value)
					}
				}
			}
		case *ast.AssignStmt:
			if len(n.Lhs) != len(n.Rhs) {
				return true
			}
			for i, l := range n.Lhs {
				if sel, ok := unparen(l).(*ast.SelectorExpr); ok && sel.Sel.Name == "ReplaceAttr" && isSlogOptions(t.typeOf(sel.X)) {
					t.shareReplaceAttr(f, n.Rhs[i])
				}
			}
		}
		return true
	})
}

// isSlogOptions reports whether ty is slog.HandlerOptions or a pointer
// to it.
func isSlogOptions(ty types.Type) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "log/slog" && n.Obj().Name() == "HandlerOptions"
}

// shareReplaceAttr wraps a value given to HandlerOptions.ReplaceAttr.
func (t *translator) shareReplaceAttr(f *ast.File, v ast.Expr) {
	if id, ok := unparen(v).(*ast.Ident); ok && id.Name == "nil" {
		return
	}
	t.wrapNode(v, t.importName(f, "log/slog")+".ShareReplaceAttr(", ")", lvShare)
}

// genSlogSite rewrites call when it is a direct call of a logging
// function or *Logger method.
func (t *translator) genSlogSite(f *ast.File, call *ast.CallExpr) {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || !slogSiteFuncs[sel.Sel.Name] || len(call.Args) == 0 {
		return
	}
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "log/slog" {
		return
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		rt := sig.Recv().Type()
		if p, ok := rt.(*types.Pointer); ok {
			rt = p.Elem()
		}
		if n, ok := rt.(*types.Named); !ok || n.Obj().Name() != "Logger" {
			return
		}
		if s := t.info.Selections[sel]; s == nil || s.Kind() != types.MethodVal {
			return // a method expression
		}
	}
	pos := t.fset.Position(call.Pos())
	file := pos.Filename
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	src := fmt.Sprintf("%s.Source{Function: %s, File: %s, Line: %d}, ", t.importName(f, "log/slog"), strconv.Quote(t.callerName(f, call)), strconv.Quote(file), pos.Line)
	t.replaceNode(sel.Sel, sel.Sel.Name+"At")
	t.replaceRange(call.Lparen, call.Lparen+1, "("+src)
}
