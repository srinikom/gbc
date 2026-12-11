package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strconv"
	"strings"
)

// Unsupported functions (docs/design/0040-go-source-mode.md decision 4
// and review Q10, M48 T16): //gbc:unsupported "why" on a function or
// method means GBC does not compile its body. After type checking the
// body is dropped from the AST, so no pass sees it and it produces no
// translator or checker error; the output keeps the signature with the
// body `panic("...")` (unreachable callers still compile) and drops the
// imports only that body used. Every use of the function in reachable
// code is an error naming the reason and the call chain:
//
//   - reachable: from main, the init functions and the package-level
//     variable initializers of every package; for a library (no package
//     main) from the root package's exported functions and methods
//     instead of main. A call or reference to a function or method, and
//     a conversion to an interface (all methods of the converted type's
//     method set), make it reachable;
//   - a use is a call, a function or method value, or a conversion of a
//     value whose method set contains an unsupported method to an
//     interface type (any interface: a type assertion or fmt can reach
//     any method of the dynamic type).

// unsupportedFn is a function marked //gbc:unsupported.
type unsupportedFn struct {
	reason string
	decl   *ast.FuncDecl
}

// stripUnsupported records the //gbc:unsupported functions, drops their
// bodies from the AST and finds the imports only those bodies used. It
// runs after type checking and before anything walks the bodies.
func (t *translator) stripUnsupported() {
	t.unsupportedFns = map[*types.Func]*unsupportedFn{}
	t.droppedImports = map[*ast.ImportSpec]bool{}
	for _, d := range t.directives {
		fd, ok := d.Node.(*ast.FuncDecl)
		if !ok || d.Name != "unsupported" || fd.Body == nil {
			continue
		}
		fn, ok := t.info.Defs[fd.Name].(*types.Func)
		if !ok {
			continue
		}
		if fd.Recv == nil && (fd.Name.Name == "init" || fd.Name.Name == "main" && fn.Pkg().Name() == "main") {
			t.dirErrorf(d, "%s always runs, so it cannot be unsupported", fd.Name.Name)
			continue
		}
		t.unsupportedFns[fn] = &unsupportedFn{reason: d.Args[0], decl: fd}
		fd.Body.List = nil
	}
	if len(t.unsupportedFns) == 0 {
		return
	}
	t.findDroppedImports()
}

// findDroppedImports records the imports no code left in the files uses:
// they were used only in dropped bodies (//gbc:unsupported) or pruned
// declarations (M50 T8); Go rejects an unused import, so an import no
// longer used was used there.
func (t *translator) findDroppedImports() {
	if t.droppedImports == nil {
		t.droppedImports = map[*ast.ImportSpec]bool{}
	}
	for _, f := range t.files {
		used := map[*types.PkgName]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if pn, ok := t.info.Uses[id].(*types.PkgName); ok {
					used[pn] = true
				}
			}
			return true
		})
		for _, is := range f.Imports {
			var obj types.Object
			if is.Name != nil {
				if is.Name.Name == "_" || is.Name.Name == "." {
					continue
				}
				obj = t.info.Defs[is.Name]
			} else {
				obj = t.info.Implicits[is]
			}
			if pn, ok := obj.(*types.PkgName); ok && !used[pn] {
				t.droppedImports[is] = true
			}
		}
	}
}

// genUnsupported replaces the bodies of the unsupported functions of
// file f with a panic and drops the imports only they used.
func (t *translator) genUnsupported(f *ast.File) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			fn, _ := t.info.Defs[d.Name].(*types.Func)
			u := t.unsupportedFns[fn]
			if u == nil {
				continue
			}
			msg := fmt.Sprintf("%s is //gbc:unsupported: %s", t.chainName(fn), u.reason)
			t.replaceRange(d.Body.Lbrace+1, d.Body.Rbrace, " panic("+strconv.Quote(msg)+") ")
		case *ast.GenDecl:
			if d.Tok != token.IMPORT {
				continue
			}
			all := true
			for _, s := range d.Specs {
				all = all && t.droppedImports[s.(*ast.ImportSpec)]
			}
			if all && len(d.Specs) > 0 {
				t.replaceNode(d, "")
				continue
			}
			for _, s := range d.Specs {
				if t.droppedImports[s.(*ast.ImportSpec)] {
					t.replaceNode(s, "")
				}
			}
		}
	}
}

// reachNode is a reachable function or root with the way it was reached.
type reachNode struct {
	name   string     // in the call chain
	from   *reachNode // nil for a root
	body   ast.Node   // walked for uses
	fn     *types.Func
	walked bool
	// full is the whole program's chain to this body (bottom-up
	// analysis, reach.go), which replaces from and name
	full []string
}

func (r *reachNode) chain() []string {
	if r.full != nil {
		return r.full
	}
	if r.from == nil {
		return []string{r.name}
	}
	return append(r.from.chain(), r.name)
}

