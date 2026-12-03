package translate

import (
	"go/ast"
	"go/token"
)

// Take sites (docs/design/0040-go-source-mode.md decision 4, M48 T7):
// //gbc:take on a statement lets a move out of a place that GBC rejects
// ("cannot move out of b.items, which is behind a reference", or a use
// after a move) become take(place): the value moves and the place is
// left zero. Go keeps the old value there, so the output matches Go
// only when the program does not read the place again before writing
// it (the usual "out := b.items; b.items = nil"); otherwise it is a
// class 2 difference the directive acknowledges. As for //gbc:clone,
// a compound statement's site is its header.

type takeSite struct {
	from, to token.Pos
	dir      int
}

func (t *translator) planTakeSites() {
	t.takeSites = nil
	t.takes = map[ast.Expr]bool{}
	for i, d := range t.directives {
		if s, ok := d.Node.(ast.Stmt); ok && d.Name == "take" {
			t.takeSites = append(t.takeSites, takeSite{s.Pos(), headerEnd(s), i})
		}
	}
}

// takeSite reports whether pos is in a statement marked //gbc:take and
// records that the directive took effect.
func (t *translator) takeSite(pos token.Pos) bool {
	for _, s := range t.takeSites {
		if s.from <= pos && pos < s.to {
			t.dirUsed[s.dir] = true
			return true
		}
	}
	return false
}

// takeable: e is a place take() accepts (a variable, field or element).
func takeable(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return true
	case *ast.IndexExpr:
		return true
	case *ast.StarExpr:
		return takeable(e.X)
	}
	return false
}
