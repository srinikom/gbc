package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// Index maps (docs/design/0072-translator-corpus-gaps-4.md decision 13
// (A), dirhash's HashZip). A local map[K]*T whose values are only the
// elements of one slice S ([]*T) stored while ranging over it, and read
// only as `f := m[k]` directly followed by `if f == nil { ... }` that
// leaves the function, keeps borrowed pointers into S, which GBC's maps
// cannot hold. It is rewritten, in the Go source before anything else is
// planned (as offsetfields.go), into a map of indexes into S:
//
//	m := make(map[K]*T)            ->  m := make(map[K]int)
//	for _, v := range S {          ->  for _gbcix1, v := range S {
//		m[k] = v                   ->  	m[k] = _gbcix1 + 1
//	f := m[k]                      ->  _gbcix2 := m[k]
//	if f == nil { ... }            ->  if _gbcix2 == 0 || S[_gbcix2-1] == nil { ... }; f := S[_gbcix2-1]
//
// The map stores index+1 (0, a missing key, is Go's nil); a nil element
// of S takes the nil branch as in Go, and a later store of the same key
// wins as in Go. The rewrite applies only while S cannot change: S is a
// path of fields from a local variable or parameter r of the function,
// and r is used, outside deferred calls, only to read (no assignment of
// r, of a field or an element on its path, no &, no method call, no call
// argument), so an index read later names the element Go's map holds.
// What is left is ordinary Go: the rest of the translator and GBC's
// checkers see a map of ints and an index into S, whose borrow is the
// checker's. Any other shape keeps the map, and its diagnostics.

const indexMapPrefix = "_gbcix"

// indexMap is a candidate map variable.
type indexMap struct {
	v      *types.Var
	valTy  ast.Expr // the *T of the map type, rewritten to int
	stores []*ast.AssignStmt
	ranges map[*ast.RangeStmt]bool
	reads  []*ast.AssignStmt
	s      ast.Expr // the S of the first store's range
	file   int
	bad    bool
}

