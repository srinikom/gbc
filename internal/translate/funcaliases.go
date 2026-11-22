package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Function aliases (M37, docs/design/0032-shared-closures.md decision 7).
// Go programs often give a function a short name,
//
//	var p = fmt.Println      // package level
//	p := fmt.Println         // or local
//
// GBC package-level variables cannot hold func values (calling one needs
// exclusive access, 0004), and a call through a local fmt value borrows
// its arguments where Go's ...any parameter would make the translator box
// them. When such a variable is bound to a named function (a package
// function, fmt's print functions included) and never assigned or
// addressed, it is only another name for that function: the declaration
// is removed and every use is replaced by the function (p("x") becomes
// fmt.Println("x")), which GBC compiles as a direct call. A package-level
// alias used in another file is left alone (import names may differ).

type funcAlias struct {
	decl ast.Node          // the declaration or statement to remove
	doc  *ast.CommentGroup // its doc comment (package level)
	val  ast.Expr          // the function
}

// planFuncAliases finds the aliases to inline.
func (t *translator) planFuncAliases() {
	t.funcAliases = map[*types.Var]*funcAlias{}
	add := func(fi int, name *ast.Ident, val ast.Expr, a *funcAlias) {
		v, _ := t.info.Defs[name].(*types.Var)
		if v == nil || !t.namedFunc(val) {
			return
		}
		for _, id := range t.uses[v] {
			if t.fileIndex(id.Pos()) != fi || t.useEffect(id)&(effMut|effLocal|effReassign) != 0 || t.isAddrOf(id) {
				return
			}
			if as, isAssign := t.parent[id].(*ast.AssignStmt); isAssign {
				for _, l := range as.Lhs {
					if l == ast.Expr(id) {
						return
					}
				}
			}
		}
		a.val = val
		t.funcAliases[v] = a
	}
	single := func(gd *ast.GenDecl) *ast.ValueSpec {
		if gd.Tok != token.VAR || len(gd.Specs) != 1 {
			return nil
		}
		vs := gd.Specs[0].(*ast.ValueSpec)
		if len(vs.Names) != 1 || len(vs.Values) != 1 || vs.Type != nil {
			return nil
		}
		return vs
	}
	for fi, f := range t.files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				if vs := single(d); vs != nil {
					add(fi, vs.Names[0], vs.Values[0], &funcAlias{decl: d, doc: d.Doc})
				}
			case *ast.FuncDecl:
				if d.Body == nil {
					continue
				}
				ast.Inspect(d.Body, func(n ast.Node) bool {
					switch s := n.(type) {
					case *ast.AssignStmt:
						if s.Tok == token.DEFINE && len(s.Lhs) == 1 && len(s.Rhs) == 1 {
							if id, ok := s.Lhs[0].(*ast.Ident); ok {
								if _, isBlock := t.parent[s].(*ast.BlockStmt); isBlock {
									add(fi, id, s.Rhs[0], &funcAlias{decl: s})
								}
							}
						}
					case *ast.DeclStmt:
						if gd, ok := s.Decl.(*ast.GenDecl); ok {
							if vs := single(gd); vs != nil {
								add(fi, vs.Names[0], vs.Values[0], &funcAlias{decl: s})
							}
						}
					}
					return true
				})
			}
		}
	}
}

// namedFunc reports whether e denotes a package-level function (F or
// pkg.F), not a method or a variable.
func (t *translator) namedFunc(e ast.Expr) bool {
	var id *ast.Ident
	switch x := unparen(e).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		pk, ok := x.X.(*ast.Ident)
		if !ok {
			return false
		}
		if _, isPkg := t.info.Uses[pk].(*types.PkgName); !isPkg {
			return false
		}
		id = x.Sel
	default:
		return false
	}
	fn, ok := t.info.Uses[id].(*types.Func)
	if !ok {
		return false
	}
	sig, _ := fn.Type().(*types.Signature)
	return sig != nil && sig.Recv() == nil && sig.TypeParams() == nil
}

// aliasOf returns the function an inlined alias e stands for, or nil.
func (t *translator) aliasOf(e ast.Expr) ast.Expr {
	id, ok := unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := t.info.Uses[id].(*types.Var)
	if !ok || t.funcAliases[v] == nil {
		return nil
	}
	return t.funcAliases[v].val
}

// genFuncAliases rewrites the planned aliases in one file.
func (t *translator) genFuncAliases(f *ast.File) {
	if len(t.funcAliases) == 0 {
		return
	}
	fi := t.fileIndex(f.Pos())
	var vars []*types.Var // in source order: deterministic edits
	for v, a := range t.funcAliases {
		if t.fileIndex(a.decl.Pos()) == fi {
			vars = append(vars, v)
		}
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].Pos() < vars[j].Pos() })
	for _, v := range vars {
		a := t.funcAliases[v]
		if a.doc != nil {
			t.replaceNode(a.doc, "") // the comment describes the alias
		}
		t.replaceNode(a.decl, "")
	}
	ast.Inspect(f, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		if val := t.aliasOf(id); val != nil {
			t.replaceNode(id, t.srcOf(val))
			t.markHandled(id)
		}
		return true
	})
}
