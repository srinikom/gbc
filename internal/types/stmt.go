package types

import (
	"go/ast"
	"go/token"
	"strings"

	"gbc/internal/diag"
)

func (c *checker) openScope()  { c.scope = NewScope(c.scope) }
func (c *checker) closeScope() { c.scope = c.scope.parent }

func (c *checker) blockStmts(list []ast.Stmt) {
	for i := range list {
		c.slot, c.rangeLabel = &list[i], ""
		c.stmt(list[i])
	}
}

func (c *checker) declareVar(id *ast.Ident, t *Type) *Var {
	v := &Var{Name: id.Name, Type: t, Pos: id.Pos(), ID: c.id(), Owner: c.fn}
	c.info.Defs[id] = v
	if id.Name == "_" {
		return v
	}
	if prev := c.scope.Insert(id.Name, v); prev != nil {
		c.errorf(id.Pos(), diag.Type, "%s redeclared in this block", id.Name)
	}
	return v
}

// rhsTypes evaluates right-hand sides for n destinations, supporting a single
// multi-value call. It returns one TV per destination (or nil on mismatch).
func (c *checker) rhsTypes(lhsN int, rhs []ast.Expr, hints []*Type) ([]TV, bool) {
	if _, _, ok := c.errorsAsCall(rhs[0]); ok && len(rhs) == 1 && lhsN == 2 && !c.inReturn {
		if !c.rewriteErrorsAs(&rhs[0]) {
			return nil, false
		}
	}
	if u, ok := unparen(rhs[0]).(*ast.UnaryExpr); ok && u.Op == token.ARROW && len(rhs) == 1 && lhsN == 2 && !c.inReturn {
		tv := c.expr(u, nil)
		if tv.Type.Kind == Invalid {
			return nil, false
		}
		c.info.Types[rhs[0]] = tv
		c.info.Recvs[u].CommaOk = true
		return []TV{{Mode: Value, Type: tv.Type}, {Mode: Value, Type: TBool}}, true
	}
	if ta, ok := unparen(rhs[0]).(*ast.TypeAssertExpr); ok && len(rhs) == 1 && lhsN == 2 && !c.inReturn {
		tv := c.expr(ta, nil)
		c.info.Types[rhs[0]] = tv
		if tv.Type.Kind == Invalid {
			return nil, false
		}
		ai := c.info.Asserts[ta]
		if ai.Mut {
			c.errorf(ta.Pos(), diag.Unsupported, "comma-ok type assertion on a mutable interface reference is not supported; use a type switch")
			return nil, false
		}
		if !IsIface(ai.Target) && !Zeroable(ai.Target) {
			c.errorf(ta.Pos(), diag.Type, "comma-ok type assertion to %s needs a zero value to refer to on failure; use a type switch", ai.Target)
			return nil, false
		}
		ai.CommaOk = true
		return []TV{{Mode: Value, Type: tv.Type}, {Mode: Value, Type: TBool}}, true
	}
	if len(rhs) == 1 && lhsN > 1 {
		tv := c.expr(rhs[0], nil)
		if tv.Type.Kind == Invalid {
			return nil, false
		}
		if mi, amp := c.commaOkMap(rhs[0]); mi != nil && lhsN == 2 && !c.inReturn {
			v := mi.Map.Elem
			if amp && !Zeroable(v) && !c.blankFirst {
				c.errorf(rhs[0].Pos(), diag.Type, "comma-ok lookup %s needs a zero value of %s to refer to when the key is missing; test for the key with _, ok := %s", exprStr(rhs[0]), v, exprStr(rhs[0]))
				return nil, false
			}
			if !amp && !IsCopy(v) && !c.blankFirst {
				c.errorf(rhs[0].Pos(), diag.Move, "cannot copy value of non-copyable type %s out of map entry %s; borrow it: r, ok := &%s", v, exprStr(rhs[0]), exprStr(rhs[0]))
				return nil, false
			}
			mi.CommaOk = true
			return []TV{{Mode: Value, Type: tv.Type}, {Mode: Value, Type: TBool}}, true
		}
		if tv.Type.Kind != Tuple || len(tv.Type.Elems) != lhsN {
			c.errorf(rhs[0].Pos(), diag.Type, "assignment mismatch: %d variables but %s returns %s", lhsN, exprStr(rhs[0]), describeCount(tv.Type))
			return nil, false
		}
		var out []TV
		for _, t := range tv.Type.Elems {
			out = append(out, TV{Mode: Value, Type: t})
		}
		return out, true
	}
	if len(rhs) != lhsN {
		c.errorf(rhs[0].Pos(), diag.Type, "assignment mismatch: %d variables but %d values", lhsN, len(rhs))
		for _, r := range rhs {
			c.expr(r, nil)
		}
		return nil, false
	}
	var out []TV
	for i, r := range rhs {
		var h *Type
		if hints != nil {
			h = hints[i]
		}
		tv := c.expr(r, h)
		if tv.Type.Kind == Tuple && len(tv.Type.Elems) > 1 {
			c.errorf(r.Pos(), diag.Type, "assignment mismatch: 1 variable but %s returns %d values", exprStr(r), len(tv.Type.Elems))
			tv = invalid
		}
		out = append(out, tv)
	}
	return out, false
}

