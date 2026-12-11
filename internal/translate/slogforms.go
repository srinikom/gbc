package translate

import (
	"go/ast"
	"go/token"
	"sort"
	"strings"
)

// slog's two handler forms (M99 T11,
// docs/design/0078-os-net-http-slog-coverage.md decision 6 (a)).
// slog.NewTextHandler and NewJSONHandler own their writer and return a
// slog.Handler implementation; a Go program that gives them &buf and
// reads buf afterwards (the common test idiom) gets the borrowing form
// instead, a slog.BorrowingHandler, which is not a Handler value, and
// slog.New of it is slog.NewBorrowing. The repair reacts to the
// checker's rejections, so a handler that can own its writer is never
// borrowing:
//
//	slog.NewTextHandler(&buf, nil)   ->  slog.NewBorrowingTextHandler(&buf, nil)
//	slog.New(h)  (h borrowing)       ->  slog.NewBorrowing(h)
//
// A borrowing handler used where Go uses a slog.Handler value is still
// rejected ("does not implement slog.Handler").

// slogForms are the slog functions with a borrowing form.
var slogForms = map[string]string{
	"NewTextHandler": "NewBorrowingTextHandler",
	"NewJSONHandler": "NewBorrowingJSONHandler",
	"New":            "NewBorrowing",
}

// slogFormRepair handles the checker's rejection of a borrowed writer
// given to slog.NewTextHandler/NewJSONHandler ("an owned interface value
// cannot be made from a reference ... in argument to
// slog.NewTextHandler") and of a borrowing handler given to slog.New
// ("cannot use h (type slog.BorrowingHandler[...]) as slog.Handler
// value in argument to slog.New").
func (t *translator) slogFormRepair(pos token.Pos, msg string) bool {
	var name string
	switch {
	case strings.Contains(msg, "an owned interface value cannot be made from a reference"):
		for _, n := range []string{"NewTextHandler", "NewJSONHandler"} {
			if strings.Contains(msg, " in argument to slog."+n) {
				name = n
			}
		}
	case strings.Contains(msg, "slog.BorrowingHandler") && strings.Contains(msg, " in argument to slog.New"):
		name = "New"
	}
	if name == "" {
		return false
	}
	e := t.outermostExprAt(pos)
	for e != nil {
		c, ok := t.parent[e].(*ast.CallExpr)
		if !ok {
			if p, ok := t.parent[e].(*ast.ParenExpr); ok {
				e = p
				continue
			}
			return false
		}
		fn := t.calleeFunc(c)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "log/slog" || fn.Name() != name {
			return false
		}
		if t.slogBorrows[c] != "" {
			return false
		}
		if t.slogBorrows == nil {
			t.slogBorrows = map[*ast.CallExpr]string{}
		}
		t.slogBorrows[c] = slogForms[name]
		return true
	}
	return false
}

// genSlogForms renames the calls slogFormRepair marked in f.
func (t *translator) genSlogForms(f *ast.File) {
	var cs []*ast.CallExpr
	for c := range t.slogBorrows {
		if t.fileIndex(c.Pos()) == t.fileIndex(f.Pos()) {
			cs = append(cs, c)
		}
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].Pos() < cs[j].Pos() })
	for _, c := range cs {
		switch fn := unparen(c.Fun).(type) {
		case *ast.SelectorExpr:
			t.replaceNode(fn.Sel, t.slogBorrows[c])
		case *ast.Ident:
			t.replaceNode(fn, t.slogBorrows[c]) // a dot import
		}
	}
}
