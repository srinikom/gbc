package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// The address of a local of a shared type (docs/design/0073-borrowing-
// struct-shapes.md decision 6, B5: google/btree's Clone). Go moves a
// local whose address is taken to the heap, so after t.cow = &c1, c1 and
// *t.cow are one object. For a local of a //gbc:shared struct type the
// GBC equivalent is a handle made where the local is declared, so the
// local is rewritten, in the Go source before anything else is planned
// (as offsetfields.go), into Go's own heap form:
//
//	c := e                 ->  c := new(T); *c = e
//	c := T{...}            ->  c := &T{...}
//	c1, c2 := e1, e2       ->  c1, c2 := new(T), new(T); *c1, *c2 = e1, e2
//	var c T                ->  c := new(T)
//	var c T = e            ->  c := new(T); *c = e
//	&c                     ->  c
//	c.f, c.M()             ->  unchanged (through the pointer)
//	c = e                  ->  *c = e
//	c (any other use)      ->  (*c), a value copy of T
//
// The rewritten program is ordinary Go with the same meaning; the shared
// type's pointers are then rc handles (rc.go), so the local is a handle
// and &c a clone of it. Only locals declared in a function body by one
// of the forms above, as statements of a block, and never used inside a
// function literal (closures and goroutines keep their own rules, 0046);
// parameters, results, range variables and package variables keep their
// diagnostics (&x of a range variable: the -rc error).

// sharedLocalTypes returns the //gbc:shared struct types of the program.
func (t *translator) sharedLocalTypes() map[*types.TypeName]bool {
	out := map[*types.TypeName]bool{}
	for _, d := range t.directives {
		if d.Name != "shared" {
			continue
		}
		ts, ok := d.Node.(*ast.TypeSpec)
		if !ok || ts.Assign.IsValid() {
			continue
		}
		tn, _ := t.info.Defs[ts.Name].(*types.TypeName)
		if tn == nil {
			continue
		}
		if _, ok := tn.Type().Underlying().(*types.Struct); ok {
			out[tn] = true
		}
	}
	return out
}

// sharedLocal is a candidate local.
type sharedLocal struct {
	v    *types.Var
	decl ast.Stmt // its declaring statement
	addr bool     // &v is written
	bad  bool
	uses []*ast.Ident
}

// planSharedLocals adds the rewrites of the shared locals to uses.
func (t *translator) planSharedLocals(uses map[int][]offsetUse) {
	if t.opts.StdPath != "" {
		return
	}
	shared := t.sharedLocalTypes()
	if len(shared) == 0 {
		return
	}
	isShared := func(ty types.Type) *types.TypeName {
		n, ok := types.Unalias(ty).(*types.Named)
		if !ok || !shared[n.Origin().Obj()] {
			return nil
		}
		return n.Origin().Obj()
	}
	for fi, f := range t.files {
		parent := map[ast.Node]ast.Node{}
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
		inBlock := func(s ast.Stmt) bool {
			switch parent[s].(type) {
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
				return true
			}
			return false
		}
		// the function literal around n, or nil
		litOf := func(n ast.Node) ast.Node {
			for p := parent[n]; p != nil; p = parent[p] {
				switch p.(type) {
				case *ast.FuncLit:
					return p
				case *ast.FuncDecl:
					return nil
				}
			}
			return nil
		}
		cands := map[*types.Var]*sharedLocal{}
		var order []*sharedLocal
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			v, _ := t.info.Defs[id].(*types.Var)
			if v == nil || v.IsField() || isShared(v.Type()) == nil {
				return true
			}
			var decl ast.Stmt
			ok = false
			switch p := parent[id].(type) {
			case *ast.AssignStmt:
				decl = p
				ok = p.Tok == token.DEFINE && len(p.Lhs) == len(p.Rhs) && inBlock(p)
			case *ast.ValueSpec:
				gd, _ := parent[p].(*ast.GenDecl)
				ds, _ := parent[gd].(*ast.DeclStmt)
				if ds != nil && len(gd.Specs) == 1 && len(p.Names) == 1 && len(p.Values) <= 1 && inBlock(ds) {
					decl, ok = ds, true
				}
			}
			if !ok {
				return true
			}
			c := &sharedLocal{v: v, decl: decl}
			cands[v] = c
			order = append(order, c)
			return true
		})
		if len(cands) == 0 {
			continue
		}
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
			if litOf(id) != litOf(c.decl) {
				c.bad = true // captured by a function literal
			}
			if u, ok := parent[id].(*ast.UnaryExpr); ok && u.Op == token.AND {
				c.addr = true
			}
			if as, ok := parent[id].(*ast.AssignStmt); ok && as.Tok != token.ASSIGN && as.Tok != token.DEFINE {
				for _, l := range as.Lhs {
					if l == ast.Expr(id) {
						c.bad = true // x op= e
					}
				}
			}
			if as, ok := parent[id].(*ast.AssignStmt); ok && as.Tok == token.DEFINE {
				for _, l := range as.Lhs {
					if l == ast.Expr(id) {
						c.bad = true // reused in a := redeclaration
					}
				}
			}
			c.uses = append(c.uses, id)
			return true
		})
		// a multi-name := becomes two statements only when every name is
		// rewritten
		ok := func(c *sharedLocal) bool { return c != nil && c.addr && !c.bad }
		done := map[ast.Stmt]bool{}
		for _, c := range order {
			if !ok(c) || done[c.decl] {
				continue
			}
			if as, isAs := c.decl.(*ast.AssignStmt); isAs && len(as.Lhs) > 1 {
				all := true
				for _, l := range as.Lhs {
					id, _ := l.(*ast.Ident)
					var lv *types.Var
					if id != nil {
						lv, _ = t.info.Defs[id].(*types.Var)
					}
					all = all && lv != nil && ok(cands[lv])
				}
				if !all {
					c.bad = true
					continue
				}
			}
			done[c.decl] = true
			uses[fi] = append(uses[fi], t.sharedLocalDecl(c.decl, isShared))
		}
		for _, c := range order {
			if !ok(c) {
				continue
			}
			if as, isAs := c.decl.(*ast.AssignStmt); isAs && len(as.Lhs) > 1 && !done[c.decl] {
				continue
			}
			for _, id := range c.uses {
				uses[fi] = append(uses[fi], sharedLocalUse(id, parent))
			}
		}
	}
}

