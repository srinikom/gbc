package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strconv"
	"strings"
)

// Type aliases (docs/design/0072-translator-corpus-gaps-4.md decision 6).
// An alias `type A = T` (generic ones included) is a second name for T:
// it is rewritten away in the Go source, before anything else is planned
// (as the self-referential slice fields of offsetfields.go are), so the
// rest of the translator and GBC's checkers only ever see T:
//
//	type P = point            -> (removed)
//	var p P = P{1, 2}         -> var p point = point{1, 2}
//	type Pr[T any] = pair[T]  -> (removed)
//	Pr[string]{"a", "b"}      -> pair[string]{"a", "b"}
//	syncmap.Map (an importer) -> sync.Map (import "sync" added)
//
// Methods, modes and directives belong to T. An exported alias needs no
// summary entry: its importers are type-checked with the alias's package
// (from source), so they resolve it as Go does. An import used only by
// removed aliases is removed; one a rewritten use needs is added.
// Aliases are rewritten only in the packages being translated (the
// standard library's own aliases, such as os.FileMode, are declared by
// GBC's library, 0014), and not when lowering the library itself. An
// alias that cannot be written as its target in every use (embedded as a
// field, whose name would change; a target unexported in another
// package) is left as it is, and GBC rejects its declaration.

// planAliases adds the alias rewrites to uses.
func (t *translator) planAliases(uses map[int][]offsetUse) {
	if t.opts.StdPath != "" {
		return
	}
	type aliasUse struct {
		node ast.Node // the type expression: A, pkg.A, A[args], pkg.A[args]
		file int
	}
	var objs []*types.TypeName // in source order of their first use or declaration
	seen := map[*types.TypeName]bool{}
	declNode := map[*types.TypeName]ast.Node{} // the node removed with it
	declFile := map[*types.TypeName]int{}
	aUses := map[*types.TypeName][]aliasUse{}
	bad := map[*types.TypeName]bool{}
	pkgUses := map[*types.PkgName][]*ast.Ident{}
	type aliasGroup struct {
		node ast.Node
		file int
	}
	var groups []aliasGroup
	add := func(o *types.TypeName) {
		if !seen[o] {
			seen[o] = true
			objs = append(objs, o)
		}
	}
	for fi, f := range t.files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			parent := func(k int) ast.Node {
				if len(stack) > k {
					return stack[len(stack)-1-k]
				}
				return nil
			}
			switch x := n.(type) {
			case *ast.GenDecl:
				all := x.Tok == token.TYPE && len(x.Specs) > 1
				for _, sp := range x.Specs {
					if ts, ok := sp.(*ast.TypeSpec); !ok || !ts.Assign.IsValid() {
						all = false
					} else if o, _ := t.info.Defs[ts.Name].(*types.TypeName); o == nil || !o.IsAlias() {
						all = false
					}
				}
				if all {
					var d ast.Node = x // type ( A = T; B = U ): the whole group goes
					if ds, ok := parent(0).(*ast.DeclStmt); ok {
						d = ds
					}
					groups = append(groups, aliasGroup{d, fi})
				}
			case *ast.TypeSpec:
				if !x.Assign.IsValid() {
					break
				}
				o, _ := t.info.Defs[x.Name].(*types.TypeName)
				if o == nil || !o.IsAlias() {
					break
				}
				add(o)
				declFile[o] = fi
				declNode[o] = x
				if gd, ok := parent(0).(*ast.GenDecl); ok && len(gd.Specs) == 1 && !gd.Lparen.IsValid() {
					declNode[o] = gd
					if ds, ok := parent(1).(*ast.DeclStmt); ok {
						declNode[o] = ds
					}
				}
			case *ast.Ident:
				if pn, ok := t.info.Uses[x].(*types.PkgName); ok {
					pkgUses[pn] = append(pkgUses[pn], x)
				}
				o, ok := t.info.Uses[x].(*types.TypeName)
				if !ok || !o.IsAlias() || o.Pkg() == nil || !t.localPkgs[o.Pkg()] {
					break
				}
				add(o)
				var node ast.Node = x
				k := 0
				if se, ok := parent(0).(*ast.SelectorExpr); ok && se.Sel == x {
					node, k = se, 1
				}
				switch p := parent(k).(type) {
				case *ast.IndexExpr:
					if p.X == node {
						node, k = p, k+1
					}
				case *ast.IndexListExpr:
					if p.X == node {
						node, k = p, k+1
					}
				}
				q, qk := parent(k), k
				if st, ok := q.(*ast.StarExpr); ok && st.X == node {
					q, qk = parent(k+1), k+1
				}
				if fl, ok := q.(*ast.Field); ok && len(fl.Names) == 0 {
					if _, inStruct := parent(qk + 2).(*ast.StructType); inStruct {
						bad[o] = true // an embedded field named after the alias
					}
				}
				aUses[o] = append(aUses[o], aliasUse{node: node, file: fi})
			}
			stack = append(stack, n)
			return true
		})
	}
	if len(objs) == 0 {
		return
	}
	// uses inside a removed declaration (type A = B, both aliases) go
	// with it
	inDecl := func(n ast.Node) bool {
		for _, d := range declNode {
			if d.Pos() <= n.Pos() && n.End() <= d.End() {
				return true
			}
		}
		return false
	}
	// render each use; an alias with a use that cannot be written is
	// left as it is
	type rendered struct {
		node ast.Node
		text string
	}
	out := map[*types.TypeName][]rendered{}
	need := map[int]map[string]string{} // file -> import path -> name
	for _, o := range objs {
		if bad[o] {
			return // GBC rejects the declaration left: rewrite nothing
		}
		var rs []rendered
		adds := map[int]map[string]string{}
		ok := true
		for _, u := range aUses[o] {
			if inDecl(u.node) {
				continue
			}
			tv, has := t.info.Types[u.node.(ast.Expr)]
			ty := o.Type()
			if has && tv.Type != nil {
				ty = tv.Type
			}
			s, imps, good := t.aliasTarget(ty, u.file)
			if !good {
				ok = false
				break
			}
			for p, n := range imps {
				if adds[u.file] == nil {
					adds[u.file] = map[string]string{}
				}
				if adds[u.file][p] == "" {
					adds[u.file][p] = n
				}
			}
			rs = append(rs, rendered{node: u.node, text: s})
		}
		if !ok {
			return
		}
		out[o] = rs
		for fi, m := range adds {
			if need[fi] == nil {
				need[fi] = map[string]string{}
			}
			for p, n := range m {
				if need[fi][p] == "" {
					need[fi][p] = n
				}
			}
		}
	}
	// the rewritten ranges, to find imports left unused
	type rng struct{ lo, hi token.Pos }
	var gone []rng
	for _, o := range objs {
		for _, r := range out[o] {
			text := r.text
			uses[t.fileIndex(r.node.Pos())] = append(uses[t.fileIndex(r.node.Pos())], offsetUse{node: r.node, gen: func(*offsetRender) string { return text }})
			gone = append(gone, rng{r.node.Pos(), r.node.End()})
		}
		if d := declNode[o]; d != nil {
			uses[declFile[o]] = append(uses[declFile[o]], offsetUse{node: d, gen: func(*offsetRender) string { return "" }})
			gone = append(gone, rng{d.Pos(), d.End()})
		}
	}
	for _, g := range groups {
		uses[g.file] = append(uses[g.file], offsetUse{node: g.node, gen: func(*offsetRender) string { return "" }})
	}
	inGone := func(p token.Pos) bool {
		for _, g := range gone {
			if g.lo <= p && p < g.hi {
				return true
			}
		}
		return false
	}
	for fi, f := range t.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.IMPORT {
				continue
			}
			for _, sp := range gd.Specs {
				is := sp.(*ast.ImportSpec)
				var pn *types.PkgName
				if is.Name != nil {
					pn, _ = t.info.Defs[is.Name].(*types.PkgName)
				} else {
					pn, _ = t.info.Implicits[is].(*types.PkgName)
				}
				if pn == nil || len(pkgUses[pn]) == 0 {
					continue
				}
				left := false
				for _, id := range pkgUses[pn] {
					if !inGone(id.Pos()) {
						left = true
						break
					}
				}
				if left {
					continue
				}
				if _, ok := need[fi][pn.Imported().Path()]; ok {
					continue // still needed by a rewritten use
				}
				var node ast.Node = is
				if len(gd.Specs) == 1 && !gd.Lparen.IsValid() {
					node = gd
				}
				uses[fi] = append(uses[fi], offsetUse{node: node, gen: func(*offsetRender) string { return "" }})
			}
		}
		var paths []string
		for p, n := range need[fi] {
			if n != "" {
				paths = append(paths, p) // not imported yet
			}
		}
		if len(paths) == 0 {
			continue
		}
		sort.Strings(paths)
		text := f.Name.Name + "\n\nimport ("
		for _, p := range paths {
			text += "\n\t" + strconv.Quote(p)
		}
		text += "\n)"
		uses[fi] = append(uses[fi], offsetUse{node: f.Name, gen: func(*offsetRender) string { return text }})
	}
}

