package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Once-guarded fields (docs/design/0072-translator-corpus-gaps-4.md
// decision 1b). A sync.Once field o whose Do functions write fields of
// the struct holding it (Go's lazily built values, x/mod's lazyregexp):
// the fields written there form o's group, which moves into a struct
// held by a once[G] cell in place of o:
//
//	type Regexp struct {          type Regexp struct {
//		str  string                   once once[RegexpOnce]
//		once sync.Once            }
//		rx   *regexp.Regexp       type RegexpOnce struct {
//	}                                 str string
//	                                  rx  *regexp.Regexp
//	                              }
//
// The Do functions (a function literal, or a method value on the same
// receiver, r.once.Do(r.build)) get the group as a mut[G] parameter and
// write it there; anywhere else the group is only read, through
// r.once.Get() (a ref[G] after Do's done word), and only where a Do on
// the same variable dominates the read: a statement before it in an
// enclosing block, or a call of a method whose body starts with that
// Do (sumdb's c.init()). Writes outside the Do functions are rejected,
// except in the composite literal that builds the value; so are reads
// before Do, goroutines started in a Do function and a Do function that
// calls the same Once's Do again (Go deadlocks).
//
// A read not dominated by a Do (decision 1c: errgroup's g.err after
// g.wg.Wait()) of a field no composite literal sets goes through
// r.once.Peek(): the group once Do finished (an acquire load of the
// done word), T's zero value before, so it reads the zero value Go's
// field has until Do writes it, never the cell while Do runs. It is
// accepted only where its value is used, not borrowed past the
// statement (bound only as a boolean, number or string), and outside
// the functions a Do function calls (they run
// before Do returns, when Go reads what it wrote so far).

type oncePlan struct {
	o       *types.Var // the sync.Once field
	strct   *types.TypeName
	sites   []*onceSite
	group   []*types.Var
	gset    map[*types.Var]bool
	tname   string
	methods map[*types.Func]*onceMethod // methods passed to Do as values
	// doMethods: methods whose body starts with a Do of o on their
	// receiver; a call of one dominates like the Do itself
	doMethods map[*types.Func]bool
	// litSet: group fields a composite literal sets (not zero before
	// Do, decision 1c); fromDo: functions a Do function calls
	// (transitively), which may run before Do returns
	litSet map[*types.Var]bool
	fromDo map[*ast.FuncDecl]bool
	// helpers: methods a Do function calls that use the group on their
	// receiver (M94 T24): they get it as a ref[G] parameter
	helpers    map[*types.Func]*onceMethod
	helperList []*onceMethod
}

type onceSite struct {
	call  *ast.CallExpr
	recv  *ast.Ident // X in X.o.Do(F)
	rv    *types.Var
	lit   *ast.FuncLit
	mv    *ast.SelectorExpr // X.m
	guard string            // the literal's parameter
}

type onceMethod struct {
	fd    *ast.FuncDecl
	recv  *types.Var
	guard string
}

// onceRegion is a Do function's body and the variable whose fields it
// writes through the group parameter.
type onceRegion struct {
	body   *ast.BlockStmt
	recv   *types.Var
	guard  string
	shared bool // a helper's: the group is a ref[G]
}

// onceDoCall decodes X.o.Do(F) with o a sync.Once field: the field and
// the selector X.o.
func (t *translator) onceDoCall(call *ast.CallExpr) (*types.Var, *ast.SelectorExpr) {
	se, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || se.Sel.Name != "Do" || len(call.Args) != 1 || !isSyncType(t.typeOf(se.X), "Once") {
		return nil, nil
	}
	x, ok := unparen(se.X).(*ast.SelectorExpr)
	if !ok {
		return nil, nil
	}
	sel := t.info.Selections[x]
	if sel == nil || sel.Kind() != types.FieldVal {
		return nil, nil
	}
	v, _ := sel.Obj().(*types.Var)
	return v, x
}

// structOfField finds the struct type declaring field fv in the
// translated files.
func (t *translator) structOfField(fv *types.Var) *types.TypeName {
	var tn *types.TypeName
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok || tn != nil {
				return tn == nil
			}
			if st, ok := ts.Type.(*ast.StructType); ok {
				for _, fl := range st.Fields.List {
					for _, nm := range fl.Names {
						if t.info.Defs[nm] == fv {
							tn, _ = t.info.Defs[ts.Name].(*types.TypeName)
						}
					}
				}
			}
			return true
		})
	}
	return tn
}

