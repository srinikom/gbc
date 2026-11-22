package types

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strings"

	"gbc/internal/diag"
)

// Range over functions (docs/design/0034-iterators.md decisions 3-5).
//
//	L: for k, v := range seq { BODY }
//
// is rewritten, as Go's compiler does, to a call of seq with the body as a
// borrowing closure, followed by the exits the body asked for:
//
//	{
//		var st int  // 0 ready, 2 the body returned false, 3 the loop exited
//		var next int // the pending exit: -1 return, -2 bare return, k > 0 a branch
//		var r0 R0    // results of a return in the body
//		seq(func(k K, v V) bool {
//			if st != 0 { panic(...) }   // the iteration protocol (decision 4)
//			BODY'
//			return true
//		})
//		st = 3
//		if next == -1 { return r0 }
//		if next == 1 { break Outer }
//	}
//
// In BODY', continue (of this loop) is return true, break is st = 2;
// return false, and return / labeled branches / goto leaving the body
// record the exit in next and return false. Nested range-over-func loops
// are rewritten when their (already rewritten) outer body is checked, so
// an exit of the outer loop seen from an inner body is a return there.
//
// defer in the body (decision 5) attaches to the enclosing function: the
// defer statement appends its argument values to slices declared at the
// function's top level (Info.FuncPrologue) and its tag to a tag list; a
// deferred literal registered where the loop starts replays the recorded
// calls in reverse order at function exit. The deferred function (and a
// method's receiver) is evaluated when it runs, so it may not use
// variables of the loop body.

