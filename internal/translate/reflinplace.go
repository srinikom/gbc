package translate

import (
	"sort"

	"go/ast"
	"go/token"
	"go/types"
)

// "In place or new" Values (docs/design/0075-reflect-build-then-store.md
// decision 3 (B); M92 T4): mapstructure's decodeSlice, decodePtr and
// decodeArray write
//
//	valSlice := val
//	if valSlice.IsNil() || zero {
//		valSlice = reflect.MakeSlice(t, n, n)
//	}
//	... fill valSlice ...
//	val.Set(valSlice)
//
// Within one function, a local Value variable declared from the store's
// target variable and otherwise assigned only constructors gets an
// anchor (declared before it, nil until a constructor runs) and a flag:
// where Go assigns the target the variable reborrows it, where Go
// assigns a constructor it is a MutValue of the anchor and the flag is
// set. The store becomes if flag { x := v.Take(); val.Set(x) }; the Go
// self-assignment, a no-op, is not emitted. The variable borrows either
// the target or the anchor on each path (B-I5); the borrow checker
// checks the result. Passing the variable and its target to one
// function (mapstructure's decodeMap) is reported.

// reflInPlace is a planned in-place-or-new variable.
type reflInPlace struct {
	v, target *types.Var
	decl      ast.Stmt          // v := target (or var v = target)
	ctors     []*ast.AssignStmt // v = constructor
	store     *ast.CallExpr     // target.Set(v)
	stmt      ast.Stmt          // the store's statement
	anchor    string            // names, chosen when emitted
	flag      string
}

// reflInPlaceCtor returns the constructor call of an in-place-or-new
// assignment's right side: reflect.New(t), reflect.New(t).Elem(),
// reflect.Indirect(reflect.New(t)), MakeSlice, MakeMap,
// MakeMapWithSize (not Zero: Go cannot fill it), or nil.
func (t *translator) reflInPlaceCtor(e ast.Expr) *ast.CallExpr {
	c, ok := unparen(e).(*ast.CallExpr)
	if !ok {
		return nil
	}
	if recv, name := t.reflMethod(c); recv != nil && name == "Elem" && len(c.Args) == 0 {
		if in, ok := unparen(recv).(*ast.CallExpr); ok && t.reflFunc(in) == "New" {
			return in
		}
		return nil
	}
	if t.reflFunc(c) == "Indirect" && len(c.Args) == 1 {
		if in, ok := unparen(c.Args[0]).(*ast.CallExpr); ok && t.reflFunc(in) == "New" {
			return in
		}
		return nil
	}
	switch t.reflFunc(c) {
	case "New", "MakeSlice", "MakeMap", "MakeMapWithSize":
		return c
	}
	return nil
}