// target checks that the checked expression x of l can be assigned to.
// Packages, builtins and types have no type to propagate an earlier error,
// so they are reported here.
func (c *checker) target(l ast.Expr, x TV) bool {
	if x.Mode == Variable {
		return x.Type.Kind != Invalid
	}
	switch x.Mode {
	case TypeExpr, FuncMode, NoValue:
	default:
		if x.Type.Kind == Invalid {
			return false // already reported
		}
	}
	c.errorf(l.Pos(), diag.Type, "cannot assign to %s (neither addressable nor a map index expression)", exprStr(l))
	return false
}

func isBlank(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "_"
}

// commaOkMap recognizes m[k] and &m[k] on maps.
func (c *checker) commaOkMap(e ast.Expr) (*MapIndex, bool) {
	r := unparen(e)
	amp := false
	if u, ok := r.(*ast.UnaryExpr); ok && u.Op == token.AND {
		r, amp = unparen(u.X), true
	}
	if ix, ok := r.(*ast.IndexExpr); ok {
		return c.info.MapIndex[ix], amp
	}
	return nil, false
}

func describeCount(t *Type) string {
	if t.Kind == Tuple {
		if len(t.Elems) == 0 {
			return "no value"
		}
		return string(rune('0'+len(t.Elems))) + " values"
	}
	return "1 value"
}