// rangeFunc rewrites the range statement s over the iterator x (whose
// yield function type is y) and checks the result.
func (c *checker) rangeFunc(s *ast.RangeStmt, x TV, y *Type) {
	slot := c.slot
	if slot == nil || *slot != ast.Stmt(s) {
		c.unsupported(s.Pos(), "range over a function in this position")
		return
	}
	n := len(y.Params)
	switch {
	case s.Value != nil && n < 2:
		c.errorf(s.Value.Pos(), diag.Type, "range over %s permits only one iteration variable", exprStr(s.X))
		return
	case s.Key != nil && n == 0:
		c.errorf(s.Key.Pos(), diag.Type, "range over %s permits no iteration variables", exprStr(s.X))
		return
	}
	c.rfCount++
	rf := &rangeFn{c: c, id: c.rfCount, pos: s.Pos(), label: c.rangeLabel, exits: map[string]int{}}
	if c.rfCtx == nil {
		// the outermost range-over-func loop of the function owns the
		// deferred calls of its body (nested loops' included)
		rf.defs = &rfDefers{fn: c.fn, scope: c.fnScope}
	}
	rf.declared = declaredNames(s)
	rf.rewrite(s.Body)

	// the closure's parameters and the iteration variables
	var params []string
	var prologue []string
	vars := []ast.Expr{s.Key, s.Value}
	for i, pt := range y.Params {
		tn := rf.typeName(pt)
		name := "_"
		if v := vars[i]; v != nil {
			if id, ok := v.(*ast.Ident); ok && s.Tok == token.DEFINE {
				name = id.Name
			} else if s.Tok == token.ASSIGN {
				name = fmt.Sprintf("%sk%d", rf.prefix(), i)
				prologue = append(prologue, fmt.Sprintf("VAR%d_ = %s", i, name))
			} else {
				c.errorf(v.Pos(), diag.Syntax, "non-name on left side of :=")
				return
			}
		}
		params = append(params, name+" "+tn)
	}
	var b strings.Builder
	p := rf.prefix()
	fmt.Fprintf(&b, "func() {\n{\nvar %sst int\n", p)
	if len(rf.exits) > 0 || rf.ret != 0 || len(rf.rets) > 0 {
		fmt.Fprintf(&b, "var %snext int\n", p)
	}
	for i, t := range c.fn.Results {
		if rf.temps[i] {
			fmt.Fprintf(&b, "var %sr%d %s\n", p, i, rf.typeName(t))
		}
	}
	fmt.Fprintf(&b, "DEFERS_()\n")
	fmt.Fprintf(&b, "SEQ_(func(%s) bool {\n", strings.Join(params, ", "))
	fmt.Fprintf(&b, "if %sst != 0 {\nif %sst == 2 {\npanic(\"runtime error: range function continued iteration after function for loop body returned false\")\n}\npanic(\"runtime error: range function continued iteration after whole loop exit\")\n}\n", p, p)
	for _, l := range prologue {
		b.WriteString(l + "\n")
	}
	b.WriteString("BODY_()\nreturn true\n})\n")
	fmt.Fprintf(&b, "%sst = 3\n", p)
	for j, r := range rf.rets {
		var rs []string
		for i, e := range r.outer {
			if e != nil {
				rs = append(rs, fmt.Sprintf("%sRET%d_%d", p, j, i))
			} else {
				rs = append(rs, fmt.Sprintf("%sr%d", p, i))
			}
		}
		fmt.Fprintf(&b, "if %snext == %d {\nreturn %s\n}\n", p, r.code, strings.Join(rs, ", "))
	}
	if rf.ret&2 != 0 {
		fmt.Fprintf(&b, "if %snext == -2 {\nreturn\n}\n", p)
	}
	for _, e := range rf.exitOrder {
		fmt.Fprintf(&b, "if %snext == %d {\n%s\n}\n", p, rf.exits[e], e)
	}
	b.WriteString("}\n}")
	fl := rf.parse(b.String())
	blk := fl.Body.List[0].(*ast.BlockStmt)
	// results read after the loop: the enclosing function's variables
	for _, st := range blk.List {
		ifs, ok := st.(*ast.IfStmt)
		if !ok {
			continue
		}
		rs, ok := ifs.Body.List[0].(*ast.ReturnStmt)
		if !ok {
			continue
		}
		for i, e := range rs.Results {
			var j, k int
			if id, ok := e.(*ast.Ident); ok {
				if _, err := fmt.Sscanf(strings.TrimPrefix(id.Name, p), "RET%d_%d", &j, &k); err == nil {
					rs.Results[i] = rf.rets[j].outer[k]
				}
			}
		}
	}
	var deferSlot *ast.Stmt
	var call *ast.ExprStmt
	for i, st := range blk.List {
		es, ok := st.(*ast.ExprStmt)
		if !ok {
			continue
		}
		ce, ok := es.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		if id, ok := ce.Fun.(*ast.Ident); ok && id.Name == "DEFERS_" {
			deferSlot = &blk.List[i]
			continue
		}
		if id, ok := ce.Fun.(*ast.Ident); ok && id.Name == "SEQ_" {
			ce.Fun = s.X
			call = es
			lit := ce.Args[0].(*ast.FuncLit)
			if c.rfBodies == nil {
				c.rfBodies = map[*ast.FuncLit]bool{}
			}
			c.rfBodies[lit] = true
			for j, ps := range lit.Type.Params.List {
				if ps.Names[0].Name != "_" && s.Tok == token.DEFINE {
					ps.Names[0] = vars[j].(*ast.Ident)
				}
			}
			for j, st := range lit.Body.List {
				if es, ok := st.(*ast.ExprStmt); ok {
					if ce, ok := es.X.(*ast.CallExpr); ok {
						if id, ok := ce.Fun.(*ast.Ident); ok && id.Name == "BODY_" {
							lit.Body.List[j] = s.Body
						}
					}
				}
				if as, ok := st.(*ast.AssignStmt); ok {
					if id, ok := as.Lhs[0].(*ast.Ident); ok && strings.HasPrefix(id.Name, "VAR") {
						var k int
						fmt.Sscanf(id.Name, "VAR%d_", &k)
						as.Lhs[0] = vars[k]
					}
				}
			}
		}
	}
	*deferSlot = &ast.EmptyStmt{Semicolon: s.Pos(), Implicit: true}
	*slot = blk

	// check the replacement: the deferred calls' wrapper is built once
	// the body (and the argument types of its defer statements) is checked
	c.openScope()
	saveCtx := c.rfCtx
	if rf.defs != nil {
		c.rfCtx = rf.defs
	}
	for _, st := range blk.List {
		if st == ast.Stmt(call) || st == *deferSlot {
			continue
		}
		if as, ok := st.(*ast.AssignStmt); ok && as.Tok == token.ASSIGN {
			break // st = 3 and the exits: after the call
		}
		c.stmt(st)
	}
	c.stmt(call)
	c.rfCtx = saveCtx
	if rf.defs != nil && len(rf.defs.list) > 0 {
		w := rf.defs.wrapper(rf)
		if w != nil {
			*deferSlot = w
			c.stmt(w)
		}
	}
	after := false
	for _, st := range blk.List {
		if as, ok := st.(*ast.AssignStmt); ok && as.Tok == token.ASSIGN && st != ast.Stmt(call) {
			after = true
		}
		if after {
			c.stmt(st)
		}
	}
	c.closeScope()
}