// planIndexMaps adds the rewrites to uses.
func (t *translator) planIndexMaps(uses map[int][]offsetUse) {
	if t.opts.StdPath != "" {
		return
	}
	for id := range t.info.Defs {
		if strings.HasPrefix(id.Name, indexMapPrefix) {
			return // the program's own names: leave it alone
		}
	}
	parent := map[ast.Node]ast.Node{}
	for _, f := range t.files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if len(stack) > 0 {
				parent[n] = stack[len(stack)-1]
			}
			stack = append(stack, n)
			return true
		})
	}
	// candidates: m := make(map[K]*T) or m := map[K]*T{} in a function
	cands := map[*types.Var]*indexMap{}
	var order []*indexMap
	for fi, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
				return true
			}
			id, ok := as.Lhs[0].(*ast.Ident)
			if !ok {
				return true
			}
			v, _ := t.info.Defs[id].(*types.Var)
			if v == nil || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
				return true
			}
			mt := indexMapType(t, as.Rhs[0])
			if mt == nil {
				return true
			}
			pt, ok := t.info.TypeOf(mt.Value).(*types.Pointer)
			if !ok || isIfaceType(pt.Elem()) {
				return true
			}
			c := &indexMap{v: v, valTy: mt.Value, ranges: map[*ast.RangeStmt]bool{}, file: fi}
			cands[v] = c
			order = append(order, c)
			return true
		})
	}
	if len(order) == 0 {
		return
	}
	// classify the uses of each candidate
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			v, _ := t.info.Uses[id].(*types.Var)
			c := cands[v]
			if c == nil {
				return true
			}
			ix, ok := parent[id].(*ast.IndexExpr)
			if !ok || ix.X != ast.Expr(id) {
				c.bad = true
				return true
			}
			as, ok := parent[ix].(*ast.AssignStmt)
			if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
				c.bad = true
				return true
			}
			switch {
			case as.Tok == token.ASSIGN && as.Lhs[0] == ast.Expr(ix):
				rs := t.indexMapStore(as, parent)
				if rs == nil || !types.Identical(t.info.TypeOf(rs.X).Underlying().(*types.Slice).Elem(), t.info.TypeOf(c.valTy)) {
					c.bad = true
					return true
				}
				if c.s == nil {
					c.s = rs.X
				} else if t.exprText(c.s) != t.exprText(rs.X) {
					c.bad = true
				}
				c.stores = append(c.stores, as)
				c.ranges[rs] = true
			case as.Tok == token.DEFINE && as.Rhs[0] == ast.Expr(ix):
				if !t.indexMapRead(as, parent) {
					c.bad = true
					return true
				}
				c.reads = append(c.reads, as)
			default:
				c.bad = true
			}
			return true
		})
	}
	next := 1
	fresh := func() string {
		name := indexMapPrefix + strconv.Itoa(next)
		next++
		return name
	}
	for _, c := range order {
		if c.bad || len(c.stores) == 0 || len(c.reads) == 0 || !t.indexMapStable(c, parent) {
			continue
		}
		fi := c.file
		uses[fi] = append(uses[fi], offsetUse{node: c.valTy, gen: func(r *offsetRender) string { return "int" }})
		keys := map[*ast.RangeStmt]string{}
		for rs := range c.ranges {
			if k, ok := rs.Key.(*ast.Ident); ok && k.Name != "_" {
				keys[rs] = k.Name
				continue
			}
			name := fresh()
			keys[rs] = name
			uses[fi] = append(uses[fi], offsetUse{node: rs.Key, gen: func(r *offsetRender) string { return name }})
		}
		for _, as := range c.stores {
			rs := t.indexMapStore(as, parent)
			key := keys[rs]
			uses[fi] = append(uses[fi], offsetUse{node: as.Rhs[0], gen: func(r *offsetRender) string { return key + " + 1" }})
		}
		s := c.s
		for _, as := range c.reads {
			name := fresh()
			fv := as.Lhs[0].(*ast.Ident)
			ifs := indexMapNext(as, parent).(*ast.IfStmt)
			cond := ifs.Cond.(*ast.BinaryExpr)
			uses[fi] = append(uses[fi], offsetUse{node: fv, gen: func(r *offsetRender) string { return name }})
			uses[fi] = append(uses[fi], offsetUse{node: cond, gen: func(r *offsetRender) string {
				return name + " == 0 || " + r.node(s) + "[" + name + "-1] == nil"
			}})
			uses[fi] = append(uses[fi], offsetUse{node: ifs, gen: func(r *offsetRender) string {
				// the if statement without its use (its closing brace
				// is outside the range), with the condition's
				return r.text(ifs.Pos(), ifs.End()-1) + "}; " + fv.Name + " := " + r.node(s) + "[" + name + "-1]"
			}})
		}
	}
}

// indexMapType is the map type of make(map[K]V) or map[K]V{}.
func indexMapType(t *translator, e ast.Expr) *ast.MapType {
	switch x := unparen(e).(type) {
	case *ast.CallExpr:
		if id, ok := unparen(x.Fun).(*ast.Ident); ok && len(x.Args) >= 1 && len(x.Args) <= 2 {
			if b, ok := t.info.Uses[id].(*types.Builtin); ok && b.Name() == "make" {
				mt, _ := x.Args[0].(*ast.MapType)
				return mt
			}
		}
	case *ast.CompositeLit:
		if len(x.Elts) == 0 {
			mt, _ := x.Type.(*ast.MapType)
			return mt
		}
	}
	return nil
}