// planOnceFields finds the Once fields whose Do functions write fields
// and plans their groups (after planMutexes: mutex-guarded fields stay
// with their mutex).
func (t *translator) planOnceFields() {
	t.onces = map[*types.Var]*oncePlan{}
	t.onceGroup = map[*types.Var]*oncePlan{}
	t.oncePeeks = map[token.Pos]string{}
	var order []*oncePlan
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			o, x := t.onceDoCall(call)
			if o == nil {
				return true
			}
			p := t.onces[o]
			if p == nil {
				p = &oncePlan{o: o, gset: map[*types.Var]bool{}, methods: map[*types.Func]*onceMethod{}, doMethods: map[*types.Func]bool{}}
				p.strct = t.structOfField(o)
				if p.strct == nil {
					return true
				}
				t.onces[o] = p
				order = append(order, p)
			}
			s := &onceSite{call: call}
			s.recv, _ = unparen(x.X).(*ast.Ident)
			if s.recv != nil {
				s.rv, _ = t.info.Uses[s.recv].(*types.Var)
			}
			switch a := unparen(call.Args[0]).(type) {
			case *ast.FuncLit:
				s.lit = a
			case *ast.SelectorExpr:
				if sel := t.info.Selections[a]; sel != nil && sel.Kind() == types.MethodVal && s.rv != nil && t.isVarExpr(a.X, s.rv) {
					if fn, _ := sel.Obj().(*types.Func); fn != nil && t.funcs[fn] != nil && t.recvVar(t.funcs[fn]) != nil {
						s.mv = a
						if p.methods[fn] == nil {
							fd := t.funcs[fn]
							p.methods[fn] = &onceMethod{fd: fd, recv: t.recvVar(fd)}
						}
					}
				}
			}
			p.sites = append(p.sites, s)
			return true
		})
	}
	for _, p := range order {
		t.planOnceGroup(p)
	}
	// register the groups last: placeEffect reads them as shared
	for _, p := range order {
		if len(p.group) == 0 {
			delete(t.onces, p.o)
			continue
		}
		for _, v := range p.group {
			t.onceGroup[v] = p
		}
	}
	for _, p := range order {
		if len(p.group) > 0 {
			t.planOnceHelpers(p)
		}
	}
	t.onceMuts = map[onceMutKey]*oncePlan{}
	for _, p := range order {
		if len(p.group) > 0 {
			t.planOnceMuts(p)
		}
	}
	t.planOnceIfaceResults()
}

// onceMutKey is a function and the variable through which it writes a
// once group outside Do.
type onceMutKey struct {
	fd *ast.FuncDecl
	v  *types.Var
}

// planOnceMuts finds the writes of p's group outside its Do functions
// (decision 1d, sumdb's SetTileHeight: c.tileHeight = h): a write
// x.f = ... in a declared function, not inside a function literal, with
// x a variable, makes every access of the group through x in that
// function x.o.GetMut().f, an exclusive borrow of the cell that the
// checker allows only through a mut borrow of x's value, so no Do can
// be running and no reader holds the field. Such a field is not zero
// before Do, so it is never read through Peek (as a field a literal
// sets). Writes in functions a Do function calls, and in literals, keep
// the error.
func (t *translator) planOnceMuts(p *oncePlan) {
	inRegion := map[*ast.BlockStmt]bool{}
	for _, r := range p.regions() {
		inRegion[r.body] = true
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || fd.Body == nil || inRegion[fd.Body] || p.fromDo[fd] {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if _, lit := n.(*ast.FuncLit); lit {
				return false
			}
			se, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			fv, _ := t.info.Uses[se.Sel].(*types.Var)
			if !p.gset[fv] {
				return true
			}
			if sel := t.info.Selections[se]; sel == nil || sel.Kind() != types.FieldVal {
				return true
			}
			id, _ := unparen(se.X).(*ast.Ident)
			if id == nil {
				return true
			}
			v, _ := t.info.Uses[id].(*types.Var)
			if v == nil || t.global(v) || t.onceRegionAt(p, se.Pos(), v) != nil || !t.placeEffectRaw(se) {
				return true
			}
			t.onceMuts[onceMutKey{fd, v}] = p
			p.litSet[fv] = true
			return true
		})
	}
}

// onceMutAccess reports whether se, an access of a once group field,
// goes through GetMut (planOnceMuts).
func (t *translator) onceMutAccess(se *ast.SelectorExpr) bool {
	if len(t.onceMuts) == 0 {
		return false
	}
	id, _ := unparen(se.X).(*ast.Ident)
	if id == nil {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	fd := t.enclosingFunc(se)
	if v == nil || fd == nil || t.insideFuncLit(se, fd) {
		return false
	}
	return t.onceMuts[onceMutKey{fd, v}] != nil
}

// regions returns the Do functions of p: literal bodies with their
// site's variable, method bodies with their receiver.
func (p *oncePlan) regions() []onceRegion {
	var out []onceRegion
	for _, s := range p.sites {
		if s.lit != nil && s.rv != nil {
			out = append(out, onceRegion{body: s.lit.Body, recv: s.rv, guard: s.guard})
		}
	}
	var ms []*onceMethod
	for _, m := range p.methods {
		ms = append(ms, m)
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].fd.Pos() < ms[j].fd.Pos() })
	for _, m := range ms {
		out = append(out, onceRegion{body: m.fd.Body, recv: m.recv, guard: m.guard})
	}
	return out
}

