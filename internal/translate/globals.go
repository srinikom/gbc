package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
	"unicode"
)

// Package-level variables (docs/design/0013-packages.md, 0016): GBC
// globals are read-only after initialization. Integer and bool globals
// that Go code assigns become typed atomics; a map or slice filled by a
// func init() becomes the result of an initializer function; other
// mutable globals must be guarded by a sync.Mutex (the mutex pattern).

type atomicPlan struct {
	v     *types.Var
	typ   string // atomic.Int64, ...
	conv  string // Go type to convert loads to ("" when identical)
	sconv string // type to convert stored values to
}

type initPlan struct {
	fd   *ast.FuncDecl
	v    *types.Var
	vs   []*types.Var // a combined initializer: every variable the init writes (0043 decision 3)
	name string       // initializer function
}

// planGlobals classifies the package-level variables written after
// initialization.
func (t *translator) planGlobals() {
	t.atomics = map[*types.Var]*atomicPlan{}
	t.inits = map[*ast.FuncDecl]*initPlan{}
	t.registries = map[*types.Var]bool{}
	writes := map[*types.Var][]*ast.Ident{}
	var order []*types.Var
	for v, ids := range t.uses {
		if v == nil || !t.global(v) || t.guardedBy[v] != nil {
			continue
		}
		if isWGNamed(v.Type()) {
			continue // a counting WaitGroup: shared operations (0060)
		}
		if _, ok := t.mutexes[v]; ok {
			continue
		}
		if t.flagBound[v] != "" {
			// a flag handle (0055 decision 5): only its flag set
			// writes it, through &v in flag.XxxVar calls
			for _, id := range ids {
				if (t.useEffect(id)&(effMut|effLocal|effReassign) != 0 || t.isAddrOf(id)) && !t.flagVarArg(id) {
					t.errorf(id.Pos(), "package-level variable %s is modified after initialization; GBC globals are read-only, and %s is bound by flag.%s, so only its flag set may write it (docs/design/0055-set-once-globals.md)", v.Name(), v.Name(), t.flagBound[v])
					break
				}
			}
			continue
		}
		for _, id := range ids {
			if t.closureCall(id) {
				continue // a call of a stored function value reads v
			}
			eff := t.useEffect(id)
			if eff&(effLocal|effReassign) == 0 && !t.isAddrOf(id) && hasFuncType(v.Type(), map[types.Type]bool{}) {
				// f := ops[k]; f(x): the exclusive access a call of a
				// stored closure needs is not a write of v; GBC rejects
				// v's function type itself (0013, 0063 decision 5)
				continue
			}
			if eff&(effMut|effLocal|effReassign) != 0 || t.isAddrOf(id) {
				if len(writes[v]) == 0 {
					order = append(order, v)
				}
				writes[v] = append(writes[v], id)
			}
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Pos() < order[j].Pos() })
	// Once shapes that cannot be proved and write no variable
	// (oncevars.go)
	t.errs = append(t.errs, t.onceErrs...)
	// init functions that fill one variable, or several (0043 decision 3)
	initOf := map[*types.Var]*ast.FuncDecl{}
	combined := map[*types.Var]bool{}
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != "init" || fd.Recv != nil {
				continue
			}
			var w *types.Var
			var ws []*types.Var
			ok = true
			for _, v := range order {
				for _, id := range writes[v] {
					if fd.Pos() <= id.Pos() && id.Pos() < fd.End() {
						if w != nil && w != v {
							ok = false
						}
						if w != v && (len(ws) == 0 || ws[len(ws)-1] != v) {
							ws = append(ws, v)
						}
						w = v
					}
				}
			}
			if len(ws) > 0 {
				in := map[*types.Var]bool{}
				for _, v := range ws {
					in[v] = true
				}
				if why := t.initReason(fd, in); why != "" {
					// 0055 decision 4: the init cannot become their
					// initializer
					for _, v := range ws {
						t.onceReasons[v] = why
					}
					continue
				}
			}
			if !ok && t.combinedInit(fd, ws, writes) {
				name := t.freshTypeName("init" + upperFirst(ws[0].Name()))
				ip := &initPlan{fd: fd, v: ws[0], vs: ws, name: name}
				t.inits[fd] = ip
				for _, v := range ws {
					combined[v] = true
				}
				continue
			}
			if w == nil || !ok || initOf[w] != nil {
				continue
			}
			if b, isBasic := w.Type().Underlying().(*types.Basic); isBasic && b.Info()&types.IsString == 0 {
				continue // integers and bools: atomics
			}
			initOf[w] = fd
		}
	}
	// registries (0059 decision 6, registries.go)
	regs, pinnedReg := t.planRegistries(order, writes)
	for v := range pinnedReg {
		if len(writes[v]) == 0 {
			t.registries[v] = true
		}
	}
	for _, v := range order {
		ids := writes[v]
		if combined[v] && !pinnedReg[v] {
			continue
		}
		if fd := initOf[v]; fd != nil && !pinnedReg[v] {
			only := true
			for _, id := range ids {
				if !(fd.Pos() <= id.Pos() && id.Pos() < fd.End()) {
					only = false
				}
			}
			if only {
				if why := t.initReason(fd, map[*types.Var]bool{v: true}); why != "" {
					t.onceReasons[v] = why
				} else {
					t.inits[fd] = &initPlan{fd: fd, v: v, name: t.freshTypeName("init" + upperFirst(v.Name()))}
					continue
				}
			}
		}
		if regs[v] {
			t.registries[v] = true
			continue
		}
		if ap := atomicFor(v); ap != nil {
			bad := false
			for _, id := range ids {
				if t.isAddrOf(id) {
					t.errorf(id.Pos(), "the address of package-level variable %s is taken; GBC globals are read-only, and %s becomes %s", v.Name(), v.Name(), ap.typ)
					bad = true
				}
			}
			if !bad {
				t.atomics[v] = ap
			}
			continue
		}
		if t.planHook(v, ids) {
			continue // its own lock (hooks.go)
		}
		if why := t.onceReasons[v]; why != "" {
			t.errorf(ids[0].Pos(), "package-level variable %s is modified after initialization; GBC globals are read-only, and its one-time initialization cannot be proved: %s (docs/design/0055-set-once-globals.md)", v.Name(), why)
			continue
		}
		t.errorf(ids[0].Pos(), "package-level variable %s is modified after initialization; GBC globals are read-only (guard it with a sync.Mutex declared just before it, or compute it in its initializer)", v.Name())
	}
}