func (c *checker) stmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.BlockStmt:
		if m := c.rfMarks[s]; m != nil {
			c.rangeDefer(s, m) // a defer in a range-over-func loop body
			return
		}
		c.openScope()
		c.blockStmts(s.List)
		c.closeScope()
	case *ast.EmptyStmt:
	case *ast.ExprStmt:
		call, ok := unparen(s.X).(*ast.CallExpr)
		if !ok && isRecv(s.X) {
			c.expr(s.X, nil) // <-ch as a statement: the value is discarded
			return
		}
		if !ok {
			c.expr(s.X, nil)
			c.errorf(s.Pos(), diag.Type, "%s (value) is not used", exprStr(s.X))
			return
		}
		tv := c.expr(call, nil)
		if ci := c.info.Calls[call]; ci != nil && (ci.Kind == CallConversion || ci.Kind == CallFmt && ci.Name == "Errorf" ||
			ci.Kind == CallBuiltin && (ci.Name == "len" || ci.Name == "cap" || ci.Name == "append" || ci.Name == "make" || ci.Name == "new" || ci.Name == "mut" || ci.Name == "clone" || ci.Name == "min" || ci.Name == "max")) {
			if tv.Type.Kind != Invalid {
				c.errorf(s.Pos(), diag.Type, "%s (value) is not used", exprStr(s.X))
			}
		}
	case *ast.DeclStmt:
		gd, ok := s.Decl.(*ast.GenDecl)
		if !ok {
			c.errorf(s.Pos(), diag.Syntax, "unexpected declaration")
			return
		}
		switch gd.Tok {
		case token.VAR:
			for _, sp := range gd.Specs {
				c.varSpec(sp.(*ast.ValueSpec))
			}
		case token.CONST:
			c.constDecl(gd)
		case token.TYPE:
			for _, sp := range gd.Specs {
				c.localType(sp.(*ast.TypeSpec))
			}
		default:
			c.errorf(gd.Pos(), diag.Syntax, "unexpected declaration")
		}
	case *ast.AssignStmt:
		c.assignStmt(s)
	case *ast.IncDecStmt:
		x := c.expr(s.X, nil)
		if !c.target(s.X, x) {
			return
		}
		if !IsNumeric(x.Type) {
			c.errorf(s.Pos(), diag.Type, "invalid operation: %s%s (non-numeric type %s)", exprStr(s.X), s.Tok, x.Type)
		} else {
			c.mapInsert(s.X)
		}
	case *ast.ReturnStmt:
		res := c.fn.Results
		if len(s.Results) == 0 {
			if len(res) > 0 && c.fn.ResultVars == nil {
				c.errorf(s.Pos(), diag.Type, "not enough return values (have 0, want %d)", len(res))
			}
			for _, v := range c.fn.ResultVars {
				if v.Name == "_" {
					continue
				}
				if o := c.scope.Lookup(v.Name); o != Object(v) {
					c.errorf(s.Pos(), diag.Type, "result parameter %s not in scope at return", v.Name)
				}
			}
			return
		}
		if len(res) == 0 {
			c.errorf(s.Pos(), diag.Type, "too many return values")
			c.argsOnly(&ast.CallExpr{Args: s.Results})
			return
		}
		if len(res) == 1 && len(s.Results) == 1 && c.resizeReturn(s.Results[0], res[0]) {
			return
		}
		c.inReturn = true
		tvs, tuple := c.rhsTypes(len(res), s.Results, res)
		c.inReturn = false
		if tvs == nil {
			return
		}
		if tuple {
			for i, tv := range tvs {
				if !Identical(tv.Type, res[i]) {
					c.errorf(s.Results[0].Pos(), diag.Type, "cannot use %s value as %s in return statement", tv.Type, res[i])
				}
			}
			return
		}
		for i, r := range s.Results {
			c.assign(r, tvs[i], res[i], "return statement")
		}
	case *ast.IfStmt:
		c.openScope()
		if s.Init != nil {
			c.stmt(s.Init)
		}
		c.cond(s.Cond)
		c.stmt(s.Body)
		if s.Else != nil {
			c.stmt(s.Else)
		}
		c.closeScope()
	case *ast.ForStmt:
		c.openScope()
		if s.Init != nil {
			c.stmt(s.Init)
		}
		if s.Cond != nil {
			c.cond(s.Cond)
		}
		if s.Post != nil {
			if as, ok := s.Post.(*ast.AssignStmt); ok && as.Tok == token.DEFINE {
				c.errorf(s.Post.Pos(), diag.Syntax, "cannot declare in post statement of for loop")
			}
			c.stmt(s.Post)
		}
		c.loopDepth++
		c.stmt(s.Body)
		c.loopDepth--
		c.closeScope()
	case *ast.RangeStmt:
		c.rangeStmt(s)
	case *ast.SwitchStmt:
		c.openScope()
		if s.Init != nil {
			c.stmt(s.Init)
		}
		var tag TV
		if s.Tag != nil {
			tag = c.expr(s.Tag, nil)
			if c.isValue(s.Tag, tag) {
				tag = c.defaultType(s.Tag, tag)
				if tag.Type.Kind != Invalid && !ComparableValue(tag.Type) {
					if IsAggregate(tag.Type) {
						c.errorf(s.Tag.Pos(), diag.Type, "cannot switch on %s (type %s is not comparable: %s)", exprStr(s.Tag), tag.Type, NotComparableWhy(tag.Type))
					} else {
						c.errorf(s.Tag.Pos(), diag.Type, "cannot switch on %s (type %s is not comparable)", exprStr(s.Tag), tag.Type)
					}
				}
			}
		}
		seenDefault := false
		for _, cl := range s.Body.List {
			cc := cl.(*ast.CaseClause)
			if cc.List == nil {
				if seenDefault {
					c.errorf(cc.Pos(), diag.Type, "multiple defaults in switch")
				}
				seenDefault = true
			}
			for _, e := range cc.List {
				if s.Tag != nil {
					x := c.expr(e, nil)
					if tag.Type != nil && tag.Type.Kind != Invalid && x.Type.Kind != Invalid {
						c.assign(e, x, tag.Type, "switch case")
					}
				} else {
					c.cond(e)
				}
			}
			c.openScope()
			c.loopDepth += 0
			c.breakable(func() { c.blockStmts(cc.Body) })
			c.closeScope()
		}
		c.closeScope()
	case *ast.BranchStmt:
		if s.Label != nil {
			return // checked by checkLabels
		}
		switch s.Tok {
		case token.BREAK:
			if c.loopDepth == 0 && c.switchDepth == 0 {
				c.errorf(s.Pos(), diag.Type, "break is not in a loop or switch")
			}
		case token.CONTINUE:
			if c.loopDepth == 0 {
				c.errorf(s.Pos(), diag.Type, "continue is not in a loop")
			}
		}
	case *ast.DeferStmt:
		if c.isWGCall(s.Call) {
			sel := unparen(s.Call.Fun).(*ast.SelectorExpr)
			c.errorf(s.Pos(), diag.Type, "defer %s.%s() is not needed: a sync.WaitGroup waits for its goroutines when it goes out of scope", exprStr(sel.X), sel.Sel.Name)
			return
		}
		if c.loopDepth > 0 || c.loopDefers[s] {
			c.info.LoopDefers[s] = true // docs/design/0022-defer-loops.md
		}
		if fl, ok := unparen(s.Call.Fun).(*ast.FuncLit); ok {
			c.deferLit = fl
		}
		c.expr(s.Call, nil)
		c.deferLit = nil
		ci := c.info.Calls[s.Call]
		if ci != nil && ci.IsVariadic() {
			c.errorf(s.Pos(), diag.Unsupported, "defer of a call to variadic %s is not supported (its ... arguments are borrowed by the call); defer a function literal: defer func() { ... }()", exprStr(s.Call.Fun))
		} else if ci != nil && (ci.Kind == CallIface || ci.Kind == CallFmt && (ci.Name == "Errorf" || strings.HasPrefix(ci.Name, "F"))) {
			c.errorf(s.Pos(), diag.Unsupported, "defer of %s is not supported", exprStr(s.Call.Fun))
		} else if ci != nil && ci.Kind != CallFunc && ci.Kind != CallMethod && ci.Kind != CallFmt && ci.Kind != CallValue &&
			!(ci.Kind == CallBuiltin && (ci.Name == "print" || ci.Name == "println")) &&
			!(ci.Kind == CallSync && ci.ElemTyp.Kind == CountWG) { // defer wg.Done() (0060)
			c.errorf(s.Pos(), diag.Unsupported, "defer of %s is not supported", exprStr(s.Call.Fun))
		}
	case *ast.GoStmt:
		c.goStmt(s)
	case *ast.SelectStmt:
		c.selectStmt(s)
	case *ast.SendStmt:
		c.sendStmt(s)
	case *ast.LabeledStmt:
		if _, ok := s.Stmt.(*ast.RangeStmt); ok {
			c.slot, c.rangeLabel = &s.Stmt, s.Label.Name
		}
		c.stmt(s.Stmt) // labels are checked by checkLabels
	case *ast.TypeSwitchStmt:
		c.typeSwitch(s)
	default:
		c.errorf(s.Pos(), diag.Syntax, "unexpected statement")
	}
}