// regionAt returns the Do function of p containing pos whose variable v
// is, or nil.
func (t *translator) onceRegionAt(p *oncePlan, pos token.Pos, v *types.Var) *onceRegion {
	for _, r := range p.regions() {
		if r.recv == v && r.body.Pos() <= pos && pos < r.body.End() {
			return &r
		}
	}
	for _, h := range p.helperList {
		if h.recv == v && h.fd.Body.Pos() <= pos && pos < h.fd.Body.End() {
			return &onceRegion{body: h.fd.Body, recv: h.recv, guard: h.guard, shared: true}
		}
	}
	return nil
}

func (t *translator) planOnceGroup(p *oncePlan) {
	st, ok := p.strct.Type().Underlying().(*types.Struct)
	if !ok {
		return
	}
	isWrite := func(se *ast.SelectorExpr) bool {
		return t.placeEffect(se, se.Sel)&(effMut|effLocal|effReassign|effEscape) != 0
	}
	cand := func(fv *types.Var) bool {
		if fv == p.o || t.guardedBy[fv] != nil || t.onceGroup[fv] != nil {
			return false
		}
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i) == fv {
				return !isSyncType(fv.Type(), "Once", "Mutex", "RWMutex", "WaitGroup")
			}
		}
		return false
	}
	written := map[*types.Var]bool{}
	for _, r := range p.regions() {
		ast.Inspect(r.body, func(n ast.Node) bool {
			se, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			fv, _ := t.info.Uses[se.Sel].(*types.Var)
			if fv != nil && cand(fv) && t.isVarExpr(se.X, r.recv) && isWrite(se) {
				written[fv] = true
			}
			return true
		})
	}
	for i := 0; i < st.NumFields(); i++ {
		if fv := st.Field(i); written[fv] {
			p.group = append(p.group, fv)
			p.gset[fv] = true
		}
	}
	if len(p.group) == 0 {
		return
	}
	p.tname = t.freshTypeName(p.strct.Name() + upperFirst(p.o.Name()))
	for _, s := range p.sites {
		if s.recv == nil || s.rv == nil {
			t.errorf(s.call.Pos(), "%s.Do sets fields of the value holding %s: call it on a variable (x.%s.Do(...))", t.srcOf(s.call.Fun.(*ast.SelectorExpr).X), p.o.Name(), p.o.Name())
			continue
		}
		if t.effects(s.rv)&effReassign != 0 {
			t.errorf(s.call.Pos(), "%s.%s.Do sets fields of %s, which this function reassigns: give the value its own variable", s.recv.Name, p.o.Name(), s.recv.Name)
		}
		if s.lit != nil {
			s.guard = t.freshName(s.lit, "g")
		} else if s.mv == nil {
			t.errorf(s.call.Args[0].Pos(), "%s.%s.Do sets fields of %s: pass a function literal or a method value on %s (%s.m)", s.recv.Name, p.o.Name(), s.recv.Name, s.recv.Name, s.recv.Name)
		}
	}
	for _, m := range p.methods {
		m.guard = t.freshName(m.fd, "g")
	}
	// doMethods: methods starting with a Do of o on their receiver
	for fn, fd := range t.funcs {
		rv := t.recvVar(fd)
		if rv == nil || fd.Body == nil || len(fd.Body.List) == 0 || !t.recvOf(fn, p.strct) {
			continue
		}
		if es, ok := fd.Body.List[0].(*ast.ExprStmt); ok {
			if call, ok := unparen(es.X).(*ast.CallExpr); ok && t.isOnceDo(p, call, rv) {
				p.doMethods[fn] = true
			}
		}
	}
	p.litSet = map[*types.Var]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if nt, ok := t.typeOf(cl).(*types.Named); !ok || nt.Obj() != p.strct {
				return true
			}
			for _, el := range cl.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok {
					for _, v := range p.group {
						p.litSet[v] = true
					}
					break
				}
				if id, ok := kv.Key.(*ast.Ident); ok {
					if fv, _ := t.info.Uses[id].(*types.Var); p.gset[fv] {
						p.litSet[fv] = true
					}
				}
			}
			return true
		})
	}
	p.fromDo = map[*ast.FuncDecl]bool{}
	var work []ast.Node
	for _, r := range p.regions() {
		work = append(work, r.body)
	}
	for len(work) > 0 {
		n := work[0]
		work = work[1:]
		ast.Inspect(n, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if fn := t.calleeFunc(call); fn != nil {
					if fd := t.funcs[fn]; fd != nil && fd.Body != nil && !p.fromDo[fd] {
						p.fromDo[fd] = true
						work = append(work, fd.Body)
					}
				}
			}
			return true
		})
	}
	t.checkOnceFuncs(p)
}

