package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Sub-images (M82 T1, docs/design/0081-image.md decision 1 (A)). GBC's
// image.(*T).SubImage returns an owned copy of the pixels Go's would
// share, typed image.Image[_]: it keeps its parent shared-borrowed while
// it lives, so no accepted program can tell the copy from Go's alias.
// The translator:
//
//   - ends a local sub-image at its last use (v = nil after the
//     statement that last uses it or a value derived from it): an
//     I[a]'s destruction uses its loans, and Go programs write the
//     parent once they are done with the sub-image;
//   - rejects drawing into a sub-image (an assertion to an interface
//     with a Set method, or writing through the asserted *image.T),
//     whose writes would not reach the parent in GBC;
//   - under //gbc:clone, wraps the call in image.Owned: an independent,
//     lifetime-free copy that may be stored and written.

// subImageCall reports whether e is a call of image's SubImage method.
func (t *translator) subImageCall(e ast.Expr) bool {
	call, ok := unparen(e).(*ast.CallExpr)
	if !ok || t.opts.StdPath == "image" {
		return false
	}
	fn := t.calleeFunc(call)
	if fn == nil || fn.Name() != "SubImage" || fn.Pkg() == nil || fn.Pkg().Path() != "image" {
		return false
	}
	sig, _ := fn.Type().(*types.Signature)
	return sig != nil && sig.Recv() != nil
}

// genSubImages applies the three rules above to file f.
func (t *translator) genSubImages(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		if it, ok := n.(*ast.InterfaceType); ok {
			t.checkSubImager(it)
			return true
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || !t.subImageCall(call) {
			return true
		}
		if t.cloneSite(call.Pos()) {
			t.wrapNode(call, t.importName(f, "image")+".Owned(", ")", lvClone)
			return true
		}
		t.checkSubImageWrite(call, call)
		if v := t.subImageLocal(call); v != nil {
			t.endSubImage(call, v, v.Name())
		} else if v := t.subImageAssert(call); v != nil {
			// s := m.SubImage(r).(*image.T): the assertion borrows the
			// sub-image, which is spilled to a variable of its own so
			// that it outlives the statement
			st := t.stmtOf(call).(ast.Stmt)
			name := t.freshName(call, "sub")
			t.insertAt(st.Pos(), name+" := "+t.srcOf(call)+"; ")
			t.replaceNode(call, name)
			t.endSubImage(call, v, name)
		}
		return true
	})
}

// checkSubImager rejects an interface declaring Go's
// SubImage(image.Rectangle) image.Image: GBC's image types return
// image.Image[_], so none would implement it and an assertion to it
// would fail where Go's succeeds.
func (t *translator) checkSubImager(it *ast.InterfaceType) {
	if t.opts.StdPath != "" {
		return
	}
	for _, f := range it.Methods.List {
		if len(f.Names) != 1 || f.Names[0].Name != "SubImage" {
			continue
		}
		fn, ok := t.info.Defs[f.Names[0]].(*types.Func)
		if !ok {
			continue
		}
		sig := fn.Type().(*types.Signature)
		if sig.Results().Len() != 1 {
			continue
		}
		n, ok := sig.Results().At(0).Type().(*types.Named)
		if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "image" || n.Obj().Name() != "Image" {
			continue
		}
		t.errorf(f.Pos(), "GBC's image types do not implement SubImage(image.Rectangle) image.Image: their SubImage returns a copy that borrows the image (image.Image[_], docs/design/0081-image.md), so an assertion to this interface would fail; assert to the concrete type (*image.RGBA, ...) and call its SubImage")
	}
}

// subImageLocal is the local variable v of v := X.SubImage(r) or
// var v = X.SubImage(r).
func (t *translator) subImageLocal(call *ast.CallExpr) *types.Var {
	switch p := t.parent[call].(type) {
	case *ast.AssignStmt:
		if p.Tok == token.DEFINE && len(p.Lhs) == 1 && len(p.Rhs) == 1 {
			if id, ok := p.Lhs[0].(*ast.Ident); ok {
				v, _ := t.info.Defs[id].(*types.Var)
				return v
			}
		}
	case *ast.ValueSpec:
		if len(p.Names) == 1 && len(p.Values) == 1 {
			v, _ := t.info.Defs[p.Names[0]].(*types.Var)
			return v
		}
	}
	return nil
}

// subImageAssert is the variable s of s := X.SubImage(r).(*image.T)
// (a statement of a block).
func (t *translator) subImageAssert(call *ast.CallExpr) *types.Var {
	var n ast.Node = call
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	ta, ok := t.parent[n].(*ast.TypeAssertExpr)
	if !ok || ta.Type == nil {
		return nil
	}
	as, ok := t.parent[ta].(*ast.AssignStmt)
	if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return nil
	}
	if _, ok := t.parent[as].(*ast.BlockStmt); !ok || t.insideFuncLitNode(as) {
		return nil
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := t.info.Defs[id].(*types.Var)
	return v
}

