package translate

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"gbc/internal/directive"
)

// isWaitGroup reports whether ty is sync.WaitGroup (or a pointer to it).
func isWaitGroup(ty types.Type) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sync" && n.Obj().Name() == "WaitGroup"
}

// wgDone returns the WaitGroup expression of "defer wg.Done()".
func (t *translator) wgDone(s ast.Stmt) ast.Expr {
	d, ok := s.(*ast.DeferStmt)
	if !ok {
		return nil
	}
	se, ok := unparen(d.Call.Fun).(*ast.SelectorExpr)
	if !ok || se.Sel.Name != "Done" || len(d.Call.Args) != 0 || !isWaitGroup(t.typeOf(se.X)) {
		return nil
	}
	return se.X
}

// wgDoneIn finds the WaitGroup a goroutine's literal signals (0010; 0043
// decision 7): "defer wg.Done()" as a statement of the body, "wg.Done()"
// as its last statement when the body has no return (every run reaches
// it), or "wg.Done()" as a statement of a literal the body defers
// ("defer func() { <-limit; wg.Done() }()"). It returns the WaitGroup
// expression and the statement to drop.
func (t *translator) wgDoneIn(lit *ast.FuncLit) (wg ast.Expr, drop ast.Stmt) {
	list := lit.Body.List
	for _, s := range list {
		if wg := t.wgDone(s); wg != nil {
			return wg, s
		}
	}
	isDone := func(s ast.Stmt) ast.Expr {
		es, ok := s.(*ast.ExprStmt)
		if !ok {
			return nil
		}
		call, ok := unparen(es.X).(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return nil
		}
		se, ok := unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || se.Sel.Name != "Done" || !isWaitGroup(t.typeOf(se.X)) {
			return nil
		}
		return se.X
	}
	if n := len(list); n > 0 {
		if wg := isDone(list[n-1]); wg != nil && !hasReturn(lit.Body) {
			return wg, list[n-1]
		}
	}
	for _, s := range list {
		d, ok := s.(*ast.DeferStmt)
		if !ok || len(d.Call.Args) != 0 {
			continue
		}
		dl, ok := unparen(d.Call.Fun).(*ast.FuncLit)
		if !ok {
			continue
		}
		for _, ds := range dl.Body.List {
			if wg := isDone(ds); wg != nil {
				return wg, ds
			}
		}
	}
	return nil, nil
}

// hasReturn reports whether body has a return statement outside nested
// function literals.
func hasReturn(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
		}
		return !found
	})
	return found
}

// isWGGo recognizes "go func(...) { defer wg.Done(); ... }(args)" (and
// the other shapes of wgDoneIn) with a local WaitGroup: it becomes
// wg.Go(func() { ... }) (0010).
func (t *translator) isWGGo(call *ast.CallExpr) bool {
	lit, ok := unparen(call.Fun).(*ast.FuncLit)
	if !ok || len(lit.Body.List) == 0 {
		return false
	}
	if _, ok := t.parent[call].(*ast.GoStmt); !ok {
		return false
	}
	wg, _ := t.wgDoneIn(lit)
	if wg == nil {
		return false
	}
	id, ok := unparen(wg).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	return v != nil && !t.global(v) && !isPointer(v.Type()) && !t.arcLocals[v]
}