// oncePeekUse reports whether the read se of a group field is used
// within its statement (decision 1c): not addressed, not a method
// value, and not bound, returned, stored, sent or passed to a go or
// defer call unless it is a boolean, number or string, since GBC may
// keep anything else as a borrow of the value Peek returns past the
// statement (a borrow held across a later Do, or a pointer through
// which Go would see Do's writes).
func (t *translator) oncePeekUse(se *ast.SelectorExpr) bool {
	var cur ast.Expr = se
	for {
		switch p := t.parent[cur].(type) {
		case *ast.ParenExpr:
			cur = p
			continue
		case *ast.SelectorExpr:
			if sel := t.info.Selections[p]; sel != nil && sel.Kind() == types.MethodVal {
				call, ok := t.parent[p].(*ast.CallExpr)
				if !ok || unparen(call.Fun) != ast.Expr(p) {
					return false // a method value bound to the field
				}
				cur = call
				continue
			}
			cur = p
			continue
		case *ast.IndexExpr:
			if p.X != cur {
				return true // an index: a value
			}
			cur = p
			continue
		case *ast.StarExpr, *ast.TypeAssertExpr:
			cur = p.(ast.Expr)
			continue
		case *ast.SliceExpr:
			if p.X != cur {
				return true
			}
			if _, ok := t.typeOf(cur).Underlying().(*types.Array); ok {
				return false // slicing the field's array: its address
			}
			cur = p
			continue
		case *ast.UnaryExpr:
			if p.Op == token.AND {
				return false
			}
			return true
		case *ast.BinaryExpr:
			return true
		case *ast.CallExpr:
			if unparen(p.Fun) != cur && !onceBorrowType(t.typeOf(cur)) {
				return true // a boolean, number or string argument: a value
			}
			switch t.parent[p].(type) {
			case *ast.GoStmt, *ast.DeferStmt:
				if onceBorrowType(t.typeOf(cur)) {
					return false // kept until the deferred call or the goroutine runs
				}
			}
			cur = p // an argument or the called func: the result follows
			continue
		case *ast.ExprStmt, *ast.IfStmt, *ast.SwitchStmt, *ast.ForStmt, *ast.CaseClause, *ast.IncDecStmt:
			return true
		}
		break
	}
	return !onceBorrowType(t.typeOf(cur))
}

// onceBorrowType reports whether a value of Go type ty read through a
// shared reference may be kept as a borrow of it in GBC: anything but
// a boolean, number or string (which are copied or cloned; an
// interface, struct or pointer read into a variable becomes a
// reference to it).
func onceBorrowType(ty types.Type) bool {
	if ty == nil {
		return false
	}
	if tu, ok := ty.(*types.Tuple); ok {
		for i := 0; i < tu.Len(); i++ {
			if onceBorrowType(tu.At(i).Type()) {
				return true
			}
		}
		return false
	}
	b, ok := ty.Underlying().(*types.Basic)
	return !ok || b.Kind() == types.UnsafePointer
}

// recvOf reports whether method fn has a receiver of type tn or *tn.
func (t *translator) recvOf(fn *types.Func, tn *types.TypeName) bool {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return false
	}
	ty := sig.Recv().Type()
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj() == tn
}

// isOnceDo reports whether call is v.o.Do(...) of plan p.
func (t *translator) isOnceDo(p *oncePlan, call *ast.CallExpr, v *types.Var) bool {
	o, x := t.onceDoCall(call)
	return o == p.o && t.isVarExpr(x.X, v)
}

// checkOnceFuncs reports misuse of the Do functions of p: methods used
// otherwise than as Do's function, goroutines started in them, and Do
// called again from them.
func (t *translator) checkOnceFuncs(p *oncePlan) {
	sitesMv := map[*ast.SelectorExpr]bool{}
	for _, s := range p.sites {
		if s.mv != nil {
			sitesMv[s.mv] = true
		}
	}
	callsDo := t.onceCallsDo(p)
	for fn, m := range p.methods {
		for _, f := range t.files {
			ast.Inspect(f, func(n ast.Node) bool {
				se, ok := n.(*ast.SelectorExpr)
				if ok && t.info.Uses[se.Sel] == fn && !sitesMv[se] {
					t.errorf(se.Pos(), "%s writes %s, which %s.Do sets once: use it only as the function passed to %s.Do", t.srcOf(se), t.groupNames(p, m.fd.Body, m.recv), p.o.Name(), p.o.Name())
				}
				return true
			})
		}
	}
	for _, r := range p.regions() {
		r := r
		ast.Inspect(r.body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt:
				t.errorf(x.Pos(), "a goroutine started in the function passed to %s.%s.Do: the function writes the values Do sets once, which no other goroutine may reach before Do returns", r.recv.Name(), p.o.Name())
			case *ast.CallExpr:
				if o, _ := t.onceDoCall(x); o == p.o {
					t.errorf(x.Pos(), "%s called from the function passed to %s.%s.Do: Do waits for its own function to return (Go deadlocks)", t.srcOf(x.Fun), r.recv.Name(), p.o.Name())
				} else if se, ok := unparen(x.Fun).(*ast.SelectorExpr); ok && t.isVarExpr(se.X, r.recv) && callsDo[t.calleeFunc(x)] {
					t.errorf(x.Pos(), "%s calls %s.%s.Do, from the function passed to %s.%s.Do: Do waits for its own function to return (Go deadlocks)", t.srcOf(x.Fun), r.recv.Name(), p.o.Name(), r.recv.Name(), p.o.Name())
				}
			}
			return true
		})
	}
}