// checkSubImageWrite reports drawing into the sub-image made by call,
// reached through e: an assertion of e to an interface with a Set
// method (draw.Image), or to *image.T followed by a write; a local
// holding e is followed to its uses.
func (t *translator) checkSubImageWrite(call *ast.CallExpr, e ast.Expr) {
	report := func(pos token.Pos) {
		x, r := "the image", "r"
		if sel, ok := unparen(call.Fun).(*ast.SelectorExpr); ok {
			x = t.srcOf(sel.X)
		}
		if len(call.Args) == 1 {
			r = t.srcOf(call.Args[0])
		}
		t.errorf(pos, "cannot draw into %s: a GBC sub-image is a copy of %s's pixels, so writes would not reach %s (draw into %s with the rectangle %s instead, or add //gbc:clone to keep an independent copy)", t.srcOf(call), x, x, x, r)
	}
	var follow func(e ast.Expr, depth int)
	follow = func(e ast.Expr, depth int) {
		if depth > 4 {
			return
		}
		switch p := t.parent[e].(type) {
		case *ast.ParenExpr:
			follow(p, depth)
		case *ast.TypeAssertExpr:
			if p.Type == nil {
				return
			}
			if t.writesImage(t.typeOf(p.Type)) {
				report(p.Pos())
				return
			}
			if t.imagePtr(t.typeOf(p.Type)) && t.writtenThrough(p, depth) {
				report(p.Pos())
			}
		case *ast.AssignStmt:
			for i, r := range p.Rhs {
				if r == e && i < len(p.Lhs) && len(p.Lhs) == len(p.Rhs) {
					if id, ok := p.Lhs[i].(*ast.Ident); ok {
						v, _ := t.info.Defs[id].(*types.Var)
						if v == nil {
							v = t.varOf(id)
						}
						for _, u := range t.usesOf(v) {
							follow(u, depth+1)
						}
					}
				}
			}
		case *ast.ValueSpec:
			for i, r := range p.Values {
				if r == e && i < len(p.Names) {
					v, _ := t.info.Defs[p.Names[i]].(*types.Var)
					for _, u := range t.usesOf(v) {
						follow(u, depth+1)
					}
				}
			}
		case *ast.TypeSwitchStmt, *ast.ExprStmt:
		}
		// a type switch on the sub-image: x := sub.(type) with a case
		// that draws
		if ts := t.typeSwitchOn(e); ts != nil {
			for _, cc := range ts.Body.List {
				for _, ty := range cc.(*ast.CaseClause).List {
					if t.writesImage(t.typeOf(ty)) {
						report(ty.Pos())
					}
				}
			}
		}
	}
	follow(e, 0)
}

// typeSwitchOn is the type switch whose guard asserts e (switch
// x := e.(type)).
func (t *translator) typeSwitchOn(e ast.Expr) *ast.TypeSwitchStmt {
	ta, ok := t.parent[e].(*ast.TypeAssertExpr)
	if !ok || ta.Type != nil {
		return nil
	}
	var n ast.Node = ta
	for i := 0; i < 3; i++ {
		n = t.parent[n]
		if ts, ok := n.(*ast.TypeSwitchStmt); ok {
			return ts
		}
	}
	return nil
}

// writesImage reports whether ty is an interface with a method that
// writes pixels (draw.Image's Set, draw.RGBA64Image's SetRGBA64).
func (t *translator) writesImage(ty types.Type) bool {
	if ty == nil {
		return false
	}
	it, ok := ty.Underlying().(*types.Interface)
	if !ok {
		return false
	}
	for i := 0; i < it.NumMethods(); i++ {
		switch it.Method(i).Name() {
		case "Set", "SetRGBA64", "SetRGBA", "SetNRGBA", "SetColorIndex", "SetGray":
			return true
		}
	}
	return false
}

// imagePtr reports whether ty is *image.T.
func (t *translator) imagePtr(ty types.Type) bool {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "image"
}