// indexMapStore is the range statement of store `m[k] = v`: v is the
// value variable of a range over a slice whose body holds the store
// (not inside a function literal); nil otherwise.
func (t *translator) indexMapStore(as *ast.AssignStmt, parent map[ast.Node]ast.Node) *ast.RangeStmt {
	val, ok := unparen(as.Rhs[0]).(*ast.Ident)
	if !ok {
		return nil
	}
	vv, _ := t.info.Uses[val].(*types.Var)
	if vv == nil {
		return nil
	}
	for n := parent[as]; n != nil; n = parent[n] {
		switch x := n.(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return nil
		case *ast.RangeStmt:
			id, ok := x.Value.(*ast.Ident)
			if !ok || x.Tok != token.DEFINE || t.info.Defs[id] != types.Object(vv) {
				continue
			}
			if _, ok := t.info.TypeOf(x.X).Underlying().(*types.Slice); !ok {
				return nil
			}
			if k, ok := x.Key.(*ast.Ident); ok && k.Name != "_" {
				kv, _ := t.info.Defs[k].(*types.Var)
				if kv == nil || t.indexMapWritten(kv, x.Body, parent) {
					return nil
				}
			}
			if t.indexMapWritten(vv, x.Body, parent) {
				return nil
			}
			return x
		}
	}
	return nil
}

// indexMapWritten reports whether v is assigned, incremented or addressed
// in body.
func (t *translator) indexMapWritten(v *types.Var, body ast.Node, parent map[ast.Node]ast.Node) bool {
	bad := false
	ast.Inspect(body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || t.info.Uses[id] != types.Object(v) {
			return true
		}
		switch p := parent[id].(type) {
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if l == ast.Expr(id) {
					bad = true
				}
			}
		case *ast.IncDecStmt:
			bad = true
		case *ast.UnaryExpr:
			bad = bad || p.Op == token.AND
		}
		return true
	})
	return bad
}

// indexMapNext is the statement after s in its block, or nil.
func indexMapNext(s ast.Stmt, parent map[ast.Node]ast.Node) ast.Stmt {
	b, ok := parent[s].(*ast.BlockStmt)
	if !ok {
		return nil
	}
	for i, x := range b.List {
		if x == s && i+1 < len(b.List) {
			return b.List[i+1]
		}
	}
	return nil
}

// indexMapRead reports whether `f := m[k]` is directly followed by
// `if f == nil { ... }` (no init, no else) whose body ends in a return
// or a panic, with no other use of f in the if statement and no write of
// f anywhere.
func (t *translator) indexMapRead(as *ast.AssignStmt, parent map[ast.Node]ast.Node) bool {
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok || id.Name == "_" {
		return false
	}
	fv, _ := t.info.Defs[id].(*types.Var)
	if fv == nil {
		return false
	}
	ifs, ok := indexMapNext(as, parent).(*ast.IfStmt)
	if !ok || ifs.Init != nil || ifs.Else != nil || len(ifs.Body.List) == 0 {
		return false
	}
	cond, ok := ifs.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.EQL {
		return false
	}
	x, ok := cond.X.(*ast.Ident)
	if !ok || t.info.Uses[x] != types.Object(fv) || !isNilExpr(t, cond.Y) {
		return false
	}
	switch last := ifs.Body.List[len(ifs.Body.List)-1].(type) {
	case *ast.ReturnStmt:
	case *ast.ExprStmt:
		call, ok := last.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		fn, ok := unparen(call.Fun).(*ast.Ident)
		if !ok {
			return false
		}
		if b, ok := t.info.Uses[fn].(*types.Builtin); !ok || b.Name() != "panic" {
			return false
		}
	default:
		return false
	}
	used := false
	ast.Inspect(ifs.Body, func(n ast.Node) bool {
		if u, ok := n.(*ast.Ident); ok && t.info.Uses[u] == types.Object(fv) {
			used = true
		}
		return true
	})
	if used {
		return false
	}
	// f must not be written later in its function
	for n := parent[as]; n != nil; n = parent[n] {
		switch n.(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return !t.indexMapWritten(fv, n, parent)
		}
	}
	return false
}