func (c *checker) breakable(f func()) {
	c.switchDepth++
	f()
	c.switchDepth--
}

func (c *checker) cond(e ast.Expr) {
	x := c.expr(e, nil)
	if x.Type.Kind == Invalid || !c.isValue(e, x) {
		return
	}
	if !IsBoolean(x.Type) {
		c.errorf(e.Pos(), diag.Type, "non-boolean condition %s (type %s)", exprStr(e), x.Type)
		return
	}
	c.convert(e, x, TBool)
}

func (c *checker) varSpec(vs *ast.ValueSpec) {
	c.nilableAt = vs.Type // a local may be nil-able (0058 decision 1)
	defer func() { c.nilableAt = nil }()
	c.varSpecWith(vs, func(_ int, n *ast.Ident, t *Type) {
		v := c.declareVar(n, t)
		v.NoValue = len(vs.Values) == 0
	})
}

// varSpecWith checks a var spec; declare declares its i'th name.
func (c *checker) varSpecWith(vs *ast.ValueSpec, declare func(i int, n *ast.Ident, t *Type)) {
	var t *Type
	if vs.Type != nil {
		c.wgDecl = c.fn != nil && c.initSpec == nil
		t = c.typ(vs.Type)
		c.wgDecl = false
		if t.Kind == WaitGroup && len(vs.Values) > 0 {
			c.errorf(vs.Values[0].Pos(), diag.Type, "a sync.WaitGroup cannot be initialized from a value: declare it with var %s sync.WaitGroup", vs.Names[0].Name)
			return
		}
	}
	if len(vs.Values) == 0 {
		if t == nil {
			c.errorf(vs.Pos(), diag.Syntax, "missing type or init expr")
			return
		}
		for i, n := range vs.Names {
			declare(i, n, t)
		}
		return
	}
	var hints []*Type
	if t != nil {
		for range vs.Names {
			hints = append(hints, t)
		}
	}
	c.blankFirst = vs.Names[0].Name == "_"
	tvs, tuple := c.rhsTypes(len(vs.Names), vs.Values, hints)
	c.blankFirst = false
	types := make([]*Type, len(vs.Names))
	for i := range vs.Names {
		vt := TInvalid
		if tvs != nil {
			switch {
			case t != nil:
				vt = t
				if tuple {
					if !Identical(tvs[i].Type, t) {
						c.errorf(vs.Values[0].Pos(), diag.Type, "cannot assign %s to %s", tvs[i].Type, t)
					}
				} else {
					c.assign(vs.Values[i], tvs[i], t, "variable declaration")
				}
			case tuple:
				vt = tvs[i].Type
			default:
				if c.isValue(vs.Values[i], tvs[i]) {
					vt = maybeValue(c.defaultType(vs.Values[i], tvs[i]).Type)
				}
			}
		}
		types[i] = vt
	}
	for i, n := range vs.Names {
		declare(i, n, types[i])
	}
}

