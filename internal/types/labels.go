package types

import (
	"go/ast"
	"go/token"

	"gbc/internal/diag"
)

// Labels, goto, labeled break/continue and fallthrough (M16,
// docs/design/0018-labels.md). The rules are Go's; they are checked by a
// pass over each function body (function literals have their own label
// scope) before the body's statements are checked.

type labelDecl struct {
	stmt  *ast.LabeledStmt
	block []ast.Stmt // the statement list holding the label
	path  []any      // enclosing statement lists, outermost first (identity: *[]ast.Stmt)
	used  bool
}

type gotoRef struct {
	stmt *ast.BranchStmt
	path []any
	top  []ast.Stmt
}

// checkLabels validates the labels and branch statements of one function
// body.
func (c *checker) checkLabels(body *ast.BlockStmt) {
	labels := map[string]*labelDecl{}
	var gotos []gotoRef
	type enclosing struct {
		label string
		stmt  ast.Stmt
	}
	var encl []enclosing
	var path []any

	var stmts func(list []ast.Stmt, key any)
	var stmt func(s ast.Stmt, list []ast.Stmt)
	stmts = func(list []ast.Stmt, key any) {
		path = append(path, key)
		for _, s := range list {
			stmt(s, list)
		}
		path = path[:len(path)-1]
	}
	clauses := func(b *ast.BlockStmt, typeSwitch bool) {
		for i, cl := range b.List {
			switch cl := cl.(type) {
			case *ast.CaseClause:
				for j, s := range cl.Body {
					if br, ok := s.(*ast.BranchStmt); ok && br.Tok == token.FALLTHROUGH {
						switch {
						case typeSwitch:
							c.errorf(br.Pos(), diag.Type, "cannot fallthrough in type switch")
						case j != len(cl.Body)-1:
							c.errorf(br.Pos(), diag.Type, "fallthrough statement out of place")
						case i == len(b.List)-1:
							c.errorf(br.Pos(), diag.Type, "cannot fallthrough final case in switch")
						}
						c.fallOK[br] = !typeSwitch && j == len(cl.Body)-1 && i != len(b.List)-1
					}
				}
				stmts(cl.Body, cl)
			case *ast.CommClause:
				stmts(cl.Body, cl)
			}
		}
	}
	stmt = func(s ast.Stmt, list []ast.Stmt) {
		label := ""
		for {
			ls, ok := s.(*ast.LabeledStmt)
			if !ok {
				break
			}
			name := ls.Label.Name
			if name != "_" {
				if prev := labels[name]; prev != nil {
					c.errorf(ls.Label.Pos(), diag.Type, "label %s already defined at %s", name, c.fset.Position(prev.stmt.Label.Pos()))
				} else {
					labels[name] = &labelDecl{stmt: ls, block: list, path: append([]any(nil), path...)}
				}
			}
			label = name
			s = ls.Stmt
		}
		switch s := s.(type) {
		case *ast.BlockStmt:
			stmts(s.List, s)
		case *ast.IfStmt:
			stmts(s.Body.List, s.Body)
			if s.Else != nil {
				stmt(s.Else, nil)
			}
		case *ast.ForStmt:
			encl = append(encl, enclosing{label, s})
			stmts(s.Body.List, s.Body)
			encl = encl[:len(encl)-1]
		case *ast.RangeStmt:
			encl = append(encl, enclosing{label, s})
			stmts(s.Body.List, s.Body)
			encl = encl[:len(encl)-1]
		case *ast.SwitchStmt:
			encl = append(encl, enclosing{label, s})
			clauses(s.Body, false)
			encl = encl[:len(encl)-1]
		case *ast.TypeSwitchStmt:
			encl = append(encl, enclosing{label, s})
			clauses(s.Body, true)
			encl = encl[:len(encl)-1]
		case *ast.SelectStmt:
			encl = append(encl, enclosing{label, s})
			clauses(s.Body, false)
			encl = encl[:len(encl)-1]
		case *ast.BranchStmt:
			if s.Tok == token.FALLTHROUGH {
				if _, ok := c.fallOK[s]; !ok {
					c.fallOK[s] = false
					c.errorf(s.Pos(), diag.Type, "fallthrough statement out of place")
				}
				return
			}
			if s.Label == nil {
				return
			}
			name := s.Label.Name
			switch s.Tok {
			case token.GOTO:
				gotos = append(gotos, gotoRef{stmt: s, path: append([]any(nil), path...), top: list})
			case token.BREAK, token.CONTINUE:
				found := false
				for i := len(encl) - 1; i >= 0; i-- {
					if encl[i].label != name {
						continue
					}
					found = true
					if l := labels[name]; l != nil {
						l.used = true
					}
					switch encl[i].stmt.(type) {
					case *ast.ForStmt, *ast.RangeStmt:
					default:
						if s.Tok == token.CONTINUE {
							c.errorf(s.Label.Pos(), diag.Type, "invalid continue label %s", name)
						}
					}
					break
				}
				if !found {
					if labels[name] == nil && !c.labelLater(body, name) {
						c.errorf(s.Label.Pos(), diag.Type, "label %s not defined", name)
					} else {
						if l := labels[name]; l != nil {
							l.used = true
						}
						c.errorf(s.Label.Pos(), diag.Type, "invalid %s label %s", s.Tok, name)
					}
				}
			}
		}
	}
	stmts(body.List, body)

	for _, g := range gotos {
		name := g.stmt.Label.Name
		l := labels[name]
		if l == nil {
			c.errorf(g.stmt.Label.Pos(), diag.Type, "label %s not defined", name)
			continue
		}
		l.used = true
		// The label's statement list must enclose the goto.
		key := l.path[len(l.path)-1]
		depth := -1
		for i, k := range g.path {
			if k == key && i == len(l.path)-1 {
				depth = i
			}
		}
		if depth < 0 {
			c.errorf(g.stmt.Pos(), diag.Type, "goto %s jumps into block starting at %s", name, c.fset.Position(c.blockStart(l)))
			continue
		}
		// The statement of the label's list that contains the goto.
		var from ast.Stmt
		for _, s := range l.block {
			if s.Pos() <= g.stmt.Pos() && g.stmt.End() <= s.End() {
				from = s
			}
		}
		if g.stmt.Pos() < l.stmt.Pos() {
			// forward: no variable declarations may be skipped
			for _, s := range l.block {
				if from != nil && s.Pos() <= from.Pos() || s.Pos() >= l.stmt.Pos() {
					continue
				}
				if p, ok := declaresVar(s); ok {
					c.errorf(g.stmt.Pos(), diag.Type, "goto %s jumps over variable declaration at line %d", name, c.fset.Position(p).Line)
					break
				}
			}
			continue
		}
		// backward: the statements between the label and the goto form a
		// loop; defer statements in them run once per pass (M20).
		for _, s := range l.block {
			ast.Inspect(s, func(n ast.Node) bool { return markLoopDefers(c, n, l.stmt.Pos(), g.stmt.End()) })
		}
	}
	for name, l := range labels {
		if !l.used {
			c.errorf(l.stmt.Label.Pos(), diag.Type, "label %s defined and not used", name)
		}
	}
}