// combinedInit reports whether init function fd, which writes the
// package-level variables ws, can become their one initializer (0043
// decision 3): every write of each is in fd (not in a literal it
// creates), each is declared alone in fd's file, no other package-level
// variable's initializer reaches it, and fd's body neither calls a
// package function that reaches one nor uses a package function as a
// value.
func (t *translator) combinedInit(fd *ast.FuncDecl, ws []*types.Var, writes map[*types.Var][]*ast.Ident) bool {
	if len(ws) < 2 {
		return false
	}
	fi := t.fileIndex(fd.Pos())
	in := map[*types.Var]bool{}
	for _, v := range ws {
		in[v] = true
		for _, id := range writes[v] {
			if !(fd.Pos() <= id.Pos() && id.Pos() < fd.End()) || t.inFuncLit(id, fd) {
				return false
			}
		}
		node, _, _ := t.declOf(v)
		spec, ok := node.(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || t.fileIndex(spec.Pos()) != fi {
			return false
		}
	}
	return t.initReason(fd, in) == ""
}

// initReason returns why init function fd cannot become the initializer
// of the variables in (0043 decision 3, 0055 decision 4), or "": a go
// statement in it refers to one of them, another package-level
// initializer reaches one of them, or the body calls, or uses as a
// value, a package function that reaches one (in Go it would see the
// partly built value). A goroutine the init starts runs once main
// starts (0059 decision 3: held until main), so the package function a
// go statement starts may read them.
func (t *translator) initReason(fd *ast.FuncDecl, in map[*types.Var]bool) string {
	why := ""
	goFun := map[*ast.Ident]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		g, ok := n.(*ast.GoStmt)
		if !ok || why != "" {
			return why == ""
		}
		if id, ok := unparen(g.Call.Fun).(*ast.Ident); ok {
			if _, ok := t.info.Uses[id].(*types.Func); ok {
				goFun[id] = true
			}
		}
		ast.Inspect(g.Call, func(x ast.Node) bool {
			if id, ok := x.(*ast.Ident); ok && why == "" {
				if v, ok := t.info.Uses[id].(*types.Var); ok && in[v] {
					why = "the init function starts a goroutine (at " + t.origAt(g.Pos()) + ") that uses " + v.Name() + " (pass it no part of the variables it initializes)"
				}
			}
			return why == ""
		})
		return why == ""
	})
	if why != "" {
		return why
	}
	// other package-level initializers of the variables' own package:
	// an importing package's initializers run after every init of this
	// one (docs/design/0074-globals-written-after-start.md decision 7)
	var pkg *types.Package
	for v := range in {
		pkg = v.Pkg()
	}
	for fi, f := range t.files {
		if pkg != nil && fi < len(t.pkgOfFile) && t.pkgs[t.pkgOfFile[fi]] != pkg {
			continue
		}
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				if len(vs.Names) == 1 {
					if v, _ := t.info.Defs[vs.Names[0]].(*types.Var); in[v] {
						continue
					}
				}
				for _, val := range vs.Values {
					if t.reaches(val, in, map[*types.Func]bool{}) {
						return "the initializer of " + vs.Names[0].Name + " (at " + t.origAt(val.Pos()) + ") reads it"
					}
				}
			}
		}
	}
	// the init body: calls of package functions that reach a variable,
	// package functions used as values that reach one
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || why != "" || goFun[id] {
			return why == ""
		}
		fn, ok := t.info.Uses[id].(*types.Func)
		if !ok || t.funcs[fn] == nil {
			return true
		}
		if t.reaches(t.funcs[fn].Body, in, map[*types.Func]bool{}) {
			why = "the init function calls " + fn.Name() + ", which reads it"
		}
		return why == ""
	})
	return why
}

