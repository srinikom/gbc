package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// //gbc:shared on a variable (M53 T2, proposal P5;
// docs/design/0040-go-source-mode.md "//gbc:shared on a variable"):
//
//	//gbc:shared
//	hits := map[string]int{}
//	a, b := hits, hits
//
// shares one map or slice among local variables, as Go's do. The value
// becomes rc(cell(...)), y := x clones the handle (y is shared too),
// and every statement that uses a handle borrows it once at run time:
// _r := x.BorrowMut() (or Borrow() when the statement only reads); the
// statement, with x replaced by (*_r); _r.Release(). A statement that
// writes a value another statement still borrows panics, where Go
// reads and writes: a class 2 difference, listed by -explain.
//
// The handles stay in their function. A shared variable is used by
// index, slice, range or as a call argument (a borrow); any other use
// (assigning it, returning it, storing it, taking its address) is an
// error, since a GBC copy would not share Go's value. Reassigning it
// (x = ... or x = append(x, ...)) would rebind only x in Go and is an
// error too.

// planSharedVars finds the variables and their aliases.
func (t *translator) planSharedVars() {
	t.sharedVars = map[*types.Var]*ast.Ident{}
	t.sharedInits = map[ast.Expr]bool{}
	t.sharedAliases = map[ast.Expr]bool{}
	t.sharedDirVars = map[*types.Var]ast.Stmt{}
	for i, d := range t.directives {
		if d.Name != "shared" {
			continue
		}
		st, ok := d.Node.(ast.Stmt)
		if !ok {
			continue
		}
		t.dirUsed[i] = true
		lhs, rhs := defines(st)
		var v *types.Var
		var id *ast.Ident
		if len(lhs) == 1 && len(rhs) <= 1 {
			id, _ = lhs[0].(*ast.Ident)
			if id != nil {
				v, _ = t.info.Defs[id].(*types.Var)
			}
		}
		if v == nil || len(rhs) == 0 && !isCopy(v.Type()) {
			t.dirErrorf(d, "applies to the declaration of one variable with a value (x := ... or var x = ...)")
			continue
		}
		switch u := v.Type().Underlying().(type) {
		case *types.Map, *types.Slice:
		case *types.Pointer:
			if n, ok := u.Elem().(*types.Named); ok && n.Obj().Pkg() == t.pkg {
				t.dirErrorf(d, "%s is a pointer: put //gbc:shared above type %s instead", id.Name, n.Obj().Name())
			} else {
				t.dirErrorf(d, "%s is not a map, slice or Copy value", id.Name)
			}
			continue
		default:
			if isCopy(v.Type()) {
				// a variable shared with closures and goroutines (M56,
				// 0046 decision 3; sharedcaptures.go)
				t.sharedDirVars[v] = st
				continue
			}
			t.dirErrorf(d, "%s is not a map, slice or Copy value", id.Name)
			continue
		}
		t.sharedVars[v] = id
		t.sharedInits[rhs[0]] = true
	}
	if len(t.sharedInits) == 0 {
		return
	}
	// aliases: y := x, y, z := x, x and var y = x, in source order
	for changed := true; changed; {
		changed = false
		for _, f := range t.files {
			ast.Inspect(f, func(n ast.Node) bool {
				st, ok := n.(ast.Stmt)
				if !ok {
					return true
				}
				lhs, rhs := defines(st)
				if len(lhs) != len(rhs) {
					return true
				}
				for i, r := range rhs {
					rid, ok := unparen(r).(*ast.Ident)
					if !ok {
						continue
					}
					src, _ := t.info.Uses[rid].(*types.Var)
					if t.sharedVars[src] == nil {
						continue
					}
					lid, _ := lhs[i].(*ast.Ident)
					if lid == nil {
						continue
					}
					v, _ := t.info.Defs[lid].(*types.Var)
					if v == nil || t.sharedVars[v] != nil {
						continue
					}
					t.sharedVars[v] = t.sharedVars[src]
					t.sharedAliases[rid] = true
					changed = true
				}
				return true
			})
		}
	}
}

// defines returns the variables a statement declares and their values:
// x, y := a, b and var x, y = a, b (nil otherwise).
func defines(st ast.Stmt) ([]ast.Expr, []ast.Expr) {
	switch s := st.(type) {
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE {
			return s.Lhs, s.Rhs
		}
	case *ast.DeclStmt:
		gd, ok := s.Decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR || len(gd.Specs) != 1 {
			return nil, nil
		}
		vs := gd.Specs[0].(*ast.ValueSpec)
		var lhs []ast.Expr
		for _, n := range vs.Names {
			lhs = append(lhs, n)
		}
		return lhs, vs.Values
	}
	return nil, nil
}

func (t *translator) genSharedVars(f *ast.File) {
	if len(t.sharedInits) == 0 {
		return
	}
	type access struct {
		id *ast.Ident
		k  rcKey
	}
	var accesses []access
	writes := map[rcKey]bool{}
	count := map[rcKey]int{}
	ast.Inspect(f, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && t.sharedInits[e] {
			t.wrapNode(e, "rc(cell(", "))", lvClone)
		}
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, _ := t.info.Uses[id].(*types.Var)
		decl := t.sharedVars[v]
		if decl == nil {
			return true
		}
		if t.sharedAliases[id] {
			t.wrapNode(id, "clone(", ")", lvClone)
			return true
		}
		var at ast.Node = id
		for {
			if p, ok := t.parent[at].(*ast.ParenExpr); ok {
				at = p
				continue
			}
			break
		}
		use := false
		switch p := t.parent[at].(type) {
		case *ast.IndexExpr:
			use = p.X == at
		case *ast.SliceExpr:
			use = p.X == at
		case *ast.RangeStmt:
			use = p.X == at
		case *ast.CallExpr:
			for _, a := range p.Args {
				use = use || a == at
			}
		}
		if !use {
			t.errorf(id.Pos(), "%s is shared (//gbc:shared at line %d): use it by index, slice, range or as a call argument; y := %s shares it with another variable, and it cannot be assigned, returned, stored or reassigned (a copy would not share Go's value)",
				id.Name, t.fset.Position(decl.Pos()).Line, id.Name)
			return true
		}
		k := rcKey{t.stmtOf(id), id.Name}
		writes[k] = writes[k] || t.placeEffect(id, id)&(effMut|effLocal|effReassign|effEscape) != 0
		count[k]++
		accesses = append(accesses, access{id, k})
		return true
	})
	guards := map[rcKey]string{}
	for _, a := range accesses {
		lock := ".Borrow()"
		if writes[a.k] {
			lock = ".BorrowMut()"
		}
		g, ok := guards[a.k]
		if !ok {
			if st, ok2 := t.hoistPoint(a.id); ok2 && ast.Node(st) == a.k.stmt {
				g = t.freshName(st, a.id.Name) // one guard per handle
				t.insertAt(st.Pos(), g+" := "+a.id.Name+lock+"; ")
				switch st.(type) {
				case *ast.ReturnStmt, *ast.BranchStmt:
				default:
					t.insertAt(st.End(), "; "+g+".Release()")
				}
			}
			guards[a.k] = g
		}
		if g == "" {
			if writes[a.k] && count[a.k] > 1 {
				t.errorf(a.id.Pos(), "%s is shared (//gbc:shared): write this statement's uses of %s as separate statements (each borrows it)", a.id.Name, a.id.Name)
				continue
			}
			t.replaceNode(a.id, "(*"+a.id.Name+lock+")")
			continue
		}
		t.replaceNode(a.id, "(*"+g+")")
	}
}
