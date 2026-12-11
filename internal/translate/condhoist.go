package translate

import (
	"go/ast"
	"go/token"
	"sort"
)

// Temporaries where Go has no statement to put them before
// (docs/design/0043-translator-corpus-gaps.md decision 1). A borrowed
// call or slice expression is hoisted into "_tN := ...;" before its
// statement (hoist). In these positions there is none, so the translator
// makes one:
//
//	X && Y        _c := X; if _c { <Y's temporaries>; _c = Y }; ... _c ...
//	X || Y        _c := X; if !_c { ...; _c = Y }; ... _c ...
//	else if C {   else { <C's temporaries>; if C { ... } }
//	if init; C {  { init; <C's temporaries>; if C { ... } }  (switch too;
//	              also an if's comma-ok map read whose entry is cloned,
//	              { _r, ok := &m[k]; v := clone(*_r); if C { ... } })
//	for C {       for { <C's temporaries>; if !(C) { break }; ...
//	var v = E     var v = func() T { <E's temporaries>; return E }()
//
// Each rewrite has an anchor: where its declarations go and in which
// order. Everything it emits is ordinary GBC, checked again.

// anchor is where a hoisted temporary is declared: before the text at
// pos, ordered by key (higher first).
type anchor struct {
	pos  token.Pos
	key  int
	stmt ast.Stmt // the statement the temporary precedes, if any
	// region: the statement or expression the temporaries at this anchor
	// are evaluated for; calls in it before the hoisted expression are
	// hoisted ahead of it (callorder.go)
	region ast.Node
}

const (
	keyHoist  = 1<<40 + 1 // a temporary before its statement (edit.go)
	keyCopy   = 1 << 40   // a rewritten condition's copies
	keyBrace  = 1<<40 + 5 // { opening a block around a statement
	keyIfCond = 1<<40 - 10
	keyY      = 1<<40 + 4 // temporaries of a rewritten && / || right operand
)

// condPlan rewrites X && Y (or X || Y) whose Y needs a temporary.
type condPlan struct {
	bin  *ast.BinaryExpr
	at   anchor
	name string
}

type condHoists struct {
	plans  map[*ast.BinaryExpr]*condPlan
	failed map[*ast.BinaryExpr]bool
	braced map[ast.Stmt]bool // else-if and if/switch with a moved init: wrap in { }
	inits  map[ast.Stmt]bool // if/switch whose init moves before it
	// initPost: a statement emitted after a moved init (a comma-ok
	// map read's copy, generate.go)
	initPost map[ast.Stmt]string
	conds    map[*ast.ForStmt]bool
	vinits   map[ast.Expr]token.Pos // package-level initializers wrapped in a literal
	vrecv    map[ast.Expr]string    // ... whose value is this bound temporary receiver (recvreturn.go)
}

func (t *translator) resetCondHoists() {
	t.ch = condHoists{
		plans:    map[*ast.BinaryExpr]*condPlan{},
		failed:   map[*ast.BinaryExpr]bool{},
		braced:   map[ast.Stmt]bool{},
		inits:    map[ast.Stmt]bool{},
		initPost: map[ast.Stmt]string{},
		conds:    map[*ast.ForStmt]bool{},
		vinits:   map[ast.Expr]token.Pos{},
		vrecv:    map[ast.Expr]string{},
	}
}

// hoistAnchor finds where a temporary for e can be declared, planning the
// rewrites above when e is in a condition or an initializer.
func (t *translator) hoistAnchor(e ast.Node) (anchor, bool) {
	var prev ast.Node = e
	for n := t.parent[e]; n != nil; prev, n = n, t.parent[n] {
		switch s := n.(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return anchor{}, false
		case *ast.CaseClause:
			for _, x := range s.List {
				if prev == x {
					// evaluated only when the earlier cases do not match
					return anchor{}, false
				}
			}
		case *ast.ForStmt:
			if prev == s.Post && s.Post != nil {
				return anchor{}, false
			}
			if prev == s.Cond && s.Cond != nil {
				t.ch.conds[s] = true
				return anchor{pos: s.Body.Lbrace + 1, key: keyHoist, region: s.Cond}, true
			}
		case *ast.IfStmt:
			if prev == s.Cond || (prev == s.Init && s.Init != nil) {
				_, elseIf := t.parent[s].(*ast.IfStmt)
				if elseIf {
					t.ch.braced[s] = true
				}
				if s.Init != nil && prev == s.Cond {
					t.ch.braced[s] = true
					t.ch.inits[s] = true
					return anchor{pos: s.Pos(), key: keyIfCond, region: prev}, true
				}
				if elseIf {
					return anchor{pos: s.Pos(), key: keyHoist, stmt: s, region: prev}, true
				}
			}
		case *ast.SwitchStmt:
			if prev == s.Tag && s.Tag != nil && s.Init != nil {
				t.ch.braced[s] = true
				t.ch.inits[s] = true
				return anchor{pos: s.Pos(), key: keyIfCond, region: s.Tag}, true
			}
		case *ast.BinaryExpr:
			if (s.Op == token.LAND || s.Op == token.LOR) && prev == s.Y {
				if !t.planCond(s) {
					return anchor{}, false
				}
				return anchor{pos: s.Y.Pos(), key: keyY, region: s.Y}, true
			}
		case *ast.ValueSpec:
			if gd, ok := t.parent[s].(*ast.GenDecl); ok {
				if _, top := t.parent[gd].(*ast.File); top && len(s.Values) == len(s.Names) {
					if v, ok := prev.(ast.Expr); ok {
						t.ch.vinits[v] = s.Pos()
						return anchor{pos: v.Pos(), key: keyHoist, region: v}, true
					}
					return anchor{}, false
				}
			}
		}
		if st, ok := n.(ast.Stmt); ok {
			switch t.parent[n].(type) {
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
				if _, isCase := n.(*ast.CaseClause); !isCase {
					return anchor{pos: st.Pos(), key: keyHoist, stmt: st, region: st}, true
				}
			}
		}
	}
	return anchor{}, false
}