func (c *checker) assignStmt(s *ast.AssignStmt) {
	switch s.Tok {
	case token.DEFINE:
		var hints []*Type
		// Existing variables in the same scope act as hints/targets.
		anyNew := false
		for _, l := range s.Lhs {
			id, ok := l.(*ast.Ident)
			if !ok {
				c.errorf(l.Pos(), diag.Syntax, "non-name %s on left side of :=", exprStr(l))
				return
			}
			var h *Type
			if v, ok := c.scope.objs[id.Name].(*Var); ok && id.Name != "_" {
				h = v.Type
			} else if id.Name != "_" {
				anyNew = true
			}
			hints = append(hints, h)
		}
		if !anyNew {
			c.errorf(s.Pos(), diag.Type, "no new variables on left side of :=")
		}
		c.blankFirst = isBlank(s.Lhs[0])
		tvs, tuple := c.rhsTypes(len(s.Lhs), s.Rhs, hints)
		c.blankFirst = false
		var newVars []func()
		for i, l := range s.Lhs {
			id := l.(*ast.Ident)
			if v, ok := c.scope.objs[id.Name].(*Var); ok && id.Name != "_" {
				c.info.Uses[id] = v
				if tvs != nil && !tuple {
					c.assign(s.Rhs[i], tvs[i], v.Type, "assignment")
				} else if tvs != nil && v.Type.Kind != Invalid && !Identical(tvs[i].Type, v.Type) {
					c.errorf(l.Pos(), diag.Type, "cannot assign %s to %s", tvs[i].Type, v.Type)
				}
				continue
			}
			vt := TInvalid
			if tvs != nil {
				if tuple {
					vt = tvs[i].Type
				} else if c.isValue(s.Rhs[i], tvs[i]) {
					vt = maybeValue(c.defaultType(s.Rhs[i], tvs[i]).Type)
				}
			}
			id2, vt2 := id, vt
			newVars = append(newVars, func() { c.declareVar(id2, vt2) })
		}
		for _, f := range newVars {
			f()
		}
	case token.ASSIGN:
		var lts []*Type
		for _, l := range s.Lhs {
			if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
				lts = append(lts, nil)
				continue
			}
			x := c.expr(l, nil)
			if c.target(l, x) {
				c.mapInsert(l)
			} else {
				x.Type = TInvalid
			}
			lts = append(lts, x.Type)
		}
		c.noteSelfAssign(s)
		if c.maybeReslice(s, lts) || c.ownedResize(s, lts) || c.sliceInPlace(s, lts) {
			return
		}
		c.blankFirst = isBlank(s.Lhs[0])
		tvs, tuple := c.rhsTypes(len(s.Lhs), s.Rhs, lts)
		c.blankFirst = false
		if tvs == nil {
			return
		}
		for i := range s.Lhs {
			if lts[i] == nil {
				if !tuple && c.isValue(s.Rhs[i], tvs[i]) {
					c.defaultType(s.Rhs[i], tvs[i])
				}
				continue
			}
			if tuple {
				if lts[i].Kind != Invalid && !Identical(tvs[i].Type, lts[i]) {
					c.errorf(s.Lhs[i].Pos(), diag.Type, "cannot assign %s to %s", tvs[i].Type, lts[i])
				}
			} else {
				c.assign(s.Rhs[i], tvs[i], lts[i], "assignment")
			}
		}
	default: // op-assign
		if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
			c.errorf(s.Pos(), diag.Syntax, "assignment operation %s requires single-valued expressions", s.Tok)
			return
		}
		x := c.expr(s.Lhs[0], nil)
		if !c.target(s.Lhs[0], x) {
			c.expr(s.Rhs[0], nil)
			return
		}
		c.mapInsert(s.Lhs[0])
		op := opAssign[s.Tok]
		bin := &ast.BinaryExpr{X: s.Lhs[0], OpPos: s.TokPos, Op: op, Y: s.Rhs[0]}
		saved := c.info.Types[s.Lhs[0]]
		r := c.binary(bin)
		c.info.Types[s.Lhs[0]] = saved
		if r.Type.Kind != Invalid && x.Type.Kind != Invalid && !Identical(r.Type, x.Type) && !IsUntyped(r.Type) {
			c.errorf(s.Pos(), diag.Type, "invalid operation: %s %s %s (mismatched types)", exprStr(s.Lhs[0]), s.Tok, exprStr(s.Rhs[0]))
		}
	}
}