// wgAddOK reports whether the statement es, wg.Add(n) of WaitGroup v,
// counts exactly the goroutines wg.Go starts after it (0043 decision 7):
// n (a constant) go statements of v follow it, or a loop follows it that
// starts exactly n of them.
func (t *translator) wgAddOK(es *ast.ExprStmt, call *ast.CallExpr, v *types.Var) bool {
	if len(call.Args) != 1 {
		return false
	}
	list := stmtList(t.parent[es])
	idx := -1
	for i, s := range list {
		if s == ast.Stmt(es) {
			idx = i
		}
	}
	if idx < 0 || idx+1 >= len(list) {
		return false
	}
	isGo := func(s ast.Stmt) bool {
		g, ok := s.(*ast.GoStmt)
		if !ok || !t.isWGGo(g.Call) {
			return false
		}
		wg, _ := t.wgDoneIn(unparen(g.Call.Fun).(*ast.FuncLit))
		return t.varOf(wg) == v
	}
	n := t.srcOf(call.Args[0])
	if tv, ok := t.info.Types[call.Args[0]]; ok && tv.Value != nil {
		if k, exact := constant.Int64Val(tv.Value); exact && k > 0 && idx+int(k) < len(list) {
			all := true
			for j := 1; j <= int(k); j++ {
				all = all && isGo(list[idx+j])
			}
			if all {
				return true
			}
		}
	}
	// a loop starting one goroutine per iteration, n iterations
	var body *ast.BlockStmt
	count := ""
	switch l := list[idx+1].(type) {
	case *ast.RangeStmt:
		body = l.Body
		if b, ok := t.typeOf(l.X).Underlying().(*types.Basic); ok && b.Info()&types.IsInteger != 0 {
			count = t.srcOf(l.X)
		} else {
			count = "len(" + t.srcOf(l.X) + ")"
		}
	case *ast.ForStmt:
		body = l.Body
		init, ok1 := l.Init.(*ast.AssignStmt)
		cond, ok2 := l.Cond.(*ast.BinaryExpr)
		post, ok3 := l.Post.(*ast.IncDecStmt)
		if !ok1 || !ok2 || !ok3 || len(init.Lhs) != 1 || len(init.Rhs) != 1 || init.Tok != token.DEFINE || cond.Op != token.LSS || post.Tok != token.INC {
			return false
		}
		i, ok := init.Lhs[0].(*ast.Ident)
		if !ok || t.srcOf(init.Rhs[0]) != "0" || t.srcOf(cond.X) != i.Name || t.srcOf(post.X) != i.Name {
			return false
		}
		iv := t.info.Defs[i]
		assigned := false
		ast.Inspect(l.Body, func(n ast.Node) bool {
			switch a := n.(type) {
			case *ast.AssignStmt:
				for _, x := range a.Lhs {
					if id, ok := unparen(x).(*ast.Ident); ok && t.info.Uses[id] == iv {
						assigned = true
					}
				}
			case *ast.IncDecStmt:
				if id, ok := unparen(a.X).(*ast.Ident); ok && t.info.Uses[id] == iv {
					assigned = true
				}
			case *ast.UnaryExpr:
				if id, ok := unparen(a.X).(*ast.Ident); ok && a.Op == token.AND && t.info.Uses[id] == iv {
					assigned = true
				}
			}
			return true
		})
		if assigned {
			return false
		}
		count = t.srcOf(cond.Y)
	default:
		return false
	}
	if count != n && strings.ReplaceAll(count, " ", "") != strings.ReplaceAll(n, " ", "") {
		return false
	}
	gos := 0
	for _, s := range body.List {
		if isGo(s) {
			gos++
		}
	}
	if gos != 1 {
		return false
	}
	jumps := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch b := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			jumps = true
		case *ast.BranchStmt:
			if b.Tok != token.FALLTHROUGH {
				jumps = true
			}
		case *ast.GoStmt:
			// another go statement of v (nested, conditional) is not counted
			if !isGoTop(body, b) && t.isWGGo(b.Call) {
				if wg, _ := t.wgDoneIn(unparen(b.Call.Fun).(*ast.FuncLit)); t.varOf(wg) == v {
					jumps = true
				}
			}
		}
		return !jumps
	})
	return !jumps
}

// isGoTop reports whether g is a statement of body itself.
func isGoTop(body *ast.BlockStmt, g *ast.GoStmt) bool {
	for _, s := range body.List {
		if s == ast.Stmt(g) {
			return true
		}
	}
	return false
}

// stmtList returns the statements of a block or case clause.
func stmtList(n ast.Node) []ast.Stmt {
	switch b := n.(type) {
	case *ast.BlockStmt:
		return b.List
	case *ast.CaseClause:
		return b.Body
	case *ast.CommClause:
		return b.Body
	}
	return nil
}