// groupNames lists the group fields written in body through v.
func (t *translator) groupNames(p *oncePlan, body ast.Node, v *types.Var) string {
	var names []string
	seen := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		if se, ok := n.(*ast.SelectorExpr); ok {
			if fv, _ := t.info.Uses[se.Sel].(*types.Var); p.gset[fv] && t.isVarExpr(se.X, v) && !seen[se.Sel.Name] {
				seen[se.Sel.Name] = true
				names = append(names, v.Name()+"."+se.Sel.Name)
			}
		}
		return true
	})
	if len(names) == 0 {
		return "fields"
	}
	return strings.Join(names, ", ")
}

// onceDominated reports whether n runs only after a Do of p on v: a
// statement before it, in a block enclosing it, calls v.o.Do(...) or a
// method of p.doMethods on v (unconditionally), or the initializer or
// condition of an enclosing if, switch or for statement does.
func (t *translator) onceDominated(p *oncePlan, n ast.Node, v *types.Var) bool {
	if fd := t.enclosingFunc(n); fd == nil || hasGoto(fd) {
		return false
	}
	if t.effects(v)&effReassign != 0 {
		return false
	}
	cur := n
	for par := t.parent[n]; par != nil; cur, par = par, t.parent[par] {
		var list []ast.Stmt
		switch b := par.(type) {
		case *ast.FuncDecl:
			return false
		case *ast.BlockStmt:
			list = b.List
		case *ast.CaseClause:
			list = b.Body
		case *ast.CommClause:
			list = b.Body
		case *ast.IfStmt:
			if cur != ast.Node(b.Init) && t.stmtDoes(p, b.Init, v) {
				return true
			}
			if cur != ast.Node(b.Init) && cur != ast.Node(b.Cond) && t.exprDoes(p, b.Cond, v) {
				return true
			}
		case *ast.SwitchStmt:
			if cur != ast.Node(b.Init) && t.stmtDoes(p, b.Init, v) {
				return true
			}
		case *ast.TypeSwitchStmt:
			if cur != ast.Node(b.Init) && t.stmtDoes(p, b.Init, v) {
				return true
			}
		case *ast.ForStmt:
			if cur != ast.Node(b.Init) && t.stmtDoes(p, b.Init, v) {
				return true
			}
		}
		for _, st := range list {
			if ast.Node(st) == cur {
				break
			}
			if t.stmtDoes(p, st, v) {
				return true
			}
		}
	}
	return false
}

// stmtDoes reports whether st always calls a Do of p on v (when it
// completes normally).
func (t *translator) stmtDoes(p *oncePlan, st ast.Stmt, v *types.Var) bool {
	switch s := st.(type) {
	case nil:
		return false
	case *ast.ExprStmt:
		return t.exprDoes(p, s.X, v)
	case *ast.AssignStmt:
		for _, e := range s.Rhs {
			if t.exprDoes(p, e, v) {
				return true
			}
		}
	case *ast.DeclStmt:
		if gd, ok := s.Decl.(*ast.GenDecl); ok {
			for _, sp := range gd.Specs {
				if vs, ok := sp.(*ast.ValueSpec); ok {
					for _, e := range vs.Values {
						if t.exprDoes(p, e, v) {
							return true
						}
					}
				}
			}
		}
	case *ast.IfStmt:
		return t.stmtDoes(p, s.Init, v) || t.exprDoes(p, s.Cond, v)
	case *ast.SwitchStmt:
		return t.stmtDoes(p, s.Init, v) || s.Tag != nil && t.exprDoes(p, s.Tag, v)
	case *ast.LabeledStmt:
		return t.stmtDoes(p, s.Stmt, v)
	case *ast.BlockStmt:
		for _, x := range s.List {
			if t.stmtDoes(p, x, v) {
				return true
			}
		}
	}
	return false
}