// inFuncLit reports whether n is inside a function literal within fd.
func (t *translator) inFuncLit(n ast.Node, fd *ast.FuncDecl) bool {
	for p := t.parent[n]; p != nil && p != ast.Node(fd); p = t.parent[p] {
		if _, ok := p.(*ast.FuncLit); ok {
			return true
		}
	}
	return false
}

// reaches reports whether n refers to a variable of in, directly or
// through the bodies of the package's functions it refers to. A
// function declared without a body (an assembly stub, a //go:linkname
// declaration) reaches nothing.
func (t *translator) reaches(n ast.Node, in map[*types.Var]bool, seen map[*types.Func]bool) bool {
	if b, ok := n.(*ast.BlockStmt); n == nil || ok && b == nil {
		return false
	}
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		id, ok := x.(*ast.Ident)
		if !ok || found {
			return !found
		}
		switch o := t.info.Uses[id].(type) {
		case *types.Var:
			found = in[o]
		case *types.Func:
			if fd := t.funcs[o]; fd != nil && !seen[o] {
				seen[o] = true
				found = t.reaches(fd.Body, in, seen)
			}
		}
		return !found
	})
	return found
}

func upperFirst(s string) string {
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// flagVarArg reports whether id is x in &x, the first argument of a
// flag.XxxVar call.
func (t *translator) flagVarArg(id *ast.Ident) bool {
	up := func(n ast.Node) ast.Node {
		for {
			p, ok := t.parent[n].(*ast.ParenExpr)
			if !ok {
				return n
			}
			n = p
		}
	}
	u, ok := t.parent[up(id)].(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return false
	}
	a := up(u)
	call, ok := t.parent[a].(*ast.CallExpr)
	return ok && len(call.Args) > 0 && call.Args[0] == a && t.flagCall(call, true)
}

func (t *translator) isAddrOf(id *ast.Ident) bool {
	var n ast.Node = id
	for {
		p := t.parent[n]
		switch q := p.(type) {
		case *ast.ParenExpr:
			n = q
			continue
		case *ast.UnaryExpr:
			return q.Op == token.AND
		}
		return false
	}
}

func atomicFor(v *types.Var) *atomicPlan {
	b, ok := v.Type().(*types.Basic)
	if !ok {
		return nil
	}
	ap := &atomicPlan{v: v}
	switch b.Kind() {
	case types.Int:
		ap.typ, ap.conv, ap.sconv = "atomic.Int64", "int", "int64"
	case types.Int64:
		ap.typ = "atomic.Int64"
	case types.Int32:
		ap.typ = "atomic.Int32"
	case types.Uint64:
		ap.typ = "atomic.Uint64"
	case types.Uint32:
		ap.typ = "atomic.Uint32"
	case types.Uint:
		ap.typ, ap.conv, ap.sconv = "atomic.Uint64", "uint", "uint64"
	case types.Bool:
		ap.typ = "atomic.Bool"
	default:
		return nil
	}
	return ap
}

// genGlobals rewrites atomic globals and init functions in one file.
func (t *translator) genGlobals(f *ast.File) {
	fi := t.fileIndex(f.Pos())
	t.genRegistries(f)
	usesAtomic := false
	var avs []*types.Var
	for v := range t.atomics {
		avs = append(avs, v)
	}
	sort.Slice(avs, func(i, j int) bool { return avs[i].Pos() < avs[j].Pos() })
	for _, v := range avs {
		ap := t.atomics[v]
		for _, id := range t.uses[v] {
			if t.fileIndex(id.Pos()) == fi {
				usesAtomic = true
				t.genAtomicUse(ap, id, id.Name)
			}
		}
		if t.fileIndex(v.Pos()) == fi {
			usesAtomic = true
			node, typ, init := t.declOf(v)
			spec, ok := node.(*ast.ValueSpec)
			if !ok || len(spec.Names) != 1 {
				t.errorf(v.Pos(), "declare %s on its own (it becomes %s)", v.Name(), ap.typ)
				continue
			}
			switch {
			case init == nil:
				t.replaceNode(typ, ap.typ)
			default:
				helper := t.atomicHelper(ap)
				val := t.srcOf(init)
				if ap.sconv != "" || typ != nil {
					val = t.gbcType(v.Type()) + "(" + val + ")"
					if ap.sconv != "" {
						val = ap.sconv + "(" + val + ")"
					}
				}
				t.replaceRange(spec.Names[0].End(), spec.End(), " = "+helper+"("+val+")")
			}
		}
	}
	if usesAtomic {
		t.ensureImport(f, "sync/atomic")
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || t.inits[fd] == nil {
			continue
		}
		ip := t.inits[fd]
		t.moveInitGos(fd)
		if ip.vs != nil {
			t.genCombinedInit(ip, fi)
			continue
		}
		ty := t.globalGbcType(ip.v.Type())
		node, _, init := t.declOf(ip.v)
		spec, ok := node.(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || t.fileIndex(spec.Pos()) != fi {
			t.errorf(ip.v.Pos(), "declare %s on its own, in the file of its init function", ip.v.Name())
			continue
		}
		start := "var " + ip.v.Name() + " " + ty
		if init != nil {
			start += " = " + t.srcOf(init)
		}
		t.replaceRange(spec.Names[0].End(), spec.End(), " = "+ip.name+"()")
		t.replaceRange(fd.Name.Pos(), fd.Body.Lbrace+1, ip.name+"() "+ty+" {\n\t"+start+t.afterLbrace(fd.Body))
		t.bareReturns(fd, ip.v.Name())
		t.insertAt(fd.Body.Rbrace, t.beforeRbrace(fd.Body)+"\treturn "+ip.v.Name()+"\n")
	}
}

// bareReturns makes the init's return statements return the variables.
func (t *translator) bareReturns(fd *ast.FuncDecl, vals string) {
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch r := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			t.insertAt(r.End(), " "+vals)
		}
		return true
	})
}