// genPatterns applies the pattern rewrites of 0016 to one file.
func (t *translator) genPatterns(f *ast.File) {
	wgs := map[*types.Var]bool{}
	dones := map[ast.Stmt]bool{} // the Done statements dropped
	ast.Inspect(f, func(n ast.Node) bool {
		g, ok := n.(*ast.GoStmt)
		if !ok || !t.isWGGo(g.Call) {
			return true
		}
		lit := unparen(g.Call.Fun).(*ast.FuncLit)
		wg, drop := t.wgDoneIn(lit)
		wgs[t.varOf(wg)] = true
		dones[drop] = true
		var binds []string
		i := 0
		for _, fl := range lit.Type.Params.List {
			for _, nm := range fl.Names {
				if i < len(g.Call.Args) && nm.Name != "_" {
					binds = append(binds, fmt.Sprintf(" %s := %s;", nm.Name, t.srcOf(g.Call.Args[i])))
				}
				i++
			}
		}
		t.replaceRange(g.Pos(), lit.Body.Lbrace+1, t.srcOf(wg)+".Go(func() {"+strings.Join(binds, ""))
		t.replaceNode(drop, "")
		t.replaceRange(lit.Body.Rbrace+1, g.Call.End(), ")")
		return true
	})
	// remove wg.Add(n) of rewritten WaitGroups; any other Add/Done
	// cannot be expressed with wg.Go
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		se, ok := unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || !isWaitGroup(t.typeOf(se.X)) || (se.Sel.Name != "Add" && se.Sel.Name != "Done") {
			return true
		}
		if t.countingWGExpr(se.X) {
			return true // a counting WaitGroup (0060): Add/Done as written
		}
		v := t.varOf(se.X)
		if se.Sel.Name == "Add" && wgs[v] {
			if es, ok := t.parent[call].(*ast.ExprStmt); ok {
				if t.wgAddOK(es, call, v) {
					t.replaceNode(es, "")
				} else {
					t.errorf(call.Pos(), "%s.Add(%s) is translated only just before the go statements it counts, or just before a loop that starts exactly that many goroutines (range x with len(x), range n, or for i := 0; i < n; i++, the go statement a statement of the body, no break, continue, return or goto); GBC's wg.Go counts goroutines itself", t.srcOf(se.X), t.srcOf(call.Args[0]))
				}
				return true
			}
		}
		if se.Sel.Name == "Done" {
			if st, ok := t.parent[call].(ast.Stmt); ok && dones[st] {
				return true
			}
		}
		t.errorf(call.Pos(), "%s.%s: GBC WaitGroups only run goroutines with wg.Go(func() { ... }); write the goroutine as go func() { defer %s.Done(); ... }() right after the Add (wg.Done() may also be the literal's last statement or in a literal it defers)", t.srcOf(se.X), se.Sel.Name, t.srcOf(se.X))
		return true
	})
	// defer f.Close() of an *os.File: GBC files close when dropped, so
	// the defer is dropped only where the destructor closes the same file
	// when Go's deferred call would: f an owning local of the function
	// the defer is in. A parameter (or a borrowing local) only borrows
	// the caller's file, and a variable a function literal captures is
	// dropped after the literal returns: their deferred Close stays.
	ast.Inspect(f, func(n ast.Node) bool {
		d, ok := n.(*ast.DeferStmt)
		if !ok || len(d.Call.Args) != 0 {
			return true
		}
		se, ok := unparen(d.Call.Fun).(*ast.SelectorExpr)
		if !ok || se.Sel.Name != "Close" {
			return true
		}
		if p, ok := t.typeOf(se.X).(*types.Pointer); ok {
			if nt, ok := p.Elem().(*types.Named); ok && nt.Obj().Pkg() != nil && nt.Obj().Pkg().Path() == "os" && nt.Obj().Name() == "File" {
				if v := t.varOf(se.X); v != nil && !t.global(v) && t.bodyLocal(v, d) {
					t.replaceNode(d, "")
				}
			}
		}
		return true
	})
	// defer w.Flush() of a *bufio.Writer: the flush moves to every exit
	// (a deferred call would hold w borrowed until the function returns)
	ast.Inspect(f, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch fn := n.(type) {
		case *ast.FuncDecl:
			body = fn.Body
		case *ast.FuncLit:
			body = fn.Body
		}
		if body == nil {
			return true
		}
		for _, st := range body.List {
			d, ok := st.(*ast.DeferStmt)
			if !ok || len(d.Call.Args) != 0 {
				continue
			}
			se, ok := unparen(d.Call.Fun).(*ast.SelectorExpr)
			if !ok || se.Sel.Name != "Flush" || !isStdType(t.typeOf(se.X), "bufio", "Writer") || t.varOf(se.X) == nil {
				continue
			}
			call := t.srcOf(d.Call)
			t.replaceNode(d, "")
			ast.Inspect(body, func(m ast.Node) bool {
				switch r := m.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					if r.Pos() > d.Pos() {
						t.insertAt(r.Pos(), call+"; ")
					}
				}
				return true
			})
			if len(body.List) == 0 {
				continue
			}
			if _, ok := body.List[len(body.List)-1].(*ast.ReturnStmt); !ok {
				t.insertAt(body.Rbrace, t.beforeRbrace(body)+"\t"+call+"\n")
			}
		}
		return true
	})
	// defer g(p) with p a local pointer never written afterwards: a
	// deferred call keeps p borrowed until the function returns (0001
	// §5), so the call moves into a deferred literal, which borrows p
	// only at exit and sees the same value Go evaluated (M40 T7)
	ast.Inspect(f, func(n ast.Node) bool {
		if d, ok := n.(*ast.DeferStmt); ok && (t.deferAtExit(d) || t.deferIfaceAtExit(d) || t.deferMethodAtExit(d)) {
			t.wrapNode(d.Call, "func() { ", " }()", lvClone+2)
		}
		return true
	})
	// a method value of a receiver that is not a variable (crypto.MD5.New,
	// a call's result) whose method takes a copyable receiver by value:
	// the closure owns a copy of the receiver, as Go's does (0066
	// decision 5), so it outlives the temporary
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && t.ownedMethodValue(sel) {
			t.wrapNode(sel, "&", "", lvClone+2)
		}
		return true
	})
	t.genInterfaces(f)
	_ = token.NoPos
}