// exprDoes reports whether evaluating e always calls a Do of p on v:
// not inside a function literal or the right operand of && or ||.
func (t *translator) exprDoes(p *oncePlan, e ast.Expr, v *types.Var) bool {
	found := false
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				ast.Inspect(x.X, visit)
				return false
			}
		case *ast.CallExpr:
			if t.isOnceDo(p, x, v) {
				found = true
				return false
			}
			if se, ok := unparen(x.Fun).(*ast.SelectorExpr); ok && t.isVarExpr(se.X, v) && p.doMethods[t.calleeFunc(x)] {
				found = true
				return false
			}
		}
		return true
	}
	if e != nil {
		ast.Inspect(e, visit)
	}
	return found
}

// laterDo reports whether a Do of p on v follows pos in fd.
func (t *translator) laterDo(p *oncePlan, fd *ast.FuncDecl, pos token.Pos, v *types.Var) bool {
	found := false
	ast.Inspect(fd, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && call.Pos() > pos && t.exprDoes(p, call, v) {
			found = true
		}
		return !found
	})
	return found
}

// onceResult reports whether method fd returns, in each of its pointer
// and slice results, data of a field a Once's Do sets on its receiver
// (lazyregexp's return r.rx after r.once.Do): such a result borrows
// the receiver, as with //gbc:result borrows(r), since the group is
// only reached through Get's reference.
func (t *translator) onceResult(fd *ast.FuncDecl) bool {
	if len(t.onceGroup) == 0 || fd.Body == nil || fd.Type.Results == nil {
		return false
	}
	rv := t.recvVar(fd)
	if rv == nil {
		return false
	}
	if _, ok := rv.Type().(*types.Pointer); !ok {
		return false
	}
	fn, _ := t.info.Defs[fd.Name].(*types.Func)
	if fn == nil {
		return false
	}
	sig := fn.Type().(*types.Signature)
	var idx []int
	for i := 0; i < sig.Results().Len(); i++ {
		switch sig.Results().At(i).Type().Underlying().(type) {
		case *types.Slice, *types.Pointer:
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return false
	}
	nres := fd.Type.Results.NumFields()
	ok, any := true, false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) != nres {
				ok = false
				return false
			}
			for _, i := range idx {
				if t.onceData(n.Results[i], rv) {
					any = true
				} else {
					ok = false
				}
			}
		}
		return true
	})
	return ok && any
}

// onceData reports whether e is data of a once-group field of v
// (v.f, &v.f.x, v.f[i:j], ...).
func (t *translator) onceData(e ast.Expr, v *types.Var) bool {
	for {
		switch x := unparen(e).(type) {
		case *ast.UnaryExpr:
			if x.Op != token.AND {
				return false
			}
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SelectorExpr:
			sel := t.info.Selections[x]
			if sel == nil || sel.Kind() != types.FieldVal {
				return false
			}
			if fv, _ := sel.Obj().(*types.Var); t.onceGroup[fv] != nil && t.isVarExpr(x.X, v) {
				return true
			}
			e = x.X
		default:
			return false
		}
	}
}

// ---- generation ----