// aliasTarget renders ty, without the aliases of translated packages,
// in file fi; it also returns the packages the text names (path ->
// name, "" when fi imports it already). ok is false when the type cannot be named there (an
// unexported type of another package).
func (t *translator) aliasTarget(ty types.Type, fi int) (s string, imps map[string]string, ok bool) {
	ty = t.unaliasLocal(ty)
	own := t.pkgs[t.pkgOfFile[fi]]
	ok = true
	var check func(types.Type)
	seen := map[types.Type]bool{}
	check = func(ty types.Type) {
		if seen[ty] {
			return
		}
		seen[ty] = true
		switch u := ty.(type) {
		case *types.Named:
			if o := u.Obj(); o.Pkg() != nil && o.Pkg() != own && !o.Exported() {
				ok = false
			}
			for i := 0; i < u.TypeArgs().Len(); i++ {
				check(u.TypeArgs().At(i))
			}
		case *types.Pointer:
			check(u.Elem())
		case *types.Slice:
			check(u.Elem())
		case *types.Array:
			check(u.Elem())
		case *types.Map:
			check(u.Key())
			check(u.Elem())
		case *types.Chan:
			check(u.Elem())
		case *types.Signature:
			for _, tup := range []*types.Tuple{u.Params(), u.Results()} {
				for i := 0; i < tup.Len(); i++ {
					check(tup.At(i).Type())
				}
			}
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				if f := u.Field(i); f.Pkg() != nil && f.Pkg() != own && !f.Exported() {
					ok = false
				}
				check(u.Field(i).Type())
			}
		}
	}
	check(ty)
	if !ok {
		return "", nil, false
	}
	f := t.files[fi]
	qual := func(p *types.Package) string {
		if p == own {
			return ""
		}
		for _, is := range f.Imports {
			if path, _ := strconv.Unquote(is.Path.Value); path == p.Path() {
				if is.Name != nil {
					if is.Name.Name == "_" || is.Name.Name == "." {
						continue
					}
					return is.Name.Name
				}
				if imps == nil {
					imps = map[string]string{}
				}
				imps[p.Path()] = "" // imported already
				return p.Name()
			}
		}
		if imps == nil {
			imps = map[string]string{}
		}
		imps[p.Path()] = p.Name()
		return p.Name()
	}
	s = types.TypeString(ty, qual)
	if strings.Contains(s, "invalid type") {
		return "", nil, false
	}
	return s, imps, true
}