// ownedMethodValue reports whether sel is a method value x.M, not
// called, of a concrete method with a value receiver whose x is not a
// variable or a field of one (a constant, a call, a literal).
func (t *translator) ownedMethodValue(sel *ast.SelectorExpr) bool {
	s := t.info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal || types.IsInterface(s.Recv()) || t.owningMethodValue(sel) {
		return false // (an escaping one is made owning by genTypes)
	}
	if c, ok := t.parent[sel].(*ast.CallExpr); ok && unparen(c.Fun) == sel {
		return false
	}
	if u, ok := t.parent[sel].(*ast.UnaryExpr); ok && u.Op == token.AND {
		return false
	}
	fn, _ := s.Obj().(*types.Func)
	if fn == nil {
		return false
	}
	if _, ptr := fn.Type().(*types.Signature).Recv().Type().(*types.Pointer); ptr {
		return false
	}
	if _, ptr := s.Recv().(*types.Pointer); ptr {
		return false
	}
	if _, basic := s.Recv().Underlying().(*types.Basic); !basic {
		return false // copyable for certain: numbers, strings, bools
	}
	x := unparen(sel.X)
	if tv, ok := t.info.Types[x]; ok && tv.Value != nil {
		return true
	}
	switch x.(type) {
	case *ast.CallExpr, *ast.CompositeLit, *ast.BasicLit:
		return true
	}
	return false
}

// deferAtExit reports whether "defer g(args)" can run as "defer func()
// { g(args) }()" with Go's meaning: g a package-level function, every
// argument a constant or a variable of the enclosing function that the
// function never assigns, increments or takes the address of (so its
// value at exit is the value at the defer), at least one of them a
// pointer, and the defer not in a loop.
func (t *translator) deferAtExit(d *ast.DeferStmt) bool {
	if len(d.Call.Args) == 0 || d.Call.Ellipsis.IsValid() || t.inLoop(d) || t.deferWraps[d] != nil {
		return false
	}
	var fun *types.Func
	switch fe := unparen(d.Call.Fun).(type) {
	case *ast.Ident:
		fun, _ = t.info.Uses[fe].(*types.Func)
	case *ast.SelectorExpr:
		if x, ok := fe.X.(*ast.Ident); ok {
			if _, pkg := t.info.Uses[x].(*types.PkgName); pkg {
				fun, _ = t.info.Uses[fe.Sel].(*types.Func)
			}
		}
	}
	if fun == nil {
		return false
	}
	var encl ast.Node
	for p := t.parent[d]; p != nil && encl == nil; p = t.parent[p] {
		switch p.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			encl = p
		}
	}
	if encl == nil {
		return false
	}
	ptr := false
	for _, a := range d.Call.Args {
		if tv, ok := t.info.Types[a]; ok && tv.Value != nil {
			continue // a constant
		}
		id, ok := unparen(a).(*ast.Ident)
		if !ok {
			return false
		}
		v, _ := t.info.Uses[id].(*types.Var)
		if !t.unchangedLocal(v, encl) {
			return false
		}
		switch v.Type().Underlying().(type) {
		case *types.Pointer:
			ptr = true
		case *types.Basic:
			// a string or number: only assignment changes it
		default:
			return false
		}
	}
	return ptr
}