// rfReturn is a return statement with results in a loop body.
type rfReturn struct {
	code  int
	outer []ast.Expr // per result: the variable read after the loop, or nil (a temporary)
}

type rangeFn struct {
	c         *checker
	id        int
	pos       token.Pos
	label     string          // the loop's own label
	declared  map[string]bool // names declared in the body (and the iteration variables)
	exits     map[string]int  // "break L" -> next value
	exitOrder []string
	ret       int // 2: bare return
	rets      []*rfReturn
	temps     map[int]bool // results kept in temporaries
	defs      *rfDefers
	types     []*Type
}

func (rf *rangeFn) prefix() string { return fmt.Sprintf("__gbc_rf%d", rf.id) }

// typeName returns the name of a synthetic type identifier standing for t.
func (rf *rangeFn) typeName(t *Type) string {
	rf.types = append(rf.types, t)
	return fmt.Sprintf("%sT%d", rf.prefix(), len(rf.types)-1)
}

// parse parses a function literal of generated code at the loop's
// position and resolves its synthetic type names.
func (rf *rangeFn) parse(src string) *ast.FuncLit {
	x, err := parser.ParseExpr(src)
	if err != nil {
		panic(fmt.Sprintf("range-over-func template: %v\n%s", err, src))
	}
	setPos(reflect.ValueOf(x), rf.pos)
	rf.c.resolveSynth(x, rf.prefix(), rf.types)
	return x.(*ast.FuncLit)
}

// resolveSynth records the synthetic type identifiers (prefix + "T" + i)
// of a generated tree.
func (c *checker) resolveSynth(x ast.Node, prefix string, ts []*Type) {
	ast.Inspect(x, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && strings.HasPrefix(id.Name, prefix+"T") {
			var i int
			if _, err := fmt.Sscanf(id.Name[len(prefix)+1:], "%d", &i); err == nil && i < len(ts) {
				if c.synthTypes == nil {
					c.synthTypes = map[*ast.Ident]*Type{}
				}
				c.synthTypes[id] = ts[i]
			}
		}
		return true
	})
}

// stmts parses generated statements at pos.
func (rf *rangeFn) stmts(pos token.Pos, src string) *ast.BlockStmt {
	x, err := parser.ParseExpr("func() {\n" + src + "\n}")
	if err != nil {
		panic(fmt.Sprintf("range-over-func template: %v\n%s", err, src))
	}
	setPos(reflect.ValueOf(x), pos)
	return &ast.BlockStmt{Lbrace: pos, List: x.(*ast.FuncLit).Body.List, Rbrace: pos}
}

// rewrite replaces the exits and defer statements of the loop body.
func (rf *rangeFn) rewrite(body *ast.BlockStmt) {
	inner := map[string]bool{} // labels declared in the body
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.LabeledStmt:
			inner[n.Label.Name] = true
		}
		return true
	})
	rf.list(body.List, 0, 0, inner)
}

func (rf *rangeFn) list(list []ast.Stmt, loops, breaks int, inner map[string]bool) {
	for i := range list {
		rf.stmt(&list[i], loops, breaks, inner)
	}
}