// genOnceFields rewrites the struct, its literals, the Do functions and
// the accesses of the groups in file f.
func (t *translator) genOnceFields(f *ast.File) {
	if len(t.onces) == 0 {
		return
	}
	fi := t.fileIndex(f.Pos())
	var plans []*oncePlan
	for _, p := range t.onces {
		plans = append(plans, p)
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].o.Pos() < plans[j].o.Pos() })
	for _, p := range plans {
		t.genOnceStruct(p, fi)
		for _, s := range p.sites {
			if t.fileIndex(s.call.Pos()) != fi || s.rv == nil {
				continue
			}
			switch {
			case s.lit != nil:
				params := s.lit.Type.Params
				if params.NumFields() > 0 {
					continue // Go's Do takes func()
				}
				t.replaceRange(params.Opening+1, params.Closing, s.guard+" mut["+p.tname+"]")
			case s.mv != nil:
				m := p.methods[t.info.Selections[s.mv].Obj().(*types.Func)]
				g := t.freshName(s.call, "g")
				t.replaceNode(s.mv, fmt.Sprintf("func(%s mut[%s]) { %s.%s(%s) }", g, p.tname, s.recv.Name, s.mv.Sel.Name, g))
				t.markHandled(s.mv)
				_ = m
			}
		}
		for _, m := range p.methods {
			if t.fileIndex(m.fd.Pos()) != fi {
				continue
			}
			sep := ""
			if m.fd.Type.Params.NumFields() > 0 {
				sep = ", "
			}
			t.insertAt(m.fd.Type.Params.Opening+1, m.guard+" mut["+p.tname+"]"+sep)
		}
		for _, h := range p.helperList {
			if t.fileIndex(h.fd.Pos()) != fi {
				continue
			}
			sep := ""
			if h.fd.Type.Params.NumFields() > 0 {
				sep = ", "
			}
			t.insertAt(h.fd.Type.Params.Opening+1, h.guard+" ref["+p.tname+"]"+sep)
		}
		t.genOnceHelperCalls(p, f)
	}
	// accesses of the groups
	ast.Inspect(f, func(n ast.Node) bool {
		se, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		fv, _ := t.info.Uses[se.Sel].(*types.Var)
		p := t.onceGroup[fv]
		if p == nil {
			return true
		}
		if sel := t.info.Selections[se]; sel == nil || sel.Kind() != types.FieldVal {
			return true
		}
		id, _ := unparen(se.X).(*ast.Ident)
		var v *types.Var
		if id != nil {
			v, _ = t.info.Uses[id].(*types.Var)
		}
		if v != nil {
			if r := t.onceRegionAt(p, se.Pos(), v); r != nil {
				if r.shared && t.placeEffectRaw(se) {
					// a helper has only the shared group (T24)
					t.errorf(se.Pos(), "%s is set once by %s.%s.Do: it cannot be changed outside the function passed to Do (or the composite literal that builds the value)", t.srcOf(se), t.srcOf(se.X), p.o.Name())
					return true
				}
				t.replaceRange(se.X.Pos(), se.X.End(), r.guard)
				t.markHandled(se.X)
				return true
			}
		}
		name := t.srcOf(se)
		if t.onceIfaceRet[se] {
			// returned as a borrow of the receiver (decision 1e)
			t.wrapNode(se, "&", "", lvAdapt)
		}
		if t.onceMutAccess(se) {
			// a write through an exclusive borrow (decision 1d)
			t.replaceRange(se.X.End(), se.Sel.Pos(), "."+p.o.Name()+".GetMut().")
			return true
		}
		if t.placeEffectRaw(se) {
			t.errorf(se.Pos(), "%s is set once by %s.%s.Do: it cannot be changed outside the function passed to Do (or the composite literal that builds the value)", name, t.srcOf(se.X), p.o.Name())
			return true
		}
		if v == nil || !t.onceDominated(p, se, v) {
			// decision 1c: a field zero until Do, read in place
			fd := t.enclosingFunc(se)
			x := t.srcOf(se.X)
			switch {
			case p.litSet[fv] && v != nil && fd != nil && !t.oncePeekUse(se) && t.laterDo(p, fd, se.End(), v):
				t.errorf(se.Pos(), "%s is used before %s.%s.Do, which sets it, and held across it: read it after the Do", name, x, p.o.Name())
			case p.litSet[fv]:
				t.errorf(se.Pos(), "%s is set once by %s.%s.Do: read it only after %s.%s.Do(...) (or a method that starts with it) on the same variable", name, x, p.o.Name(), x, p.o.Name())
			case fd != nil && p.fromDo[fd]:
				t.errorf(se.Pos(), "%s is set once by %s.%s.Do and read in %s, which the function passed to Do calls: it would read the zero value before Do returns, where Go reads what Do's function wrote (pass the value as a parameter)", name, x, p.o.Name(), fd.Name.Name)
			case !t.onceIfaceRet[se] && !t.oncePeekUse(se):
				if v != nil && fd != nil && t.laterDo(p, fd, se.End(), v) {
					t.errorf(se.Pos(), "%s is used before %s.%s.Do, which sets it, and held across it: read it after the Do", name, x, p.o.Name())
				} else {
					t.errorf(se.Pos(), "%s is set once by %s.%s.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement (read it after %s.%s.Do(...), or copy the value)", name, x, p.o.Name(), x, p.o.Name())
				}
			default:
				t.replaceRange(se.X.End(), se.Sel.Pos(), "."+p.o.Name()+".Peek().")
				t.oncePeeks[se.Pos()] = fmt.Sprintf("%s: reads the zero value until %s.%s.Do finishes; a read racing with Do sees the zero value or Do's whole result, where Go races", name, x, p.o.Name())
			}
			return true
		}
		t.replaceRange(se.X.End(), se.Sel.Pos(), "."+p.o.Name()+".Get().")
		return true
	})
}

// placeEffectRaw reports whether the Go place se (a group field) is
// written: placeEffect without the group's shared reading.
func (t *translator) placeEffectRaw(se *ast.SelectorExpr) bool {
	fv, _ := t.info.Uses[se.Sel].(*types.Var)
	p := t.onceGroup[fv]
	delete(t.onceGroup, fv)
	w := t.placeEffect(se, se.Sel)&(effMut|effLocal|effReassign) != 0
	t.onceGroup[fv] = p
	return w
}