// unchangedLocal reports whether v is a variable of the function encl
// that the function never assigns, increments, takes the address of or
// ranges into, so its value at exit is its value at any earlier point.
func (t *translator) unchangedLocal(v *types.Var, encl ast.Node) bool {
	if v == nil || t.global(v) || v.Pos() < encl.Pos() || v.Pos() >= encl.End() {
		return false
	}
	for _, u := range t.uses[v] {
		switch p := t.parent[u].(type) {
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if l == ast.Expr(u) {
					return false
				}
			}
		case *ast.IncDecStmt:
			return false
		case *ast.UnaryExpr:
			if p.Op == token.AND {
				return false
			}
		case *ast.RangeStmt:
			if p.Key == ast.Expr(u) || p.Value == ast.Expr(u) {
				return false
			}
		}
	}
	return true
}

// bodyLocal reports whether v is an owning local declared in the body
// of the function (declaration or literal) n is in: not a parameter or
// result, not a variable of an enclosing function, not a borrow.
func (t *translator) bodyLocal(v *types.Var, n ast.Node) bool {
	var body *ast.BlockStmt
	switch fn := t.enclosingUnit(n).(type) {
	case *ast.FuncDecl:
		body = fn.Body
	case *ast.FuncLit:
		body = fn.Body
	}
	if body == nil || v.Pos() < body.Lbrace || v.Pos() >= body.Rbrace {
		return false
	}
	_, borrowed := t.borrowMode(v)
	return !borrowed
}

// deferIfaceAtExit reports whether "defer x.M()" or "defer x.f.M()",
// M an interface method (GBC cannot defer a call through an interface),
// can run as "defer func() { x.M() }()" with Go's meaning: no arguments
// but constants, x a variable of the enclosing function it never
// changes (so the receiver at exit is the one Go evaluated), the path
// to the receiver only field selections, and the defer not in a loop
// (M34: defer conn.Close() on a net.Conn, defer resp.Body.Close()).
func (t *translator) deferIfaceAtExit(d *ast.DeferStmt) bool {
	if d.Call.Ellipsis.IsValid() || t.inLoop(d) || t.deferWraps[d] != nil {
		return false
	}
	sel, ok := unparen(d.Call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if s := t.info.Selections[sel]; s == nil || s.Kind() != types.MethodVal || !types.IsInterface(s.Recv()) {
		return false
	}
	for _, a := range d.Call.Args {
		if tv, ok := t.info.Types[a]; !ok || tv.Value == nil {
			return false
		}
	}
	x := unparen(sel.X)
	for {
		fs, ok := x.(*ast.SelectorExpr)
		if !ok {
			break
		}
		if s := t.info.Selections[fs]; s == nil || s.Kind() != types.FieldVal {
			return false
		}
		x = unparen(fs.X)
	}
	id, ok := x.(*ast.Ident)
	if !ok {
		return false
	}
	var encl ast.Node
	for p := t.parent[d]; p != nil && encl == nil; p = t.parent[p] {
		switch p.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			encl = p
		}
	}
	if encl == nil {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	return t.unchangedLocal(v, encl)
}

// deferMethodAtExit reports whether "defer x.M(consts)", M a method of
// a concrete type taking a pointer receiver and x a local pointer the
// function never changes, can run as "defer func() { x.M() }()" with
// Go's meaning (the receiver at exit is the pointer Go evaluated), so
// x is borrowed only at exit: defer z.Close() on a *zip.ReadCloser
// followed by a range over z.File (0066 decision 8).
func (t *translator) deferMethodAtExit(d *ast.DeferStmt) bool {
	if d.Call.Ellipsis.IsValid() || t.inLoop(d) || t.deferWraps[d] != nil {
		return false
	}
	sel, ok := unparen(d.Call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	s := t.info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal || types.IsInterface(s.Recv()) {
		return false
	}
	fn, _ := s.Obj().(*types.Func)
	if fn == nil {
		return false
	}
	if _, ptrRecv := fn.Type().(*types.Signature).Recv().Type().(*types.Pointer); !ptrRecv {
		return false
	}
	for _, a := range d.Call.Args {
		if tv, ok := t.info.Types[a]; !ok || tv.Value == nil {
			return false
		}
	}
	id, ok := unparen(sel.X).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || !isPointer(v.Type()) {
		return false
	}
	// an *os.File's Close also on a parameter or on a variable a function
	// literal captures: the file a helper (or the literal) borrows closes
	// when it returns, as in Go (the defer of a file owned by the
	// deferring function is dropped instead, genPatterns)
	fileClose := sel.Sel.Name == "Close" && isStdType(v.Type(), "os", "File")
	if t.isParam(v) && !fileClose {
		return false
	}
	var encl ast.Node
	for p := t.parent[d]; p != nil && encl == nil; p = t.parent[p] {
		switch p.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			if !fileClose || v.Pos() >= p.Pos() && v.Pos() < p.End() {
				encl = p // unchangedLocal checks every use of v
			}
		}
	}
	return encl != nil && t.unchangedLocal(v, encl)
}

// isStdType reports whether ty is pkg.name or *pkg.name.
func isStdType(ty types.Type, pkg, name string) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == pkg && n.Obj().Name() == name
}