var opAssign = map[token.Token]token.Token{
	token.ADD_ASSIGN: token.ADD, token.SUB_ASSIGN: token.SUB, token.MUL_ASSIGN: token.MUL,
	token.QUO_ASSIGN: token.QUO, token.REM_ASSIGN: token.REM, token.AND_ASSIGN: token.AND,
	token.OR_ASSIGN: token.OR, token.XOR_ASSIGN: token.XOR, token.SHL_ASSIGN: token.SHL,
	token.SHR_ASSIGN: token.SHR, token.AND_NOT_ASSIGN: token.AND_NOT,
}

// OpAssign maps x op= y tokens to the binary operator.
func OpAssign(t token.Token) token.Token { return opAssign[t] }

func (c *checker) rangeStmt(s *ast.RangeStmt) {
	slot, label := c.slot, c.rangeLabel
	c.openScope()
	defer c.closeScope()
	x := c.expr(s.X, nil)
	if x.Type != nil && x.Type.Kind != Invalid && c.isValue(s.X, x) {
		if y := iterYield(x.Type); y != nil {
			c.slot, c.rangeLabel = slot, label
			c.rangeFunc(s, x, y) // docs/design/0034-iterators.md
			return
		}
	}
	var kt, vt *Type
	if x.Type.Kind != Invalid && c.isValue(s.X, x) {
		u := Under(x.Type)
		switch {
		case IsInteger(u):
			x = c.defaultType(s.X, x)
			kt = x.Type
			if s.Value != nil {
				c.errorf(s.Value.Pos(), diag.Type, "range over %s permits only one iteration variable", exprStr(s.X))
			}
		case IsString(u):
			c.defaultType(s.X, x)
			kt, vt = TInt, TInt32
		case u.Kind == Slice || u.Kind == Array || IsView(u) || IsMaybe(u):
			kt, vt = TInt, u.Elem
			if s.Value != nil && !IsCopy(u.Elem) {
				if id, ok := s.Value.(*ast.Ident); !ok || id.Name != "_" {
					c.errorf(s.Value.Pos(), diag.Move, "cannot copy element of non-copyable type %s out of %s; use `for i := range %s` and borrow &%s[i]", u.Elem, exprStr(s.X), exprStr(s.X), exprStr(s.X))
				}
			}
		case u.Kind == Map || u.Kind == MutRef && IsMap(u.Elem):
			mt, mutRange := u, false
			if u.Kind == MutRef {
				mt, mutRange = Under(u.Elem), true
			}
			kt, vt = mt.Key, mt.Elem
			if !IsCopy(kt) {
				kt = NewRef(kt)
			}
			if mutRange {
				vt = NewMutRef(vt)
			} else if !IsCopy(vt) {
				vt = NewRef(vt)
			}
		case IsChan(u) || (u.Kind == Ref || u.Kind == MutRef) && IsChan(u.Elem):
			ct := Under(u)
			if u.Kind == Ref || u.Kind == MutRef {
				ct = Under(u.Elem)
			}
			kt = ct.Elem
			if ct.Dir == ChanSend {
				c.errorf(s.X.Pos(), diag.Type, "invalid operation: cannot range over send-only channel %s (type %s)", exprStr(s.X), x.Type)
				kt = nil
			}
			if s.Value != nil {
				c.errorf(s.Value.Pos(), diag.Type, "range over %s permits only one iteration variable", exprStr(s.X))
			}
		case u.Kind == Ref || u.Kind == MutRef:
			c.errorf(s.X.Pos(), diag.Type, "cannot range over reference %s; dereference it: range *%s", exprStr(s.X), exprStr(s.X))
		default:
			c.errorf(s.X.Pos(), diag.Type, "cannot range over %s (type %s)", exprStr(s.X), x.Type)
		}
	}
	if kt == nil {
		kt, vt = TInvalid, TInvalid
	}
	if vt == nil {
		vt = TInvalid // a second variable where only one is permitted (reported)
	}
	switch s.Tok {
	case token.DEFINE:
		if s.Key != nil {
			if id, ok := s.Key.(*ast.Ident); ok {
				c.declareVar(id, kt)
			} else {
				c.errorf(s.Key.Pos(), diag.Syntax, "non-name on left side of :=")
			}
		}
		if s.Value != nil {
			if id, ok := s.Value.(*ast.Ident); ok {
				c.declareVar(id, vt)
			} else {
				c.errorf(s.Value.Pos(), diag.Syntax, "non-name on left side of :=")
			}
		}
	case token.ASSIGN:
		for i, l := range []ast.Expr{s.Key, s.Value} {
			if l == nil {
				continue
			}
			if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
				continue
			}
			t := kt
			if i == 1 {
				t = vt
			}
			lx := c.expr(l, nil)
			if !c.target(l, lx) {
				continue
			}
			if t.Kind != Invalid && !Identical(lx.Type, t) {
				c.errorf(l.Pos(), diag.Type, "cannot assign %s to %s in range", t, lx.Type)
			}
		}
	}
	c.loopDepth++
	c.stmt(s.Body)
	c.loopDepth--
}