// genCombinedInit turns an init function writing several variables into
// their one initializer (0043 decision 3): the first variable's spec
// declares them all, the others' specs go, and the init becomes
// func _initV() (T1, ..., Tn) { var v1 T1 = ...; ...; body; return v1, ..., vn }.
func (t *translator) genCombinedInit(ip *initPlan, fi int) {
	fd := ip.fd
	var names, tys, decls []string
	for i, v := range ip.vs {
		node, _, init := t.declOf(v)
		spec := node.(*ast.ValueSpec)
		ty := t.globalGbcType(v.Type())
		names = append(names, v.Name())
		tys = append(tys, ty)
		d := "var " + v.Name() + " " + ty
		if init != nil {
			d += " = " + t.srcOf(init)
		}
		decls = append(decls, d)
		if i == 0 {
			continue
		}
		if gd, ok := t.parent[spec].(*ast.GenDecl); ok && !gd.Lparen.IsValid() {
			t.replaceNode(gd, "")
		} else {
			t.replaceNode(spec, "")
		}
	}
	first, _, _ := t.declOf(ip.v)
	spec := first.(*ast.ValueSpec)
	list := strings.Join(names, ", ")
	t.replaceRange(spec.Names[0].End(), spec.End(), ", "+strings.Join(names[1:], ", ")+" = "+ip.name+"()")
	t.replaceRange(fd.Name.Pos(), fd.Body.Lbrace+1, ip.name+"() ("+strings.Join(tys, ", ")+") {\n\t"+strings.Join(decls, "\n\t")+t.afterLbrace(fd.Body))
	t.bareReturns(fd, list)
	t.insertAt(fd.Body.Rbrace, t.beforeRbrace(fd.Body)+"\treturn "+list+"\n")
}

