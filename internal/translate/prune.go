package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Reachability pruning (docs/design/0040-go-source-mode.md review Q7,
// M50 T8): a function or method of a package of a required module that
// the program cannot reach is not translated, like Go's linker leaving
// it out, so a dependency's unused reflect or unsafe code does not
// block the build. The main module's own packages are translated whole:
// their errors are the programmer's to see.
//
// Reachable, as for //gbc:unsupported (unsupported.go): from main, the
// init functions and every package-level variable initializer (for a
// library root, its exported functions and methods instead of main);
// through calls and references to functions and methods; and through a
// conversion of a value to an interface, which makes every method of its
// type's method set reachable.

// reachableFuncs returns the functions and methods reachable from the
// program's roots.
func (t *translator) reachableFuncs() map[*types.Func]bool {
	return t.reachWalk(nil)
}

// reachWalk walks the code reachable from the program's roots, calling
// visit (if not nil) on every node of each reachable body or variable
// initializer with the reachNode that reached it (its call chain), and
// returns the reachable functions. Unsupported functions are reached but
// not walked (their bodies are dropped).
func (t *translator) reachWalk(visit func(r *reachNode, n ast.Node)) map[*types.Func]bool {
	seen := map[*types.Func]bool{}
	var work []*reachNode
	reach := func(fn *types.Func, from *reachNode) {
		if seen[fn] {
			return
		}
		if fd := t.funcs[fn]; fd != nil && fd.Body != nil {
			r := &reachNode{name: t.chainName(fn), from: from, body: fd.Body, fn: fn}
			if !t.progReach(t.opts.reach.walkChains(), r) {
				return // the program does not reach it (bottom-up)
			}
			work = append(work, r)
		}
		seen[fn] = true
	}
	isMain := t.pkg.Name() == "main"
	seeded := t.opts.reach != nil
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
					seen[fn] = true
					if d.Body != nil {
						r := &reachNode{name: t.chainName(fn), body: d.Body, fn: fn}
						if t.progReach(t.opts.reach.walkChains(), r) {
							work = append(work, r)
						}
					}
				case seeded:
					if d.Body != nil && t.opts.reach.walkChains()[t.bodyKey(d.Body)] != nil {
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
				for _, sp := range d.Specs {
					vs := sp.(*ast.ValueSpec)
					name := "var " + vs.Names[0].Name
					if v := t.info.Defs[vs.Names[0]]; v != nil && !t.isProgRoot(v.Pkg()) {
						name = "var " + v.Pkg().Name() + "." + vs.Names[0].Name
					}
					work = append(work, &reachNode{name: name, body: vs})
				}
			}
		}
	}
	msets := map[types.Type]*types.MethodSet{}
	for i := 0; i < len(work); i++ {
		r := work[i]
		t.recordReach(t.recording.walkChains(), r)
		ast.Inspect(r.body, func(n ast.Node) bool {
			if n == nil {
				return true
			}
			if visit != nil {
				visit(r, n)
			}
			if id, ok := n.(*ast.Ident); ok {
				if fn, ok := t.info.Uses[id].(*types.Func); ok {
					reach(fn.Origin(), r)
				}
				return true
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
			for i := 0; i < ms.Len(); i++ {
				if fn, ok := ms.At(i).Obj().(*types.Func); ok {
					reach(fn.Origin(), r)
				}
			}
			return true
		})
	}
	return seen
}

// pruneUnreachable removes the unreachable functions and methods of the
// packages of required modules from the files, the function tables, the
// uses and the directives, and drops imports only they used. It runs
// after typecheck built those tables and before anything else walks the
// bodies. The output omits the declarations (genPruned).
func (t *translator) pruneUnreachable() {
	t.pruned = map[int][]*ast.FuncDecl{}
	dep := false
	for _, sp := range t.srcPkgs {
		dep = dep || sp.dep != ""
	}
	if !dep {
		return
	}
	live := t.reachableFuncs()
	type span struct{ pos, end token.Pos }
	var gone []span
	for i, f := range t.files {
		if t.srcPkgs[t.pkgOfFile[i]].dep == "" {
			continue
		}
		keep := f.Decls[:0]
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if ok {
				fn, _ := t.info.Defs[fd.Name].(*types.Func)
				if fn != nil && !live[fn] && t.unsupportedFns[fn] == nil {
					t.pruned[i] = append(t.pruned[i], fd)
					gone = append(gone, span{fd.Pos(), fd.End()})
					delete(t.funcs, fn)
					continue
				}
			}
			keep = append(keep, d)
		}
		f.Decls = keep
	}
	if len(gone) == 0 {
		return
	}
	in := func(p token.Pos) bool {
		for _, s := range gone {
			if s.pos <= p && p < s.end {
				return true
			}
		}
		return false
	}
	list := t.funcList[:0]
	for _, fn := range t.funcList {
		if t.funcs[fn] != nil {
			list = append(list, fn)
		}
	}
	t.funcList = list
	for v, ids := range t.uses {
		kept := ids[:0]
		for _, id := range ids {
			if !in(id.Pos()) {
				kept = append(kept, id)
			}
		}
		if len(kept) == 0 {
			delete(t.uses, v)
		} else {
			t.uses[v] = kept
		}
	}
	dirs := t.directives[:0]
	for _, d := range t.directives {
		if d.Node == nil || !in(d.Node.Pos()) {
			dirs = append(dirs, d)
		}
	}
	t.directives = dirs
	t.findDroppedImports()
}

// genPruned removes the pruned declarations of file f from the output.
func (t *translator) genPruned(fi int) {
	for _, fd := range t.pruned[fi] {
		start := fd.Pos()
		if fd.Doc != nil {
			start = fd.Doc.Pos()
		}
		t.replaceRange(start, fd.End(), "")
	}
}