// genInterfaces marks interface methods mutating ("M(mut, ...)") when an
// implementation has a mut receiver, and gives their parameters the
// modes the implementations agree on.
func (t *translator) genInterfaces(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		it, ok := n.(*ast.InterfaceType)
		if !ok {
			return true
		}
		for _, m := range it.Methods.List {
			ft, ok := m.Type.(*ast.FuncType)
			if !ok || len(m.Names) != 1 {
				continue
			}
			fn, _ := t.info.Defs[m.Names[0]].(*types.Func)
			if fn == nil {
				continue
			}
			ms := t.ifaceParamModes(fn)
			var parts []string
			changed := false
			if t.ifaceMut[fn] {
				parts = append(parts, "mut")
				changed = true
			}
			k := 0
			for _, fl := range ft.Params.List {
				ty := t.typeOf(fl.Type)
				names := fl.Names
				if len(names) == 0 {
					names = []*ast.Ident{nil}
				}
				for _, nm := range names {
					if sp := t.fnSpecs[fn.Type().(*types.Signature).Params().At(k)]; sp != nil {
						// a func spec (0048)
						txt := t.specType(ty.Underlying().(*types.Signature), sp)
						if nm != nil {
							txt = nm.Name + " " + txt
						}
						parts = append(parts, txt)
						changed = true
						k++
						continue
					}
					md := mOwned
					if k < len(ms) {
						md = ms[k]
					}
					if md != mOwned {
						changed = true
					}
					txt := t.paramType(md, ty)
					if md == mOwned {
						txt = t.srcOf(fl.Type)
					}
					if nm != nil {
						txt = nm.Name + " " + txt
					} else if t.ifaceMut[fn] && md != mOwned {
						txt = "_ " + txt
					}
					parts = append(parts, txt)
					k++
				}
			}
			if changed {
				t.replaceRange(ft.Params.Opening, ft.Params.Closing+1, "("+strings.Join(parts, ", ")+")")
			}
			if d := t.ifaceResultRef(m); d != nil {
				t.genIfaceResultRef(*d, ft)
			}
		}
		return true
	})
}

// genIfaceResultRef rewrites the pointer and slice results of an
// interface method marked //gbc:result ref as shared borrows of the
// receiver: ref[T] and view[T] (elided to the receiver, as a method's
// borrowed result is).
func (t *translator) genIfaceResultRef(d directive.Directive, ft *ast.FuncType) {
	n := 0
	for _, fl := range ft.Results.List {
		ty := t.typeOf(fl.Type)
		md := mOwned
		switch ty.Underlying().(type) {
		case *types.Pointer:
			md = mRef
		case *types.Slice:
			md = mView
		default:
			continue
		}
		n++
		t.replaceRange(fl.Type.Pos(), fl.Type.End(), t.paramType(md, ty))
	}
	if n == 0 {
		t.dirErrorf(d, "the method has no pointer or slice result: a result can only borrow through one")
	}
}