// genAtomicUse rewrites one use of an atomic global or shared capture
// (sharedcaptures.go); name is the handle the use goes through.
func (t *translator) genAtomicUse(ap *atomicPlan, id *ast.Ident, name string) {
	t.handled[id] = true
	var n ast.Node = id
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	pre, post := "", ")"
	if ap.sconv != "" {
		pre, post = ap.sconv+"(", "))"
	}
	switch p := t.parent[n].(type) {
	case *ast.IncDecStmt:
		d := "1"
		if p.Tok == token.DEC {
			switch ap.typ {
			case "atomic.Uint64":
				d = "^uint64(0)"
			case "atomic.Uint32":
				d = "^uint32(0)"
			default:
				d = "-1"
			}
		}
		t.replaceNode(p, name+".Add("+d+")")
		return
	case *ast.AssignStmt:
		if len(p.Lhs) == 1 && p.Lhs[0] == n {
			switch p.Tok {
			case token.ASSIGN:
				t.replaceRange(p.Pos(), p.Rhs[0].Pos(), name+".Store("+pre)
				t.wrapNode(p.Rhs[0], "", post, lvClone+2)
			case token.ADD_ASSIGN:
				t.replaceRange(p.Pos(), p.Rhs[0].Pos(), name+".Add("+pre)
				t.wrapNode(p.Rhs[0], "", post, lvClone+2)
			case token.SUB_ASSIGN:
				t.replaceRange(p.Pos(), p.Rhs[0].Pos(), name+".Add(-"+pre+"(")
				t.wrapNode(p.Rhs[0], "", ")"+post, lvClone+2)
			default:
				// the operand keeps its own rewrites (it may read the
				// variable too)
				op := strings.TrimSuffix(p.Tok.String(), "=")
				t.replaceRange(p.Pos(), p.Rhs[0].Pos(), fmt.Sprintf("%s.Store(%s.Load() %s %s(", name, name, op, pre))
				t.wrapNode(p.Rhs[0], "", ")"+post, lvClone+2)
			}
			return
		}
	}
	load := name + ".Load()"
	if ap.conv != "" {
		load = ap.conv + "(" + load + ")"
	}
	t.replaceNode(id, load)
}

// atomicHelper generates a function returning an atomic holding v.
func (t *translator) atomicHelper(ap *atomicPlan) string {
	name := "_new_" + strings.ReplaceAll(ap.typ, ".", "_")
	vt := strings.ToLower(strings.TrimPrefix(ap.typ, "atomic."))
	t.addHelper(name, fmt.Sprintf("func %s(v %s) %s {\n\tvar a %s\n\ta.Store(v)\n\treturn a\n}\n", name, vt, ap.typ, ap.typ))
	return name
}

// ensureImport adds an import to a file if it is missing.
func (t *translator) ensureImport(f *ast.File, path string) {
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, `"`) == path {
			return
		}
	}
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		if gd.Lparen.IsValid() {
			t.insertAt(gd.Rparen, "\t"+quote(path)+"\n")
		} else {
			t.insertAt(gd.Pos(), "import "+quote(path)+"\n")
		}
		return
	}
	t.insertAt(f.Name.End(), "\n\nimport "+quote(path)+"\n")
}

// closureCall reports whether id roots the callee of a call through an
// element or field (ops[k](x), t.cb(x)): the call needs exclusive
// access to the closure (0004), but it does not write the package-level
// variable (0063 decision 5), whose function type 0013 rejects on its
// own.
func (t *translator) closureCall(id *ast.Ident) bool {
	var n ast.Node = id
	proj := false
	for {
		switch q := t.parent[n].(type) {
		case *ast.ParenExpr:
			n = q
			continue
		case *ast.IndexExpr:
			if q.X == n {
				n, proj = q, true
				continue
			}
		case *ast.SelectorExpr:
			if sel := t.info.Selections[q]; q.X == n && sel != nil && sel.Kind() == types.FieldVal {
				n, proj = q, true
				continue
			}
		case *ast.CallExpr:
			return proj && unparen(q.Fun) == n
		}
		return false
	}
}