// checkUnsupported reports every use of an unsupported function in code
// reachable from the program's roots, with the call chain.
func (t *translator) checkUnsupported() {
	if len(t.unsupportedFns) == 0 {
		return
	}
	var work []*reachNode
	seen := map[*types.Func]bool{}
	reach := func(fn *types.Func, from *reachNode) {
		fd := t.funcs[fn]
		if fd == nil || seen[fn] || t.unsupportedFns[fn] != nil {
			return
		}
		seen[fn] = true
		r := &reachNode{name: t.chainName(fn), from: from, body: fd.Body, fn: fn}
		if !t.progReach(t.opts.reach.unsupChains(), r) {
			return
		}
		work = append(work, r)
	}
	isMain := t.pkg.Name() == "main"
	seeded := t.opts.reach != nil
	// roots in package (dependency) and source order
	for _, f := range t.files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				fn, ok := t.info.Defs[d.Name].(*types.Func)
				if !ok {
					continue
				}
				switch {
				case d.Recv == nil && d.Name.Name == "init":
					// several init functions per package: not in t.funcs by name
					r := &reachNode{name: t.chainName(fn), body: d.Body, fn: fn}
					if t.progReach(t.opts.reach.unsupChains(), r) {
						work = append(work, r)
					}
				case seeded:
					// bottom-up: every function the program reaches
					if d.Body != nil && t.opts.reach.unsupChains()[t.bodyKey(d.Body)] != nil {
						reach(fn, nil)
					}
				case fn.Pkg() != t.pkg:
				case isMain && d.Recv == nil && d.Name.Name == "main":
					reach(fn, nil)
				case !isMain && fn.Exported() && (d.Recv == nil || exportedRecv(fn)):
					reach(fn, nil)
				}
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, s := range d.Specs {
					vs := s.(*ast.ValueSpec)
					if len(vs.Values) == 0 {
						continue
					}
					name := "var " + vs.Names[0].Name
					if v := t.info.Defs[vs.Names[0]]; v != nil && !t.isProgRoot(v.Pkg()) {
						name = "var " + v.Pkg().Name() + "." + vs.Names[0].Name
					}
					work = append(work, &reachNode{name: name, body: vs})
				}
			}
		}
	}
	type use struct {
		pos token.Pos
		msg string
	}
	var uses []use
	reported := map[string]bool{}
	report := func(pos token.Pos, msg string) {
		k := fmt.Sprintf("%d %s", pos, msg)
		if !reported[k] {
			reported[k] = true
			uses = append(uses, use{pos, msg})
		}
	}
	chainOf := func(r *reachNode, last string) string {
		c := r.chain()
		if last != "" {
			c = append(c, last)
		}
		return "(" + strings.Join(c, " → ") + ")"
	}
	msets := map[types.Type]*types.MethodSet{}
	for i := 0; i < len(work); i++ {
		r := work[i]
		if r.body == nil {
			continue
		}
		t.recordReach(t.recording.unsupChains(), r)
		ast.Inspect(r.body, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if fn, ok := t.info.Uses[id].(*types.Func); ok {
					fn = fn.Origin()
					u := t.unsupportedFns[fn]
					if u == nil {
						reach(fn, r)
						return true
					}
					name := t.chainName(fn)
					if call := t.callOf(id); call != nil {
						report(call.Pos(), fmt.Sprintf("call of %s, which is //gbc:unsupported: %s %s", name, strconv.Quote(u.reason), chainOf(r, name)))
					} else {
						report(id.Pos(), fmt.Sprintf("%s is used as a function value, but it is //gbc:unsupported: %s %s", name, strconv.Quote(u.reason), chainOf(r, name)))
					}
					return true
				}
			}
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			switch e.(type) {
			case *ast.ParenExpr, *ast.KeyValueExpr:
				return true
			}
			tv, ok := t.info.Types[e]
			if !ok || tv.IsType() || tv.Type == nil || tv.IsNil() || isIfaceType(tv.Type) {
				return true
			}
			ms := msets[tv.Type]
			if ms == nil {
				ms = types.NewMethodSet(tv.Type)
				msets[tv.Type] = ms
			}
			if ms.Len() == 0 || t.convTarget(e) == nil {
				return true
			}
			// converted to an interface: every method may be called
			for i := 0; i < ms.Len(); i++ {
				fn, ok := ms.At(i).Obj().(*types.Func)
				if !ok {
					continue
				}
				fn = fn.Origin()
				if u := t.unsupportedFns[fn]; u != nil {
					report(e.Pos(), fmt.Sprintf("%s is converted to an interface, but its method %s is //gbc:unsupported: %s %s",
						types.TypeString(tv.Type, t.chainQualifier), fn.Name(), strconv.Quote(u.reason), chainOf(r, "")))
					continue
				}
				reach(fn, r)
			}
			return true
		})
	}
	sort.SliceStable(uses, func(i, j int) bool { return uses[i].pos < uses[j].pos })
	for _, u := range uses {
		t.errs = append(t.errs, Diag{Pos: t.fset.Position(u.pos), Msg: u.msg})
	}
}