// sharedLocalDecl rewrites the declaration of shared locals.
func (t *translator) sharedLocalDecl(decl ast.Stmt, isShared func(types.Type) *types.TypeName) offsetUse {
	// T, or T[P] in terms of the enclosing function's type parameters
	typeName := func(v *types.Var) string {
		return types.TypeString(v.Type(), func(p *types.Package) string {
			if p == isShared(v.Type()).Pkg() {
				return ""
			}
			return p.Name()
		})
	}
	switch d := decl.(type) {
	case *ast.AssignStmt:
		return offsetUse{node: d, gen: func(r *offsetRender) string {
			var names, news, stars, vals []string
			for i, l := range d.Lhs {
				id := l.(*ast.Ident)
				v := t.info.Defs[id].(*types.Var)
				names = append(names, id.Name)
				if cl, ok := unparen(d.Rhs[i]).(*ast.CompositeLit); ok && len(d.Lhs) == 1 && cl.Type != nil {
					return id.Name + " := &" + r.node(d.Rhs[i])
				}
				news = append(news, "new("+typeName(v)+")")
				stars = append(stars, "*"+id.Name)
				vals = append(vals, r.node(d.Rhs[i]))
			}
			return strings.Join(names, ", ") + " := " + strings.Join(news, ", ") + "; " + strings.Join(stars, ", ") + " = " + strings.Join(vals, ", ")
		}}
	case *ast.DeclStmt:
		vs := d.Decl.(*ast.GenDecl).Specs[0].(*ast.ValueSpec)
		id := vs.Names[0]
		v := t.info.Defs[id].(*types.Var)
		return offsetUse{node: d, gen: func(r *offsetRender) string {
			s := id.Name + " := new(" + typeName(v) + ")"
			if len(vs.Values) == 1 {
				s += "; *" + id.Name + " = " + r.node(vs.Values[0])
			}
			return s
		}}
	}
	return offsetUse{}
}

// sharedLocalUse rewrites one use of a shared local.
func sharedLocalUse(id *ast.Ident, parent map[ast.Node]ast.Node) offsetUse {
	switch p := parent[id].(type) {
	case *ast.UnaryExpr:
		if p.Op == token.AND {
			return offsetUse{node: p, gen: func(*offsetRender) string { return id.Name }}
		}
	case *ast.SelectorExpr:
		if p.X == ast.Expr(id) {
			return offsetUse{node: id, gen: func(*offsetRender) string { return id.Name }}
		}
	case *ast.AssignStmt:
		for _, l := range p.Lhs {
			if l == ast.Expr(id) {
				return offsetUse{node: id, gen: func(*offsetRender) string { return "*" + id.Name }}
			}
		}
	}
	return offsetUse{node: id, gen: func(*offsetRender) string { return "(*" + id.Name + ")" }}
}