// unaliasLocal returns ty with every alias declared in a translated
// package replaced by its target, at any depth.
func (t *translator) unaliasLocal(ty types.Type) types.Type {
	switch u := ty.(type) {
	case *types.Alias:
		if o := u.Obj(); o.Pkg() != nil && t.localPkgs[o.Pkg()] {
			return t.unaliasLocal(types.Unalias(u))
		}
		return u
	case *types.Pointer:
		if e := t.unaliasLocal(u.Elem()); e != u.Elem() {
			return types.NewPointer(e)
		}
	case *types.Slice:
		if e := t.unaliasLocal(u.Elem()); e != u.Elem() {
			return types.NewSlice(e)
		}
	case *types.Array:
		if e := t.unaliasLocal(u.Elem()); e != u.Elem() {
			return types.NewArray(e, u.Len())
		}
	case *types.Map:
		k, e := t.unaliasLocal(u.Key()), t.unaliasLocal(u.Elem())
		if k != u.Key() || e != u.Elem() {
			return types.NewMap(k, e)
		}
	case *types.Chan:
		if e := t.unaliasLocal(u.Elem()); e != u.Elem() {
			return types.NewChan(u.Dir(), e)
		}
	case *types.Named:
		ta := u.TypeArgs()
		if ta.Len() == 0 {
			return u
		}
		var args []types.Type
		changed := false
		for i := 0; i < ta.Len(); i++ {
			a := t.unaliasLocal(ta.At(i))
			changed = changed || a != ta.At(i)
			args = append(args, a)
		}
		if changed {
			if n, err := types.Instantiate(nil, u.Origin(), args, false); err == nil {
				return n
			}
		}
	case *types.Signature:
		p, pc := t.unaliasTuple(u.Params())
		r, rc := t.unaliasTuple(u.Results())
		if pc || rc {
			return types.NewSignatureType(nil, nil, nil, p, r, u.Variadic())
		}
	case *types.Struct:
		var fs []*types.Var
		var tags []string
		changed := false
		for i := 0; i < u.NumFields(); i++ {
			f := u.Field(i)
			ft := t.unaliasLocal(f.Type())
			changed = changed || ft != f.Type()
			fs = append(fs, types.NewField(f.Pos(), f.Pkg(), f.Name(), ft, f.Embedded()))
			tags = append(tags, u.Tag(i))
		}
		if changed {
			return types.NewStruct(fs, tags)
		}
	}
	return ty
}

func (t *translator) unaliasTuple(tup *types.Tuple) (*types.Tuple, bool) {
	if tup == nil {
		return nil, false
	}
	var vs []*types.Var
	changed := false
	for i := 0; i < tup.Len(); i++ {
		v := tup.At(i)
		vt := t.unaliasLocal(v.Type())
		changed = changed || vt != v.Type()
		vs = append(vs, types.NewParam(v.Pos(), v.Pkg(), v.Name(), vt))
	}
	return types.NewTuple(vs...), changed
}