// isTerminatingList implements Go's terminating statement rules.
func (c *checker) isTerminatingList(list []ast.Stmt) bool {
	// trailing empty statements (from "L:" at the end of a block) do not count
	for len(list) > 0 {
		if _, ok := list[len(list)-1].(*ast.EmptyStmt); !ok {
			break
		}
		list = list[:len(list)-1]
	}
	if len(list) == 0 {
		return false
	}
	return c.isTerminating(list[len(list)-1], "")
}

// isTerminating follows the Go specification's terminating statements;
// label is the label of s, if any (a "break label" inside s makes it
// non-terminating).
func (c *checker) isTerminating(s ast.Stmt, label string) bool {
	switch s := s.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return s.Tok == token.GOTO || s.Tok == token.FALLTHROUGH
	case *ast.LabeledStmt:
		return c.isTerminating(s.Stmt, s.Label.Name)
	case *ast.ExprStmt:
		if call, ok := unparen(s.X).(*ast.CallExpr); ok {
			if ci := c.info.Calls[call]; ci != nil && ci.Kind == CallBuiltin && ci.Name == "panic" {
				return true
			}
		}
	case *ast.BlockStmt:
		return c.isTerminatingList(s.List)
	case *ast.IfStmt:
		return s.Else != nil && c.isTerminating(s.Body, "") && c.isTerminating(s.Else, "")
	case *ast.ForStmt:
		return s.Cond == nil && !hasBreak(s.Body, label)
	case *ast.SelectStmt:
		for _, cl := range s.Body.List {
			cc := cl.(*ast.CommClause)
			if !c.isTerminatingList(cc.Body) || hasBreakList(cc.Body, label) {
				return false
			}
		}
		return true
	case *ast.TypeSwitchStmt, *ast.SwitchStmt:
		var body *ast.BlockStmt
		if ts, ok := s.(*ast.TypeSwitchStmt); ok {
			body = ts.Body
		} else {
			body = s.(*ast.SwitchStmt).Body
		}
		hasDefault := false
		for _, cl := range body.List {
			cc := cl.(*ast.CaseClause)
			if cc.List == nil {
				hasDefault = true
			}
			if !c.isTerminatingList(cc.Body) || hasBreakList(cc.Body, label) {
				return false
			}
		}
		return hasDefault
	}
	return false
}

func hasBreakList(list []ast.Stmt, label string) bool {
	return hasBreak(&ast.BlockStmt{List: list}, label)
}

// hasBreak reports whether s contains a break that targets the statement
// whose body s is: an unlabeled break not nested in another breakable
// statement, or "break label".
func hasBreak(s ast.Node, label string) bool {
	found := false
	var walk func(n ast.Node, nested bool)
	walk = func(n ast.Node, nested bool) {
		ast.Inspect(n, func(m ast.Node) bool {
			if found {
				return false
			}
			switch m := m.(type) {
			case *ast.BranchStmt:
				if m.Tok == token.BREAK && (m.Label == nil && !nested || m.Label != nil && label != "" && m.Label.Name == label) {
					found = true
				}
			case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				if m != n {
					walk(m, true)
					return false
				}
			case *ast.FuncLit:
				return false
			}
			return true
		})
	}
	walk(s, false)
	return found
}

