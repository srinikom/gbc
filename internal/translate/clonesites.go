package translate

import (
	"go/ast"
	"go/token"
)

// Clone sites (docs/design/0040-go-source-mode.md decision 4, M48 T6):
// //gbc:clone on a statement enables the -clone rewrite (copy where Go
// would share) for that statement only. For a compound statement (for,
// range, if, switch, select, block) the site is its header, not its
// body. The copy is acknowledged in the source, so no warning is
// printed (the -clone flag still warns at every site it rewrites).

type cloneSite struct {
	from, to token.Pos // [from, to)
	dir      int       // index in t.directives
}

func (t *translator) planCloneSites() {
	t.cloneSites = nil
	t.dirUsed = map[int]bool{}
	for i, d := range t.directives {
		if d.Name != "clone" {
			continue
		}
		s, ok := d.Node.(ast.Stmt)
		if !ok {
			continue
		}
		t.cloneSites = append(t.cloneSites, cloneSite{s.Pos(), headerEnd(s), i})
	}
}

// headerEnd is where the part of statement s that a statement directive
// covers ends: before the body of a compound statement.
func headerEnd(s ast.Stmt) token.Pos {
	switch s := s.(type) {
	case *ast.BlockStmt:
		return s.Lbrace
	case *ast.ForStmt:
		return s.Body.Lbrace
	case *ast.RangeStmt:
		return s.Body.Lbrace
	case *ast.IfStmt:
		return s.Body.Lbrace
	case *ast.SwitchStmt:
		return s.Body.Lbrace
	case *ast.TypeSwitchStmt:
		return s.Body.Lbrace
	case *ast.SelectStmt:
		return s.Body.Lbrace
	case *ast.LabeledStmt:
		return headerEnd(s.Stmt)
	}
	return s.End()
}

// cloneSite reports whether pos is in a statement marked //gbc:clone,
// and records that the directive took effect (stale check, T3).
func (t *translator) cloneSite(pos token.Pos) bool {
	for _, c := range t.cloneSites {
		if c.from <= pos && pos < c.to {
			t.dirUsed[c.dir] = true
			return true
		}
	}
	return false
}

// cloneOK: copying at pos is allowed by -clone or a //gbc:clone site;
// warn is true when the copy should be reported (-clone only).
func (t *translator) cloneOK(pos token.Pos) (ok, warn bool) {
	if t.cloneSite(pos) {
		return true, false
	}
	return t.opts.Clone, t.opts.Clone
}
