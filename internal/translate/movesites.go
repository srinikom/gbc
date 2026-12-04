package translate

import (
	"go/ast"
	"go/token"
)

// Move sites (M53 T2, proposal P1; docs/design/0040-go-source-mode.md
// "//gbc:move"): //gbc:move on a statement asserts that the values it
// assigns or passes are moved, as GBC moves them, where Go copies a
// string or struct. The translator does not repair such a move with a
// copy: a later use of the moved variable is GBC's "use of moved value"
// error. The directive is stricter than Go and never changes what an
// accepted program does, so it is not a divergence, and it is never
// stale (it asserts the move whether or not a later use exists). As for
// //gbc:clone, a compound statement's site is its header.

func (t *translator) planMoveSites() {
	t.moveSites = nil
	for i, d := range t.directives {
		if s, ok := d.Node.(ast.Stmt); ok && d.Name == "move" {
			t.moveSites = append(t.moveSites, takeSite{s.Pos(), headerEnd(s), i})
		}
	}
}

// moveSite reports whether pos is in a statement marked //gbc:move and
// records that the directive took effect.
func (t *translator) moveSite(pos token.Pos) bool {
	for _, s := range t.moveSites {
		if s.from <= pos && pos < s.to {
			t.dirUsed[s.dir] = true
			return true
		}
	}
	return false
}