// planCond plans the rewrite of b, whose right operand needs a temporary.
func (t *translator) planCond(b *ast.BinaryExpr) bool {
	if t.ch.plans[b] != nil {
		return true
	}
	if t.ch.failed[b] {
		return false
	}
	at, ok := t.hoistAnchor(b)
	if !ok {
		t.ch.failed[b] = true
		return false
	}
	t.ch.plans[b] = &condPlan{bin: b, at: at, name: t.freshName(b, "c")}
	return true
}

// genCondHoists emits the planned rewrites of every file.
func (t *translator) genCondHoists() {
	var plans []*condPlan
	for _, p := range t.ch.plans {
		plans = append(plans, p)
	}
	// operands before the expressions containing them, then source order
	sort.Slice(plans, func(i, j int) bool {
		a, b := plans[i].bin, plans[j].bin
		if a.End() != b.End() {
			return a.End() < b.End()
		}
		return a.Pos() > b.Pos()
	})
	for _, p := range plans {
		b := p.bin
		ed := t.edFor(b)
		if t.hoistedAround(b) {
			t.errorf(b.Y.Pos(), "%s must be borrowed but is not addressable here; assign it to a variable first", t.srcOf(b.Y))
			continue
		}
		open := "if " + p.name + " { "
		if b.Op == token.LOR {
			open = "if !" + p.name + " { "
		}
		ed.insertCopyAt(t.off(p.at.pos), p.at.key-1, p.name+" := ", t.off(b.X.Pos()), t.off(b.X.End()), "; ", true, 0)
		ed.insertCopyAt(t.off(p.at.pos), p.at.key-1, open, t.off(b.Y.Pos()), t.off(b.Y.End()), " }; ", true, keyY)
		ed.insertKey(t.off(b.Y.Pos()), keyY-2, p.name+" = ")
		ed.replace(t.off(b.Pos()), t.off(b.End()), p.name)
	}
	for _, s := range sortedByPos(t.ch.braced) {
		ed := t.edFor(s)
		ed.insertKey(t.off(s.Pos()), keyBrace, "{ ")
		ed.suffixKey(t.off(s.End()), 1<<41, " }")
	}
	for _, s := range sortedByPos(t.ch.inits) {
		ed := t.edFor(s)
		var init ast.Stmt
		var next token.Pos
		switch s := s.(type) {
		case *ast.IfStmt:
			init, next = s.Init, s.Cond.Pos()
		case *ast.SwitchStmt:
			init, next = s.Init, s.Tag.Pos()
		}
		ed.insertCopyAt(t.off(s.Pos()), keyCopy, "", t.off(init.Pos()), t.off(init.End()), "; "+t.ch.initPost[s], true, 0)
		ed.moveOut(t.off(init.Pos()), t.off(next))
	}
	for _, s := range sortedByPos(t.ch.conds) {
		ed := t.edFor(s)
		at := t.off(s.Body.Lbrace + 1)
		ed.insertCopyAt(at, keyCopy-5, " if !(", t.off(s.Cond.Pos()), t.off(s.Cond.End()), ") { break };", true, 0)
		ed.moveOut(t.off(s.Cond.Pos()), t.off(s.Cond.End()))
	}
	var vs []ast.Expr
	for v := range t.ch.vinits {
		vs = append(vs, v)
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Pos() < vs[j].Pos() })
	for _, v := range vs {
		ed := t.edFor(v)
		ed.insertKey(t.off(v.Pos()), keyBrace, "func() "+t.gbcType(t.typeOf(v))+" { ")
		if name := t.ch.vrecv[v]; name != "" {
			// R.M(...) as a statement, then the bound receiver
			ed.suffixKey(t.off(v.End()), 1<<41, "; return "+name+" }()")
			continue
		}
		ed.insertKey(t.off(v.Pos()), keyCopy-5, "return ")
		ed.suffixKey(t.off(v.End()), 1<<41, " }()")
	}
}

// hoistedAround reports whether a hoisted temporary's expression
// contains b: its declaration would precede b's rewrite.
func (t *translator) hoistedAround(b *ast.BinaryExpr) bool {
	ed := t.edFor(b)
	lo, hi := t.off(b.Pos()), t.off(b.End())
	for _, x := range ed.edits {
		if x.kind == hoist && x.off <= lo && hi <= x.end {
			return true
		}
	}
	return false
}