// hasFuncType reports whether values of ty hold a function value: a
// function type, or a container or struct of one (0013's rule on
// package-level variables).
func hasFuncType(ty types.Type, seen map[types.Type]bool) bool {
	if seen[ty] {
		return false
	}
	seen[ty] = true
	switch u := ty.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Map:
		return hasFuncType(u.Key(), seen) || hasFuncType(u.Elem(), seen)
	case *types.Slice:
		return hasFuncType(u.Elem(), seen)
	case *types.Array:
		return hasFuncType(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if hasFuncType(u.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// globalGbcType renders the type of a package-level variable as its
// declaration is translated: a function type in an owning position (the
// variable itself, a slice or array element, a map value) is an owning
// closure *func(...) (generate.go owningFuncType), so the initializer
// function made of an init (0043 decision 3) returns the variable's type.
func (t *translator) globalGbcType(ty types.Type) string {
	if _, named := ty.(*types.Named); named {
		return t.gbcType(ty)
	}
	switch u := ty.(type) {
	case *types.Signature:
		return "*" + t.gbcType(u)
	case *types.Slice:
		return "[]" + t.globalGbcType(u.Elem())
	case *types.Array:
		return fmt.Sprintf("[%d]%s", u.Len(), t.globalGbcType(u.Elem()))
	case *types.Map:
		return "map[" + t.gbcType(u.Key()) + "]" + t.globalGbcType(u.Elem())
	}
	return t.gbcType(ty)
}

// genGlobalClone: in a package-level variable's initializer, another
// package-level pointer variable used where an owned value is needed
// (var table = map[string]*big.Int{"ki": BigKiByte}) is cloned when the
// copy cannot be told from Go's sharing: both variables are never
// written after their initializers (0013), the pointed-to type clones
// deeply with no handle or destructor, and GBC has no pointer identity
// comparison (docs/design/0072 decision 2). Anything else keeps GBC's
// "cannot move out of package-level variable".
func (t *translator) genGlobalClone(id *ast.Ident) {
	g, _ := t.info.Uses[id].(*types.Var)
	if g == nil || t.handled[id] || !t.global(g) || !t.isBox(g.Type()) || !t.cloneable(g.Type()) {
		return
	}
	host := t.initializedGlobal(id)
	if host == nil || !t.readOnlyGlobal(g) || !t.readOnlyGlobal(host) {
		return
	}
	switch p := t.parent[id].(type) {
	case *ast.ValueSpec, *ast.CompositeLit: // var A = B, T{B}
	case *ast.KeyValueExpr: // T{k: B}
		if p.Value != ast.Expr(id) {
			return
		}
	default:
		return
	}
	t.handled[id] = true
	t.wrapNode(id, "clone(", ")", lvClone)
}

// initializedGlobal returns the package-level variable whose initializer
// expression contains id directly (not inside a function literal).
func (t *translator) initializedGlobal(id *ast.Ident) *types.Var {
	var prev ast.Node = id
	for n := t.parent[id]; n != nil; prev, n = n, t.parent[n] {
		switch s := n.(type) {
		case *ast.FuncLit, *ast.FuncDecl, ast.Stmt:
			return nil
		case *ast.ValueSpec:
			gd, ok := t.parent[s].(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				return nil
			}
			if _, top := t.parent[gd].(*ast.File); !top {
				return nil
			}
			for i, val := range s.Values {
				if val == prev && i < len(s.Names) && len(s.Names) == len(s.Values) {
					v, _ := t.info.Defs[s.Names[i]].(*types.Var)
					return v
				}
			}
			return nil
		}
	}
	return nil
}

// readOnlyGlobal: package-level variable v is a plain global no code
// writes, takes the address of or calls a mutating method on after its
// initializer (no atomic, registry, guard, flag handle, once or init
// function filling it).
func (t *translator) readOnlyGlobal(v *types.Var) bool {
	if t.guardedBy[v] != nil || t.atomics[v] != nil || t.registries[v] || t.flagBound[v] != "" || isWGNamed(v.Type()) {
		return false
	}
	if _, ok := t.mutexes[v]; ok {
		return false
	}
	for _, id := range t.uses[v] {
		if t.useEffect(id)&(effMut|effLocal|effReassign) != 0 || t.isAddrOf(id) {
			return false
		}
	}
	return true
}
