package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Captured variables of escaping literals (maintenance, 2026-12-04).
//
// A function literal that outlives its statement (escapingLit: returned,
// stored, sent) becomes an owning closure, a goroutine's literal takes
// what it uses, and a returned iterator gets a heap environment; either way GBC copies a captured Copy variable into
// the closure, where Go shares the variable. The copy is invisible
// unless the variable changes while both the closure and other code use
// it:
//
//	n := 0
//	fs := []func(){func() { n++ }}
//	fs[0]()
//	fmt.Println(n) // Go 1, GBC 0
//
// Such a program is rejected (0040: what GBC cannot match is an error).
// It is when a Copy local captured by such a literal C is written (in C,
// or outside C after C is created) and is also used after C is created
// outside C: later in the source, in another function literal, or (C in
// a loop around which the variable is declared) in another iteration's
// closure or statement. Non-Copy captures move into the closure, so a
// later use is already "use of moved value".
//
// Since M56 (docs/design/0046-shared-captures.md) such a variable is
// shared instead when it can be (sharedcaptures.go); the others are
// still rejected.
func (t *translator) planCaptureCopies() {
	t.capRejects = map[*types.Var][]capReject{}
	var order []*types.Var
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if !ok || !t.copiesCaptures(lit) {
				return true
			}
			for _, v := range t.checkCaptureCopies(lit) {
				if len(t.capRejects[v]) == 1 {
					order = append(order, v)
				}
			}
			return true
		})
	}
	t.planSharedCaptures(order)
}

// capReject is a capture-copy rejection, reported unless the variable is
// shared (0046).
type capReject struct {
	pos token.Pos
	msg string
}

// copiesCaptures reports whether lit gets its own copies of its Copy
// captures: an owning closure, a goroutine's literal (not in the wg.Go
// form), or a returned iterator (0034 decision 1).
// Parallel subtests check their captures themselves (parallel.go).
func (t *translator) copiesCaptures(lit *ast.FuncLit) bool {
	if _, ok := t.parallelRuns[lit]; ok {
		return false
	}
	if t.escapingLit(lit) {
		return true
	}
	if call, ok := t.parent[lit].(*ast.CallExpr); ok && unparen(call.Fun) == ast.Expr(lit) {
		// go func() {...}(): the goroutine takes what it uses, except in
		// the wg.Go form (a scoped goroutine borrowing its captures)
		if _, ok := t.parent[call].(*ast.GoStmt); ok {
			return !t.isWGGo(call)
		}
	}
	var n ast.Node = lit
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	_, ret := t.parent[n].(*ast.ReturnStmt)
	return ret
}

const effWrite = effMut | effLocal | effReassign

// checkCaptureCopies records the rejections of lit's captures in
// t.capRejects and returns the variables it records one for.
func (t *translator) checkCaptureCopies(lit *ast.FuncLit) []*types.Var {
	var out []*types.Var
	inside := func(n ast.Node, outer ast.Node) bool { return outer.Pos() <= n.Pos() && n.End() <= outer.End() }
	// the captured Copy locals, in order of their first capture
	var vars []*types.Var
	first := map[*types.Var]*ast.Ident{}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, _ := t.info.Uses[id].(*types.Var)
		if v == nil || v.IsField() || t.global(v) || inside(posNode(v.Pos()), lit) || !isCopy(v.Type()) {
			return true
		}
		if first[v] == nil {
			first[v] = id
			vars = append(vars, v)
		}
		return true
	})
	sort.SliceStable(vars, func(i, j int) bool { return first[vars[i]].Pos() < first[vars[j]].Pos() })
	// the loops around lit that do not declare the variable, and the
	// function literals around it (M56: each call of one creates another
	// closure, like an iteration)
	var loops []ast.Node
	for n := t.parent[lit]; n != nil; n = t.parent[n] {
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.FuncLit:
			loops = append(loops, n)
		case *ast.FuncDecl:
			n = nil
		}
		if n == nil {
			break
		}
	}
	for _, v := range vars {
		var loop ast.Node // the outermost loop around lit and not around v's declaration
		for _, l := range loops {
			if !inside(posNode(v.Pos()), l) {
				loop = l
			}
		}
		writes := false // a write that one side would miss
		var other *ast.Ident
		for _, id := range t.uses[v] {
			e := t.useEffect(id)
			in := inside(id, lit)
			after := !in && (id.Pos() >= lit.End() || t.inOtherLit(id, lit) || loop != nil && inside(id, loop))
			if e&effWrite != 0 && (in || after) {
				writes = true
			}
			if after && other == nil {
				other = id
			}
		}
		if loop != nil {
			// every iteration creates a closure of its own: another
			// iteration's closure is another user of the variable
			for _, id := range t.uses[v] {
				if inside(id, lit) && t.useEffect(id)&effWrite != 0 && other == nil {
					other = id
				}
			}
		}
		if !writes || other == nil {
			continue
		}
		const fix = "mark the variable //gbc:shared to share it (a statement that changes it then locks it), keep it inside the literal, pass it to the code that needs it, or write this code in a //go:build gbc file (docs/limitations.md)"
		out = append(out, v)
		if inside(other, lit) {
			where := "in a loop"
			if _, ok := loop.(*ast.FuncLit); ok {
				where = "inside another function literal (each call creates one)"
			}
			t.capRejects[v] = append(t.capRejects[v], capReject{first[v].Pos(), fmt.Sprintf("%s is captured by a function literal created %s and changed in it: Go's closures share the variable, GBC would give each its own copy; %s", v.Name(), where, fix)})
			continue
		}
		t.capRejects[v] = append(t.capRejects[v], capReject{first[v].Pos(), fmt.Sprintf("%s is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line %d): Go shares the variable, GBC would give the literal its own copy; %s", v.Name(), t.fset.Position(other.Pos()).Line, fix)})
	}
	return out
}

// inOtherLit reports whether id is inside a function literal that is not
// lit and does not contain lit.
func (t *translator) inOtherLit(id *ast.Ident, lit *ast.FuncLit) bool {
	for n := t.parent[id]; n != nil; n = t.parent[n] {
		if l, ok := n.(*ast.FuncLit); ok {
			return l != lit && !(l.Pos() <= lit.Pos() && lit.End() <= l.End())
		}
		if _, ok := n.(*ast.FuncDecl); ok {
			return false
		}
	}
	return false
}

// posNode is a zero-width node at p, for range tests.
type posNode token.Pos

func (p posNode) Pos() token.Pos { return token.Pos(p) }
func (p posNode) End() token.Pos { return token.Pos(p) }