// convTarget is the interface type expression e is converted to by its
// context, like ifaceTarget, also for arguments of library functions
// (fmt.Println(x) converts x to any).
func (t *translator) convTarget(e ast.Expr) types.Type {
	if tt := t.ifaceTarget(e); tt != nil {
		return tt
	}
	var n ast.Node = e
	for {
		p, ok := t.parent[n].(*ast.ParenExpr)
		if !ok {
			break
		}
		n = p
	}
	call, ok := t.parent[n].(*ast.CallExpr)
	if !ok {
		return nil
	}
	i := argIndex(call, n.(ast.Expr))
	if _, builtin := t.builtinName(call); i < 0 || builtin {
		return nil
	}
	sig, ok := t.typeOf(call.Fun).Underlying().(*types.Signature)
	if !ok {
		return nil
	}
	var target types.Type
	np := sig.Params().Len()
	switch {
	case sig.Variadic() && i >= np-1 && !call.Ellipsis.IsValid():
		target = sig.Params().At(np - 1).Type().(*types.Slice).Elem()
	case i < np:
		target = sig.Params().At(i).Type()
	}
	if target == nil || !isIfaceType(target) {
		return nil
	}
	return target
}

// callOf returns the call whose function identifier id names, or nil.
func (t *translator) callOf(id *ast.Ident) *ast.CallExpr {
	if !t.calledName(id) {
		return nil
	}
	var n ast.Node = id
	for {
		p := t.parent[n]
		if c, ok := p.(*ast.CallExpr); ok {
			return c
		}
		if p == nil {
			return nil
		}
		n = p
	}
}

// chainName names a function in a call chain: F or T.M, qualified with
// its package's name outside the root package.
func (t *translator) chainName(fn *types.Func) string {
	name := fn.Name()
	if r := fn.Type().(*types.Signature).Recv(); r != nil {
		rt := r.Type()
		if p, ok := rt.(*types.Pointer); ok {
			rt = p.Elem()
		}
		if n, ok := rt.(*types.Named); ok {
			name = n.Obj().Name() + "." + name
		}
	}
	if fn.Pkg() != nil && !t.isProgRoot(fn.Pkg()) {
		name = fn.Pkg().Name() + "." + name
	}
	return name
}

func (t *translator) chainQualifier(p *types.Package) string {
	if t.isProgRoot(p) {
		return ""
	}
	return p.Name()
}

// exportedRecv reports whether method fn's receiver type is exported.
func exportedRecv(fn *types.Func) bool {
	rt := fn.Type().(*types.Signature).Recv().Type()
	if p, ok := rt.(*types.Pointer); ok {
		rt = p.Elem()
	}
	n, ok := rt.(*types.Named)
	return ok && n.Obj().Exported()
}

// stdFieldUnsupported: exported fields of library types GBC does not
// provide, by package path and field name, with the reason and the
// alternative.
var stdFieldUnsupported = map[string]string{
	// docs/design/0080-html-template-expvar-suffixarray.md decision 7
	"html/template.Tree": "text/template/parse's trees are not provided (docs/design/0080-html-template-expvar-suffixarray.md decision 7); parse the template's text with Parse and list its templates with DefinedTemplates",
	"text/template.Tree": "text/template/parse's trees are not provided (docs/design/0080-html-template-expvar-suffixarray.md decision 7); parse the template's text with Parse and list its templates with DefinedTemplates",
}

// genStdUnsupported reports a use of a standard-library function marked
// //gbc:unsupported in GBC's library (its lowered body panics): a call
// or function value in translated code is an error naming the reason,
// as for the program's own unsupported functions (M82 T1:
// color.ModelFunc until static function parameters).
func (t *translator) genStdUnsupported(id *ast.Ident) {
	if v, ok := t.info.Uses[id].(*types.Var); ok && v.IsField() && v.Pkg() != nil && !t.local(v.Pkg()) {
		if why := stdFieldUnsupported[v.Pkg().Path()+"."+v.Name()]; why != "" {
			t.errorf(id.Pos(), "%s.%s is not provided by GBC: %s", v.Pkg().Name(), v.Name(), why)
		}
		return
	}
	fn, ok := t.info.Uses[id].(*types.Func)
	if !ok || fn.Pkg() == nil || t.local(fn.Pkg()) {
		return
	}
	s := stdSigFor(qualifiedName(fn))
	if s == nil || s.unsupported == "" {
		return
	}
	name := fn.Pkg().Name() + "." + fn.Name()
	if sel, ok := t.parent[id].(*ast.SelectorExpr); ok && sel.Sel == id {
		if c, ok := t.parent[sel].(*ast.CallExpr); ok && c.Fun == ast.Expr(sel) {
			t.errorf(c.Pos(), "call of %s, which is //gbc:unsupported: %s", name, strconv.Quote(s.unsupported))
			return
		}
	}
	t.errorf(id.Pos(), "%s is used as a function value, but it is //gbc:unsupported: %s", name, strconv.Quote(s.unsupported))
}