func (rf *rangeFn) stmt(slot *ast.Stmt, loops, breaks int, inner map[string]bool) {
	p := rf.prefix()
	switch s := (*slot).(type) {
	case *ast.BlockStmt:
		rf.list(s.List, loops, breaks, inner)
	case *ast.LabeledStmt:
		rf.stmt(&s.Stmt, loops, breaks, inner)
	case *ast.IfStmt:
		rf.list(s.Body.List, loops, breaks, inner)
		if s.Else != nil {
			rf.stmt(&s.Else, loops, breaks, inner)
		}
	case *ast.ForStmt:
		rf.list(s.Body.List, loops+1, breaks+1, inner)
	case *ast.RangeStmt:
		rf.list(s.Body.List, loops+1, breaks+1, inner)
	case *ast.SwitchStmt:
		for _, cc := range s.Body.List {
			rf.list(cc.(*ast.CaseClause).Body, loops, breaks+1, inner)
		}
	case *ast.TypeSwitchStmt:
		for _, cc := range s.Body.List {
			rf.list(cc.(*ast.CaseClause).Body, loops, breaks+1, inner)
		}
	case *ast.SelectStmt:
		for _, cc := range s.Body.List {
			rf.list(cc.(*ast.CommClause).Body, loops, breaks+1, inner)
		}
	case *ast.ReturnStmt:
		code := -2
		var src string
		var rhs []ast.Expr
		if len(s.Results) > 0 {
			// A result that is a variable of the enclosing function (or a
			// constant name) is read after the loop exits, when nothing
			// else can change it, so it may be moved out; the others are
			// evaluated in the body into temporaries.
			fres := rf.c.fn.Results
			r := &rfReturn{code: -3 - len(rf.rets), outer: make([]ast.Expr, len(fres))}
			for i := range fres {
				if len(s.Results) == len(fres) {
					if id, ok := s.Results[i].(*ast.Ident); ok && !rf.declared[id.Name] {
						r.outer[i] = id
						continue
					}
				}
				if !Zeroable(fres[i]) {
					rf.c.errorf(s.Pos(), diag.Unsupported, "return of a %s computed in the body of a range-over-func loop is not supported (the result is kept until the loop exits and needs a zero value; return a variable declared outside the loop)", fres[i])
					*slot = rf.stmts(s.Pos(), "return false")
					return
				}
			}
			rf.rets = append(rf.rets, r)
			code = r.code
			var lhs []string
			for i := range fres {
				if r.outer[i] != nil {
					continue
				}
				if rf.temps == nil {
					rf.temps = map[int]bool{}
				}
				rf.temps[i] = true
				lhs = append(lhs, fmt.Sprintf("%sr%d", p, i))
				if len(s.Results) == len(fres) {
					rhs = append(rhs, s.Results[i])
				}
			}
			if len(s.Results) != len(fres) {
				rhs = s.Results // a multi-value call
			}
			if len(lhs) > 0 {
				src = strings.Join(lhs, ", ") + " = RESULTS_\n"
			}
		} else {
			rf.ret |= 2
		}
		src += fmt.Sprintf("%snext = %d\n%sst = 2\nreturn false", p, code, p)
		blk := rf.stmts(s.Pos(), src)
		if len(rhs) > 0 {
			as := blk.List[0].(*ast.AssignStmt)
			as.Rhs = rhs
			as.TokPos = s.Pos()
		}
		*slot = blk
	case *ast.BranchStmt:
		own := s.Label == nil || s.Label.Name == rf.label
		switch {
		case s.Tok == token.CONTINUE && (s.Label == nil && loops == 0 || s.Label != nil && s.Label.Name == rf.label):
			*slot = rf.stmts(s.Pos(), "return true")
		case s.Tok == token.BREAK && (s.Label == nil && breaks == 0 || s.Label != nil && s.Label.Name == rf.label):
			*slot = rf.stmts(s.Pos(), fmt.Sprintf("%sst = 2\nreturn false", p))
		case s.Label != nil && !own && !inner[s.Label.Name] && s.Tok != token.FALLTHROUGH:
			e := s.Tok.String() + " " + s.Label.Name
			k, ok := rf.exits[e]
			if !ok {
				k = len(rf.exits) + 1
				rf.exits[e] = k
				rf.exitOrder = append(rf.exitOrder, e)
			}
			*slot = rf.stmts(s.Pos(), fmt.Sprintf("%snext = %d\n%sst = 2\nreturn false", p, k, p))
		}
	case *ast.DeferStmt:
		rf.deferStmt(slot, s)
	}
}

// declaredNames returns the names declared in the body of s and its
// iteration variables (a conservative set: names of nested scopes too).
func declaredNames(s *ast.RangeStmt) map[string]bool {
	out := map[string]bool{}
	add := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok {
			out[id.Name] = true
		}
	}
	if s.Tok == token.DEFINE {
		add(s.Key)
		add(s.Value)
	}
	ast.Inspect(s.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				for _, l := range n.Lhs {
					add(l)
				}
			}
		case *ast.ValueSpec:
			for _, id := range n.Names {
				add(id)
			}
		case *ast.TypeSpec:
			add(n.Name)
		case *ast.RangeStmt:
			if n.Tok == token.DEFINE {
				add(n.Key)
				add(n.Value)
			}
		case *ast.Field:
			for _, id := range n.Names {
				add(id)
			}
		}
		return true
	})
	return out
}

// ---- defer in the body ----

// rfDefers collects the defer statements of a function's outermost
// range-over-func loop body.
type rfDefers struct {
	fn    *Func
	scope *Scope // the function's top scope
	list  []*rfDefer
	tags  string // the tag list's name, once declared
}