// writtenThrough reports whether the asserted *image.T e is written:
// a Set* method call or an assignment to an element of its Pix (or
// planes), directly or through a local holding it.
func (t *translator) writtenThrough(e ast.Expr, depth int) bool {
	if depth > 4 {
		return false
	}
	switch p := t.parent[e].(type) {
	case *ast.ParenExpr:
		return t.writtenThrough(p, depth)
	case *ast.SelectorExpr:
		name := p.Sel.Name
		if c, ok := t.parent[p].(*ast.CallExpr); ok && c.Fun == ast.Expr(p) {
			return strings.HasPrefix(name, "Set")
		}
		// x.Pix[i] = v, x.Pix[i]++, copy(x.Pix, ...)
		var n ast.Node = p
		if ix, ok := t.parent[n].(*ast.IndexExpr); ok && ix.X == ast.Expr(p) {
			n = ix
		}
		switch s := t.parent[n].(type) {
		case *ast.AssignStmt:
			for _, l := range s.Lhs {
				if l == n {
					return true
				}
			}
		case *ast.IncDecStmt:
			return true
		case *ast.CallExpr:
			if id, ok := s.Fun.(*ast.Ident); ok && id.Name == "copy" && len(s.Args) > 0 && s.Args[0] == n {
				return true
			}
		}
	case *ast.AssignStmt:
		for i, r := range p.Rhs {
			if r == e && i < len(p.Lhs) {
				if id, ok := p.Lhs[i].(*ast.Ident); ok {
					v, _ := t.info.Defs[id].(*types.Var)
					if v == nil {
						v = t.varOf(id)
					}
					for _, u := range t.usesOf(v) {
						if t.writtenThrough(u, depth+1) {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// usesOf lists the identifiers that use v, in source order.
func (t *translator) usesOf(v *types.Var) []ast.Expr {
	if v == nil {
		return nil
	}
	var out []ast.Expr
	for _, f := range t.files {
		if f.Pos() > v.Pos() || v.Pos() >= f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && t.info.Uses[id] == types.Object(v) {
				out = append(out, id)
			}
			return true
		})
	}
	return out
}

// endSubImage inserts v = nil after the statement of the block declaring
// v that last uses v or a variable derived from it (x := v.(*image.T),
// x := f(v)), unless a function literal uses v, its address is taken or
// that statement leaves the block (return, branch).
//
// For a spilled assertion (s := m.SubImage(r).(*image.T), below) v is
// the assertion's variable and name the spill's.
func (t *translator) endSubImage(call *ast.CallExpr, v *types.Var, name string) {
	decl, ok := t.stmtOf(call).(ast.Stmt)
	if !ok || t.insideFuncLitNode(call) {
		return
	}
	blk, ok := t.parent[decl].(*ast.BlockStmt)
	if !ok {
		return
	}
	vars := map[*types.Var]bool{v: true}
	// derived variables, to a fixed point
	for changed := true; changed; {
		changed = false
		ast.Inspect(blk, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.AssignStmt:
				if s.Tok != token.DEFINE {
					return true
				}
				used := false
				for _, r := range s.Rhs {
					used = used || t.mentions(r, vars)
				}
				if !used {
					return true
				}
				for _, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok {
						if w, _ := t.info.Defs[id].(*types.Var); w != nil && !vars[w] {
							vars[w], changed = true, true
						}
					}
				}
			case *ast.TypeSwitchStmt:
				// switch x := v.(type): each clause's x
				if a, ok := s.Assign.(*ast.AssignStmt); ok && t.mentions(a.Rhs[0], vars) {
					for _, cc := range s.Body.List {
						if w, _ := t.info.Implicits[cc].(*types.Var); w != nil && !vars[w] {
							vars[w], changed = true, true
						}
					}
				}
			}
			return true
		})
	}
	bad := false
	var last ast.Stmt
	for _, st := range blk.List {
		if st.End() <= decl.Pos() {
			continue
		}
		ast.Inspect(st, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				if t.mentions(x, vars) {
					bad = true
				}
				return false
			case *ast.UnaryExpr:
				if x.Op == token.AND && name == v.Name() && t.mentions(x.X, map[*types.Var]bool{v: true}) {
					if _, ok := unparen(x.X).(*ast.Ident); ok {
						bad = true
					}
				}
			}
			return true
		})
		if st != decl && t.mentions(st, vars) {
			last = st
		}
	}
	if bad || last == nil {
		return
	}
	switch last.(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return
	}
	if t.assignsTo(blk, last, v) {
		return
	}
	t.insertAt(last.End(), "; "+name+" = nil")
}

// mentions reports whether n uses one of vars.
func (t *translator) mentions(n ast.Node, vars map[*types.Var]bool) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok {
			if w, ok := t.info.Uses[id].(*types.Var); ok && vars[w] {
				found = true
			}
		}
		return !found
	})
	return found
}

// assignsTo reports whether a statement of blk after last assigns v
// again (v = m.SubImage(r2)): the variable is then still in use.
func (t *translator) assignsTo(blk *ast.BlockStmt, last ast.Stmt, v *types.Var) bool {
	found := false
	for _, st := range blk.List {
		if st.Pos() < last.End() {
			continue
		}
		ast.Inspect(st, func(n ast.Node) bool {
			if as, ok := n.(*ast.AssignStmt); ok {
				for _, l := range as.Lhs {
					if t.varOf(l) == v {
						found = true
					}
				}
			}
			return !found
		})
	}
	return found
}

// insideFuncLitNode reports whether n is inside a function literal.
func (t *translator) insideFuncLitNode(n ast.Node) bool {
	for p := t.parent[n]; p != nil; p = t.parent[p] {
		if _, ok := p.(*ast.FuncLit); ok {
			return true
		}
	}
	return false
}