// planReflInPlace finds the in-place-or-new variables of mutable groups
// (mutable reports whether a variable's group is set), reporting the
// variable passed with its target to a function.
func (t *translator) planReflInPlace(mutable func(*types.Var) bool) {
	type asg struct {
		stmt ast.Stmt
		rhs  ast.Expr // nil: not a 1:1 assignment
		def  bool     // the declaration
	}
	assigns := map[*types.Var][]asg{}
	var vars []*types.Var
	params := map[*types.Var]bool{}
	add := func(v *types.Var, a asg) {
		if v == nil || !isReflectValue(v.Type()) {
			return
		}
		if _, ok := assigns[v]; !ok {
			vars = append(vars, v)
		}
		assigns[v] = append(assigns[v], a)
	}
	var sets []*ast.CallExpr  // target.Set(v) with both variables
	var calls []*ast.CallExpr // calls of translated functions
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Field:
				for _, id := range n.Names {
					if v, ok := t.info.Defs[id].(*types.Var); ok {
						params[v] = true
					}
				}
			case *ast.AssignStmt:
				if t.rb.selfApp[n] {
					return true // x = reflect.Append(x, e): in place
				}
				for i, l := range n.Lhs {
					a := asg{stmt: n, def: n.Tok == token.DEFINE}
					if id, ok := l.(*ast.Ident); ok && n.Tok == token.DEFINE && t.info.Defs[id] == nil {
						continue // redeclared in :=: an assignment below
					}
					if len(n.Lhs) == len(n.Rhs) {
						a.rhs = n.Rhs[i]
					}
					add(t.reflVarOf(l), a)
				}
			case *ast.DeclStmt:
				if gd, ok := n.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
					for _, sp := range gd.Specs {
						vs := sp.(*ast.ValueSpec)
						for i, id := range vs.Names {
							a := asg{stmt: n, def: true}
							if len(vs.Values) == len(vs.Names) && len(gd.Specs) == 1 && len(vs.Names) == 1 {
								a.rhs = vs.Values[i]
							}
							v, _ := t.info.Defs[id].(*types.Var)
							add(v, a)
						}
					}
				}
			case *ast.RangeStmt:
				for _, x := range []ast.Expr{n.Key, n.Value} {
					if x != nil {
						add(t.reflVarOf(x), asg{stmt: n})
					}
				}
			case *ast.CallExpr:
				if recv, name := t.reflMethod(n); recv != nil && name == "Set" && len(n.Args) == 1 {
					sets = append(sets, n)
				}
				if fn := t.calleeFunc(n); fn != nil && t.funcs[fn] != nil {
					calls = append(calls, n)
				}
			}
			return true
		})
	}
	identVar := func(e ast.Expr) *types.Var {
		if id, ok := unparen(e).(*ast.Ident); ok {
			v, _ := t.info.Uses[id].(*types.Var)
			return v
		}
		return nil
	}
	for _, v := range vars {
		if params[v] || !mutable(v) {
			continue
		}
		as := assigns[v]
		if len(as) < 2 || !as[0].def || as[0].rhs == nil {
			continue
		}
		if _, ok := as[0].stmt.(*ast.AssignStmt); !ok {
			continue // var v = target: not reborrowed when emitted
		}
		target := identVar(as[0].rhs)
		if target == nil || target == v || !isReflectValue(target.Type()) {
			continue
		}
		ip := &reflInPlace{v: v, target: target, decl: as[0].stmt}
		for _, a := range as[1:] {
			st, ok := a.stmt.(*ast.AssignStmt)
			if !ok || a.rhs == nil || st.Tok != token.ASSIGN || len(st.Lhs) != 1 || t.reflInPlaceCtor(a.rhs) == nil {
				ip = nil
				break
			}
			ip.ctors = append(ip.ctors, st)
		}
		if ip == nil {
			continue
		}
		// the target is not assigned after v is declared
		if ta := assigns[target]; len(ta) > 1 || (len(ta) == 1 && !ta[0].def) {
			continue
		}
		// passed with its target to one function: decodeMap (0075
		// decision 3: across functions stays reported)
		reported := false
		for _, c := range calls {
			hasV, hasT := false, false
			for _, a := range c.Args {
				switch identVar(a) {
				case v:
					hasV = true
				case target:
					hasT = true
				}
			}
			if hasV && hasT && !reported {
				reported = true
				t.errorf(c.Pos(), "%s and %s may be the same reflect.Value: GBC cannot pass two settable Values of one place to a function (docs/design/0075-reflect-build-then-store.md decision 3)", target.Name(), v.Name())
			}
		}
		if reported {
			continue
		}
		var stores []*ast.CallExpr
		for _, s := range sets {
			recv, _ := t.reflMethod(s)
			if identVar(recv) == target && identVar(s.Args[0]) == v {
				stores = append(stores, s)
			}
		}
		if len(stores) != 1 {
			continue
		}
		ip.store = stores[0]
		es, ok := t.parent[ip.store].(*ast.ExprStmt)
		if !ok || t.parent[es] != t.parent[ip.decl] {
			continue // the store is in the declaration's block
		}
		ip.stmt = es
		// the constructors come between the declaration and the store
		for _, c := range ip.ctors {
			if c.Pos() < ip.decl.End() || c.End() > es.Pos() {
				ip = nil
				break
			}
		}
		if ip == nil {
			continue
		}
		t.rb.inPlace[v] = ip
		t.rb.ipStore[ip.store] = ip
		for _, c := range ip.ctors {
			t.rb.ipCtor[t.reflInPlaceCtor(c.Rhs[0])] = ip
		}
		t.reflInPlaceUses(ip)
	}
}

