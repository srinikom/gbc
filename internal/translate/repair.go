package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"
)

// repair applies the fixes that keep the program's meaning (exact
// clones; inexact ones with -clone) for the GBC diagnostics; it reports
// whether anything changed.
func (t *translator) repair(outs []*rendered, ds []gbcDiag) bool {
	changed := false
	for _, d := range ds {
		var e ast.Expr
		switch {
		case movedRe.MatchString(d.msg):
			name := movedRe.FindStringSubmatch(d.msg)[1]
			if len(d.notes) == 0 {
				continue
			}
			e = t.findPlace(t.goPos(outs, d.notes[0].file, d.notes[0].off), name)
		case strings.HasPrefix(d.msg, "cannot move out of"):
			e = t.outermostPlaceAt(t.goPos(outs, d.file, d.off))
		case viewRe.MatchString(d.msg):
			// a sub-slice used as an owned slice: "x = x[a:b]" re-slices
			// a slice it replaces, so a copy is exact
			se := t.sliceExprAt(t.goPos(outs, d.file, d.off))
			if se == nil || t.clones[se] {
				continue
			}
			if !t.selfReslice(se) {
				if !t.opts.Clone {
					continue
				}
				t.warnf(se.Pos(), "-clone: %s is copied here (Go shares the elements; the copies differ if either is modified afterwards)", t.srcOf(se))
			}
			t.clones[se] = true
			changed = true
			continue
		default:
			continue
		}
		if e == nil || t.clones[e] {
			continue
		}
		ty := t.typeOf(e)
		if isCopy(ty) {
			continue
		}
		if !t.exactClone(ty) {
			if !t.opts.Clone {
				continue
			}
			t.warnf(e.Pos(), "-clone: %s is copied here (Go shares it; the copies differ if either is modified afterwards)", t.srcOf(e))
		}
		if g, name := t.goCapture(e); g != nil {
			dup := false
			for _, n := range t.goClones[g] {
				dup = dup || n == name
			}
			if !dup {
				t.goClones[g] = append(t.goClones[g], name)
				changed = true
			}
			continue
		}
		t.clones[e] = true
		changed = true
	}
	return changed
}

// findPlace finds the first expression at or after pos (within the
// statement containing pos) whose source text is name.
func (t *translator) findPlace(pos token.Pos, name string) ast.Expr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var best ast.Expr
	limit := token.NoPos
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if s, ok := n.(ast.Stmt); ok && s.Pos() <= pos && pos < s.End() {
			if _, blk := s.(*ast.BlockStmt); !blk {
				limit = s.End()
			}
		}
		return true
	})
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok || e.Pos() < pos || (limit.IsValid() && e.End() > limit) {
			return n != nil
		}
		switch e.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
		default:
			return true
		}
		if t.srcOf(e) != name && strings.ReplaceAll(t.srcOf(e), " ", "") != name {
			return true
		}
		if id, ok := e.(*ast.Ident); ok {
			if _, isVar := t.info.Uses[id].(*types.Var); !isVar {
				return true
			}
		}
		if best == nil || e.Pos() < best.Pos() || e.Pos() == best.Pos() && e.End() > best.End() {
			best = e
		}
		return true
	})
	return best
}

// outermostPlaceAt returns the largest place expression starting at pos.
func (t *translator) outermostPlaceAt(pos token.Pos) ast.Expr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var best ast.Expr
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok || e.Pos() != pos {
			return n != nil
		}
		switch e.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
			if best == nil || e.End() > best.End() {
				best = e
			}
		}
		return true
	})
	return best
}

var viewRe = regexp.MustCompile(`^cannot use .* \(type (mut)?view\[.*\]\) as type \[\]`)

// sliceExprAt returns the slice expression starting at pos.
func (t *translator) sliceExprAt(pos token.Pos) *ast.SliceExpr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var best *ast.SliceExpr
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if se, ok := n.(*ast.SliceExpr); ok && se.Pos() == pos && (best == nil || se.End() > best.End()) {
			best = se
		}
		return n == nil || n.Pos() <= pos && pos < n.End()
	})
	return best
}

// selfReslice reports "x = x[a:b]" (the old slice is replaced, so no
// alias of it survives the assignment).
func (t *translator) selfReslice(se *ast.SliceExpr) bool {
	as, ok := t.parent[se].(*ast.AssignStmt)
	if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 || as.Rhs[0] != ast.Expr(se) {
		return false
	}
	return t.srcOf(as.Lhs[0]) == t.srcOf(se.X)
}

// goCapture reports whether e is a variable captured by a goroutine
// literal (go func() { ... e ... }()) from an enclosing scope; the
// goroutine is then given its own clone: { e := clone(e); go ... }.
func (t *translator) goCapture(e ast.Expr) (*ast.GoStmt, string) {
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil, ""
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil {
		return nil, ""
	}
	for n := t.parent[ast.Node(id)]; n != nil; n = t.parent[n] {
		if fl, ok := n.(*ast.FuncLit); ok {
			if call, ok := t.parent[fl].(*ast.CallExpr); ok && call.Fun == ast.Expr(fl) {
				if g, ok := t.parent[call].(*ast.GoStmt); ok && !(fl.Pos() <= v.Pos() && v.Pos() < fl.End()) {
					return g, id.Name
				}
			}
		}
		if _, ok := n.(*ast.FuncDecl); ok {
			break
		}
	}
	return nil, ""
}