type rfDefer struct {
	k     int
	call  *ast.CallExpr
	slots []string // per argument: the slice holding its values, or "" (a constant)
	cur   string   // the replay cursor
}

func (rf *rangeFn) deferStmt(slot *ast.Stmt, s *ast.DeferStmt) {
	c := rf.c
	defs := rf.defs
	if defs == nil {
		defs = c.rfCtx
	}
	if defs == nil {
		return
	}
	// the deferred function runs at exit: it may not use the body's
	// variables
	bad := ""
	check := func(e ast.Expr) {
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && rf.declared[id.Name] && bad == "" {
				bad = id.Name
			}
			return true
		})
	}
	switch f := unparen(s.Call.Fun).(type) {
	case *ast.FuncLit:
		check(f)
	case *ast.SelectorExpr:
		check(f.X)
	default:
		check(f)
	}
	if bad != "" {
		c.errorf(s.Pos(), diag.Unsupported, "defer in the body of a range-over-func loop: the deferred function runs at function exit and cannot use %s, a variable of the loop body (pass it as an argument)", bad)
		*slot = &ast.EmptyStmt{Semicolon: s.Pos(), Implicit: true}
		return
	}
	if s.Call.Ellipsis.IsValid() {
		c.errorf(s.Pos(), diag.Unsupported, "defer in the body of a range-over-func loop: a call with a ... argument is not supported")
		*slot = &ast.EmptyStmt{Semicolon: s.Pos(), Implicit: true}
		return
	}
	d := &rfDefer{k: len(defs.list) + 1, call: s.Call}
	defs.list = append(defs.list, d)
	mark := &ast.BlockStmt{Lbrace: s.Pos(), Rbrace: s.End()}
	if c.rfMarks == nil {
		c.rfMarks = map[*ast.BlockStmt]*rfMark{}
	}
	c.rfMarks[mark] = &rfMark{d: d, defs: defs, pos: s.Pos()}
	*slot = mark
}

type rfMark struct {
	d    *rfDefer
	defs *rfDefers
	pos  token.Pos
}

// rangeDefer checks a defer statement of a range-over-func loop body
// (replaced by mark): it records the argument values and the tag.
func (c *checker) rangeDefer(mark *ast.BlockStmt, m *rfMark) {
	d, defs := m.d, m.defs
	var src strings.Builder
	var ts []*Type
	prefix := fmt.Sprintf("__gbc_rfd%d_", d.k)
	// the slices and the tag list: declared in the function's top scope
	declare := func(name, typ string) {
		x, err := parser.ParseExpr("func() {\nvar " + name + " " + typ + "\n}")
		if err != nil {
			panic(err)
		}
		setPos(reflect.ValueOf(x), m.pos)
		c.resolveSynth(x, prefix, ts)
		st := x.(*ast.FuncLit).Body.List[0]
		save, saveFn := c.scope, c.fn
		c.scope, c.fn = defs.scope, defs.fn
		c.stmt(st)
		c.scope, c.fn = save, saveFn
		if c.info.FuncPrologue == nil {
			c.info.FuncPrologue = map[*Func][]ast.Stmt{}
		}
		c.info.FuncPrologue[defs.fn] = append(c.info.FuncPrologue[defs.fn], st)
	}
	if defs.tags == "" {
		defs.tags = fmt.Sprintf("__gbc_rfdtags%d", c.rfCount)
		declare(defs.tags, "[]int")
	}
	var args []ast.Expr
	fmtCall := false
	if sel, ok := unparen(d.call.Fun).(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok {
			if pk, ok := c.scope.Lookup(id.Name).(*PkgName); ok && pk.Path == "fmt" {
				fmtCall = true
			}
		}
	}
	for i, a := range d.call.Args {
		x := c.expr(a, nil)
		if x.Type == nil || x.Type.Kind == Invalid {
			return
		}
		if x.Mode == Constant {
			d.slots = append(d.slots, "")
			continue
		}
		t := x.Type
		if IsUntyped(t) {
			t = c.defaultType(a, x).Type
		}
		if fmtCall && !IsCopy(t) {
			// fmt borrows its operands: record a copy, leaving the
			// variable to the body
			if !Cloneable(t) {
				c.errorf(a.Pos(), diag.Unsupported, "defer in the body of a range-over-func loop: operand %s of type %s cannot be copied for the deferred call", exprStr(a), t)
				return
			}
			cl := &ast.CallExpr{Fun: &ast.Ident{NamePos: a.Pos(), Name: "clone"}, Lparen: a.Pos(), Args: []ast.Expr{a}, Rparen: a.End()}
			a = cl
		}
		if containsRef(t) || !Zeroable(t) {
			c.errorf(a.Pos(), diag.Unsupported, "defer in the body of a range-over-func loop: argument %s of type %s is not supported (the value is kept until function exit and needs an owned type with a zero value)", exprStr(a), t)
			return
		}
		ts = append(ts, t)
		name := fmt.Sprintf("%sa%d_%d", prefix, c.rfCount, i)
		declare(name, fmt.Sprintf("[]%sT%d", prefix, len(ts)-1))
		d.slots = append(d.slots, name)
		fmt.Fprintf(&src, "%s = append(%s, ARG%d_)\n", name, name, i)
		args = append(args, a)
	}
	fmt.Fprintf(&src, "%s = append(%s, %d)\n", defs.tags, defs.tags, d.k)
	x, err := parser.ParseExpr("func() {\n" + src.String() + "}")
	if err != nil {
		panic(err)
	}
	setPos(reflect.ValueOf(x), m.pos)
	body := x.(*ast.FuncLit).Body.List
	j := 0
	for _, st := range body {
		as := st.(*ast.AssignStmt)
		ce := as.Rhs[0].(*ast.CallExpr)
		if id, ok := ce.Args[1].(*ast.Ident); ok && strings.HasPrefix(id.Name, "ARG") {
			ce.Args[1] = args[j]
			j++
		}
	}
	mark.List = body
	c.openScope()
	c.blockStmts(mark.List)
	c.closeScope()
}