func markLoopDefers(c *checker, n ast.Node, from, to token.Pos) bool {
	switch n := n.(type) {
	case *ast.FuncLit:
		return false
	case *ast.DeferStmt:
		if n.Pos() > from && n.Pos() < to {
			c.loopDefers[n] = true
		}
	}
	return true
}

// labelLater reports whether name labels some statement of body (used to
// tell "not defined" from "invalid label" for break/continue).
func (c *checker) labelLater(body *ast.BlockStmt, name string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.LabeledStmt:
			if n.Label.Name == name {
				found = true
			}
		}
		return !found
	})
	return found
}

func (c *checker) blockStart(l *labelDecl) token.Pos {
	switch k := l.path[len(l.path)-1].(type) {
	case *ast.BlockStmt:
		return k.Lbrace
	case *ast.CaseClause:
		return k.Colon
	case *ast.CommClause:
		return k.Colon
	}
	return l.stmt.Pos()
}

// declaresVar reports whether s declares a variable in its block.
func declaresVar(s ast.Stmt) (token.Pos, bool) {
	for {
		ls, ok := s.(*ast.LabeledStmt)
		if !ok {
			break
		}
		s = ls.Stmt
	}
	switch s := s.(type) {
	case *ast.DeclStmt:
		if gd, ok := s.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
			return gd.Pos(), true
		}
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE {
			return s.Lhs[0].Pos(), true
		}
	}
	return token.NoPos, false
}