// maybeValue returns the type of a variable initialized from a value of
// type t: reading a maybe field reborrows its elements as a view (0052
// decision 4b; there is no move out of a maybe field).
func maybeValue(t *Type) *Type {
	if IsMaybe(t) {
		return NewView(t.Elem)
	}
	return t
}

// maybeReslice checks s.f = s.f[lo:hi] on a maybe field: an in-place
// re-slice that keeps the field's state (owned or borrowed) and its
// allocation (0052 decision 4b).
func (c *checker) maybeReslice(s *ast.AssignStmt, lts []*Type) bool {
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 || lts[0] == nil || !IsMaybe(lts[0]) {
		return false
	}
	se, ok := unparen(s.Rhs[0]).(*ast.SliceExpr)
	if !ok || !c.samePath(s.Lhs[0], se.X) {
		return false
	}
	if se.Slice3 {
		c.errorf(se.Pos(), diag.Unsupported, "3-index slices are not supported: re-slice %s with %s[lo:hi]", exprStr(se.X), exprStr(se.X))
		return true
	}
	c.expr(se.X, nil)
	for _, ix := range []ast.Expr{se.Low, se.High} {
		if ix != nil {
			c.intIndex(ix)
		}
	}
	c.info.Types[se] = TV{Mode: Value, Type: lts[0]}
	c.info.MaybeReslices[s] = true
	return true
}

// resizable returns the slice expression of s[:hi] (or s[0:hi]) when t
// is an owned slice type whose elements own nothing, or nil (0066
// decision 1).
func (c *checker) resizable(e ast.Expr, t *Type) *ast.SliceExpr {
	se, ok := unparen(e).(*ast.SliceExpr)
	if !ok || se.Slice3 || t == nil {
		return nil
	}
	u := Under(t)
	if u.Kind != Slice || !OwnsNothing(u.Elem) {
		return nil
	}
	if se.Low != nil {
		if lit, ok := unparen(se.Low).(*ast.BasicLit); !ok || lit.Value != "0" {
			return nil
		}
	}
	return se
}

// checkResize types the bounds of a resize se of type t.
func (c *checker) checkResize(se *ast.SliceExpr, t *Type) {
	c.expr(se.X, nil)
	for _, ix := range []ast.Expr{se.Low, se.High} {
		if ix != nil {
			c.intIndex(ix)
		}
	}
	c.info.Types[se] = TV{Mode: Value, Type: t}
	c.info.Resizes[se] = true
}

// ownedResize checks s = s[:hi] on an owned slice of elements that own
// nothing: an in-place resize up to the capacity, zeroing new slots
// (0066 decision 1). Other element types keep the view rules.
func (c *checker) ownedResize(s *ast.AssignStmt, lts []*Type) bool {
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 || lts[0] == nil {
		return false
	}
	se := c.resizable(s.Rhs[0], lts[0])
	if se == nil || !c.samePath(s.Lhs[0], se.X) {
		return false
	}
	c.checkResize(se, lts[0])
	return true
}

// resizeReturn checks return s[:hi] with s an owned local slice variable
// of the result type and elements that own nothing: s is moved and
// resized (0066 decision 1).
func (c *checker) resizeReturn(e ast.Expr, res *Type) bool {
	se := c.resizable(e, res)
	if se == nil {
		return false
	}
	id, ok := unparen(se.X).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := c.scope.Lookup(id.Name).(*Var)
	if !ok || v.Global || !Identical(v.Type, res) {
		return false
	}
	c.checkResize(se, res)
	return true
}

// samePath reports whether x and y are the same path of variables,
// selectors and dereferences (no calls or indexing).
func (c *checker) samePath(x, y ast.Expr) bool {
	x, y = unparen(x), unparen(y)
	switch x := x.(type) {
	case *ast.Ident:
		yi, ok := y.(*ast.Ident)
		// y is not checked yet: resolve it in the current scope
		return ok && c.info.Uses[x] != nil && c.info.Uses[x] == c.scope.Lookup(yi.Name)
	case *ast.SelectorExpr:
		ys, ok := y.(*ast.SelectorExpr)
		return ok && x.Sel.Name == ys.Sel.Name && c.samePath(x.X, ys.X)
	case *ast.StarExpr:
		ys, ok := y.(*ast.StarExpr)
		return ok && c.samePath(x.X, ys.X)
	}
	return false
}