// wrapper returns the deferred literal replaying the recorded calls.
func (defs *rfDefers) wrapper(rf *rangeFn) ast.Stmt {
	c := rf.c
	if defs.tags == "" {
		return nil // every defer statement was rejected
	}
	var b strings.Builder
	b.WriteString("func() {\ndefer func() {\n")
	for _, d := range defs.list {
		for _, sl := range d.slots {
			if sl != "" {
				d.cur = fmt.Sprintf("__gbc_rfdc%d_%d", c.rfCount, d.k)
				fmt.Fprintf(&b, "%s := len(%s)\n", d.cur, sl)
				break
			}
		}
	}
	fmt.Fprintf(&b, "for __gbc_rfdi := len(%s) - 1; __gbc_rfdi >= 0; __gbc_rfdi-- {\nswitch %s[__gbc_rfdi] {\n", defs.tags, defs.tags)
	for _, d := range defs.list {
		fmt.Fprintf(&b, "case %d:\n", d.k)
		if d.cur != "" {
			fmt.Fprintf(&b, "%s--\n", d.cur)
		}
		b.WriteString("CALL_()\n")
	}
	b.WriteString("}\n}\n")
	fmt.Fprintf(&b, "%s = nil\n", defs.tags)
	for _, d := range defs.list {
		for _, sl := range d.slots {
			if sl != "" {
				fmt.Fprintf(&b, "%s = nil\n", sl)
			}
		}
	}
	b.WriteString("}()\n}")
	x, err := parser.ParseExpr(b.String())
	if err != nil {
		panic(fmt.Sprintf("range-over-func defer template: %v\n%s", err, b.String()))
	}
	setPos(reflect.ValueOf(x), rf.pos)
	ds := x.(*ast.FuncLit).Body.List[0].(*ast.DeferStmt)
	lit := ds.Call.Fun.(*ast.FuncLit)
	var sw *ast.SwitchStmt
	for _, st := range lit.Body.List {
		if fs, ok := st.(*ast.ForStmt); ok {
			sw = fs.Body.List[0].(*ast.SwitchStmt)
		}
	}
	for i, cl := range sw.Body.List {
		cc := cl.(*ast.CaseClause)
		d := defs.list[i]
		call := d.call
		var args []ast.Expr
		for j, a := range call.Args {
			if j < len(d.slots) && d.slots[j] != "" {
				ix, _ := parser.ParseExpr(fmt.Sprintf("take(%s[%s])", d.slots[j], d.cur))
				setPos(reflect.ValueOf(ix), a.Pos())
				args = append(args, ix)
			} else {
				args = append(args, a)
			}
		}
		call.Args = args
		cc.Body[len(cc.Body)-1] = &ast.ExprStmt{X: call}
	}
	return ds
}