// indexMapStable reports whether the slice S of c's stores cannot change
// while the map lives: S is a path of fields from a local variable or
// parameter r, r is visible as itself at every read, and r is used,
// outside deferred calls and the ranges of the stores, only to read.
func (t *translator) indexMapStable(c *indexMap, parent map[ast.Node]ast.Node) bool {
	e := unparen(c.s)
	for {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			break
		}
		if s := t.info.Selections[sel]; s == nil || s.Kind() != types.FieldVal {
			return false
		}
		e = unparen(sel.X)
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return false
	}
	r, _ := t.info.Uses[id].(*types.Var)
	if r == nil || r.Pkg() == nil || r.Parent() == r.Pkg().Scope() || r.IsField() {
		return false
	}
	for _, as := range c.reads {
		sc := r.Pkg().Scope().Innermost(as.Pos())
		if sc == nil {
			return false
		}
		if _, o := sc.LookupParent(r.Name(), as.Pos()); o != types.Object(r) {
			return false
		}
	}
	inRange := func(n ast.Node) bool {
		for rs := range c.ranges {
			if n.Pos() >= rs.X.Pos() && n.End() <= rs.X.End() {
				return true
			}
		}
		return false
	}
	ok = true
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			u, isID := n.(*ast.Ident)
			if !isID || t.info.Uses[u] != types.Object(r) || inRange(u) {
				return true
			}
			for p := parent[u]; p != nil; p = parent[p] {
				if _, d := p.(*ast.DeferStmt); d {
					return true
				}
				if _, fn := p.(*ast.FuncDecl); fn {
					break
				}
			}
			// the end of the chain of field selections from r
			var x ast.Node = u
			for {
				p := parent[x]
				if pe, isParen := p.(*ast.ParenExpr); isParen {
					x = pe
					continue
				}
				sel, isSel := p.(*ast.SelectorExpr)
				if !isSel || sel.X != x {
					break
				}
				if s := t.info.Selections[sel]; s == nil || s.Kind() != types.FieldVal {
					ok = false // a method of r or of a field
					return true
				}
				x = sel
			}
			if !t.indexMapReadUse(x.(ast.Expr), parent) {
				ok = false
			}
			return true
		})
	}
	return ok
}

// indexMapReadUse reports whether x (r or a field path of r) is only
// read where it appears: not assigned, incremented, addressed, called,
// passed to a function or ranged over with an assignment, and an element
// of it is only read the same way.
func (t *translator) indexMapReadUse(x ast.Expr, parent map[ast.Node]ast.Node) bool {
	switch p := parent[x].(type) {
	case *ast.AssignStmt:
		for _, l := range p.Lhs {
			if l == x {
				return false
			}
		}
		// x := r.f, y = r.f: a copy of a slice header shares S
		_, isSlice := t.info.TypeOf(x).Underlying().(*types.Slice)
		return isCopy(t.info.TypeOf(x)) && !isSlice
	case *ast.IncDecStmt:
		return false
	case *ast.UnaryExpr:
		return p.Op != token.AND
	case *ast.CallExpr:
		if p.Fun == x {
			return false
		}
		if id, ok := unparen(p.Fun).(*ast.Ident); ok {
			if b, ok := t.info.Uses[id].(*types.Builtin); ok && (b.Name() == "len" || b.Name() == "cap") {
				return true
			}
		}
		return false
	case *ast.IndexExpr:
		if p.X != x {
			return true // r.i as an index
		}
		return t.indexMapReadUse(p, parent)
	case *ast.SliceExpr, *ast.ReturnStmt, *ast.CompositeLit, *ast.KeyValueExpr, *ast.SendStmt, *ast.ValueSpec:
		if isCopy(t.info.TypeOf(x)) {
			if _, isSlice := t.info.TypeOf(x).Underlying().(*types.Slice); !isSlice {
				return true
			}
		}
		return false
	case *ast.RangeStmt:
		return p.X == x && (p.Tok != token.ASSIGN)
	case *ast.SelectorExpr:
		return false // a method value
	}
	return true
}

// exprText is the source text of e as Go prints it.
func (t *translator) exprText(e ast.Expr) string {
	return types.ExprString(e)
}