// reflInPlaceUses reports a use of an in-place-or-new variable after
// its store: GBC moved a new value into the target (Go shares it).
func (t *translator) reflInPlaceUses(ip *reflInPlace) {
	var body ast.Node
	for p := t.parent[ip.stmt]; p != nil; p = t.parent[p] {
		if fl, ok := p.(*ast.FuncLit); ok {
			body = fl.Body
			break
		}
		if fd, ok := p.(*ast.FuncDecl); ok {
			body = fd.Body
			break
		}
	}
	if body == nil {
		return
	}
	var bad *ast.Ident
	ast.Inspect(body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && bad == nil && id.Pos() > ip.stmt.End() && t.info.Uses[id] == ip.v {
			bad = id
		}
		return bad == nil
	})
	if bad != nil {
		t.errorf(bad.Pos(), "%s is used after it was stored into %s by Set (line %d): when %s holds a new value GBC moves it into %s, where Go shares it; finish filling it before storing it (docs/design/0075-reflect-build-then-store.md decision 3)", bad.Name, ip.target.Name(), t.fset.Position(ip.store.Pos()).Line, bad.Name, ip.target.Name())
	}
}

// lineIndent is the indentation of the line pos is on.
func (t *translator) lineIndent(pos token.Pos) string {
	src := t.srcs[t.fileIndex(pos)]
	lo := t.off(pos)
	for lo > 0 && src[lo-1] != '\n' {
		lo--
	}
	ind := ""
	for i := lo; i < len(src) && (src[i] == ' ' || src[i] == '\t'); i++ {
		ind += string(src[i])
	}
	return ind
}

// genReflInPlace writes file f's in-place-or-new variables.
func (t *translator) genReflInPlace(f *ast.File) {
	var list []*reflInPlace
	for _, ip := range t.rb.inPlace {
		if t.fileIndex(ip.decl.Pos()) == t.fileIndex(f.Pos()) {
			list = append(list, ip)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].decl.Pos() < list[j].decl.Pos() })
	for _, ip := range list {
		ip.anchor, ip.flag = t.newTemp(), t.newTemp()
		pkg := "reflect"
		if c := t.reflInPlaceCtor(ip.ctors[0].Rhs[0]); c != nil {
			pkg = t.srcOf(unparen(c.Fun).(*ast.SelectorExpr).X)
		}
		ind := t.lineIndent(ip.decl.Pos())
		t.insertAt(ip.decl.Pos(), "var "+ip.anchor+" any\n"+ind+ip.flag+" := false\n"+ind)
		for _, as := range ip.ctors {
			c := t.reflInPlaceCtor(as.Rhs[0])
			post := "))"
			if t.reflFunc(c) != "New" || unparen(as.Rhs[0]) != ast.Expr(c) {
				post += ".Elem()" // the value, not New's pointer view
			}
			cind := t.lineIndent(as.Pos())
			t.replaceRange(as.Pos(), c.Pos(), ip.anchor+" = ")
			t.replaceRange(c.End(), as.End(), "\n"+cind+ip.v.Name()+" = "+pkg+".MutValueOf(mut("+ip.anchor+post+"\n"+cind+ip.flag+" = true")
		}
		sind := t.lineIndent(ip.stmt.Pos())
		x := t.newTemp()
		t.replaceNode(ip.store.Args[0], x)
		t.insertAt(ip.stmt.Pos(), "if "+ip.flag+" {\n"+sind+"\t"+x+" := "+ip.v.Name()+".Take()\n"+sind+"\t")
		t.insertAt(ip.stmt.End(), "\n"+sind+"}")
	}
}