// genOnceStruct moves the group into a struct held by the once cell
// and rewrites the struct's composite literals (keyed, as for a mutex's
// guarded fields).
func (t *translator) genOnceStruct(p *oncePlan, fi int) {
	var spec *ast.TypeSpec
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if ts, ok := n.(*ast.TypeSpec); ok && t.info.Defs[ts.Name] == p.strct {
			spec = ts
		}
		return spec == nil
	})
	if spec != nil {
		st := spec.Type.(*ast.StructType)
		var fields []string
		for _, fl := range st.Fields.List {
			n := 0
			for _, nm := range fl.Names {
				if v, _ := t.info.Defs[nm].(*types.Var); p.gset[v] {
					n++
				}
				if t.info.Defs[nm] == p.o {
					if len(fl.Names) != 1 {
						t.errorf(nm.Pos(), "declare %s on its own line", nm.Name)
					}
					t.replaceNode(fl.Type, "once["+p.tname+"]")
				}
			}
			if n == 0 {
				continue
			}
			if n != len(fl.Names) {
				t.errorf(fl.Pos(), "declare the fields %s.Do sets on their own lines", p.o.Name())
				continue
			}
			for _, nm := range fl.Names {
				fields = append(fields, "\t"+nm.Name+" "+t.srcOf(fl.Type))
			}
			t.replaceNode(fl, "")
		}
		gd := t.parent[spec].(*ast.GenDecl)
		t.insertAt(gd.End(), fmt.Sprintf("\n\ntype %s struct {\n%s\n}", p.tname, strings.Join(fields, "\n")))
	}
	inGroup := func(el ast.Expr) bool {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		id, _ := kv.Key.(*ast.Ident)
		if id == nil {
			return false
		}
		fv, _ := t.info.Uses[id].(*types.Var)
		return p.gset[fv]
	}
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		cl, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		nt, ok := t.typeOf(cl).(*types.Named)
		if !ok || nt.Obj() != p.strct {
			return true
		}
		var moved []ast.Expr
		for _, el := range cl.Elts {
			if _, ok := el.(*ast.KeyValueExpr); !ok {
				t.errorf(cl.Pos(), "use field names in this %s literal (the fields %s.Do sets move into %s)", p.strct.Name(), p.o.Name(), p.tname)
				return true
			}
			if kv := el.(*ast.KeyValueExpr); t.info.Uses[kv.Key.(*ast.Ident)] == p.o {
				t.errorf(el.Pos(), "%s is a once cell here: leave it out of the literal", p.o.Name())
				return true
			}
			if inGroup(el) {
				moved = append(moved, el)
			}
		}
		if len(moved) == 0 {
			return true
		}
		for _, q := range t.mutexList() {
			if q.kind == muField && q.strct == p.strct && len(q.guarded) > 0 {
				t.errorf(cl.Pos(), "unsupported: a %s literal setting fields of both %s and a mutex", p.strct.Name(), p.o.Name())
				return true
			}
		}
		var lastKept ast.Expr
		ed := t.ed[fi]
		for i, el := range cl.Elts {
			if !inGroup(el) {
				lastKept = el
				continue
			}
			laterKept := false
			for _, e2 := range cl.Elts[i+1:] {
				laterKept = laterKept || !inGroup(e2)
			}
			switch {
			case laterKept:
				ed.moveOut(t.off(el.Pos()), t.off(el.End()))
				t.replaceRange(el.End(), cl.Elts[i+1].Pos(), "")
			case i > 0:
				t.replaceRange(cl.Elts[i-1].End(), el.Pos(), "")
				ed.moveOut(t.off(el.Pos()), t.off(el.End()))
			default:
				t.replaceRange(cl.Lbrace+1, el.Pos(), "")
				ed.moveOut(t.off(el.Pos()), t.off(el.End()))
			}
		}
		at := cl.Lbrace + 1
		sep := ""
		if lastKept != nil {
			at, sep = lastKept.End(), ", "
		}
		for k, el := range moved {
			pre, post := ", ", ""
			if k == 0 {
				pre = sep + fmt.Sprintf("%s: once(%s{", p.o.Name(), p.tname)
			}
			if k == len(moved)-1 {
				post = "})"
			}
			ed.insertCopy(t.off(at), pre, t.off(el.Pos()), t.off(el.End()), post)
		}
		return true
	})
}

// onceCallsDo returns the methods that call p's Do on their receiver
// (directly or through another such method): calling one from a Do
// function deadlocks.
func (t *translator) onceCallsDo(p *oncePlan) map[*types.Func]bool {
	callsDo := map[*types.Func]bool{}
	for changed := true; changed; {
		changed = false
		for fn, fd := range t.funcs {
			rv := t.recvVar(fd)
			if callsDo[fn] || rv == nil || fd.Body == nil || !t.recvOf(fn, p.strct) {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || callsDo[fn] {
					return !callsDo[fn]
				}
				if t.isOnceDo(p, call, rv) {
					callsDo[fn] = true
				} else if se, ok := unparen(call.Fun).(*ast.SelectorExpr); ok && t.isVarExpr(se.X, rv) && callsDo[t.calleeFunc(call)] {
					callsDo[fn] = true
				}
				return true
			})
			changed = changed || callsDo[fn]
		}
	}
	return callsDo
}
