package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// container/list handles (M74, docs/design/0067-linked-containers.md):
// GBC's list owns its nodes in an arena and a *list.Element is a handle
// (list.Element, Copy, the zero value is nil) that cannot reach its
// list. Go's element operations become list-centric calls on the list
// the element belongs to, found in the enclosing function (decision 3):
//
//	e == nil / e != nil      e.IsNil() / !e.IsNil()
//	e == f                   e.Equal(f)
//	nil (a *list.Element)    list.Element{}
//	e.Next(), e.Prev()       L.Next(e), L.Prev(e)
//	e.Value (read)           L.Value(e)          ref[any]
//	e.Value (written through) L.ValueMut(e)      mut[any]
//	e.Value = x              L.SetValue(e, x)
//	l.Remove(e) (statement)  l.Detach(e)         the value stays readable
//	list.New().Init()        list.New()          (GBC's Init returns nothing)
//
// A wrong choice of L is caught at run time by the handle's identity
// check (a panic), never by reading another list's memory.

// isListElem reports whether ty is Go's *container/list.Element.
func isListElem(ty types.Type) bool {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return false
	}
	return isStdNamed(p.Elem(), "container/list", "Element")
}

// isListType reports whether ty is container/list's List or *List.
func isListType(ty types.Type) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	return isStdNamed(ty, "container/list", "List")
}

func isStdNamed(ty types.Type, pkg, name string) bool {
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == pkg && n.Obj().Name() == name
}

// listMakers are the List methods returning an element of their list;
// listTakers take elements of their list.
var (
	listMakers = map[string]bool{"Front": true, "Back": true, "PushBack": true, "PushFront": true, "InsertBefore": true, "InsertAfter": true}
	listTakers = map[string]bool{"Remove": true, "MoveToFront": true, "MoveToBack": true, "MoveBefore": true, "MoveAfter": true, "InsertBefore": true, "InsertAfter": true}
)

// listScope is the list inference of one function declaration
// (closures included).
type listScope struct {
	decl  *ast.FuncDecl
	assig map[*types.Var][]ast.Expr      // values assigned to element variables
	used  map[*types.Var]map[string]bool // lists element variables are passed to
	lists []string                       // list-typed locals, parameters and receiver fields, sorted
	memo  map[*types.Var]map[string]bool // computed lists of element variables
	busy  map[*types.Var]bool
}

// listText returns the source of a list expression usable at any use in
// the function (an identifier or a selector chain of identifiers), or "".
func (t *translator) listText(x ast.Expr) string {
	switch x := unparen(x).(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		if s := t.listText(x.X); s != "" {
			return s + "." + x.Sel.Name
		}
	case *ast.StarExpr:
		return t.listText(x.X)
	}
	return ""
}

func (t *translator) newListScope(fd *ast.FuncDecl) *listScope {
	s := &listScope{decl: fd, assig: map[*types.Var][]ast.Expr{}, used: map[*types.Var]map[string]bool{}, memo: map[*types.Var]map[string]bool{}, busy: map[*types.Var]bool{}}
	elemVar := func(x ast.Expr) *types.Var {
		id, ok := unparen(x).(*ast.Ident)
		if !ok {
			return nil
		}
		v, _ := t.info.ObjectOf(id).(*types.Var)
		if v == nil || !isListElem(v.Type()) {
			return nil
		}
		return v
	}
	seen := map[string]bool{}
	addList := func(s2 string) {
		if s2 != "" && !seen[s2] {
			seen[s2] = true
			s.lists = append(s.lists, s2)
		}
	}
	// the receiver's list fields
	if fd.Recv != nil && len(fd.Recv.List) == 1 && len(fd.Recv.List[0].Names) == 1 {
		rv, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
		if rv != nil {
			rt := rv.Type()
			if p, ok := rt.(*types.Pointer); ok {
				rt = p.Elem()
			}
			if st, ok := rt.Underlying().(*types.Struct); ok {
				for i := 0; i < st.NumFields(); i++ {
					if isListType(st.Field(i).Type()) {
						addList(rv.Name() + "." + st.Field(i).Name())
					}
				}
			}
		}
	}
	ast.Inspect(fd, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if v, ok := t.info.Defs[n].(*types.Var); ok && isListType(v.Type()) && !v.IsField() {
				addList(n.Name)
			}
		case *ast.AssignStmt:
			if len(n.Lhs) == len(n.Rhs) {
				for i, l := range n.Lhs {
					if v := elemVar(l); v != nil {
						s.assig[v] = append(s.assig[v], n.Rhs[i])
					}
				}
			}
		case *ast.ValueSpec:
			if len(n.Names) == len(n.Values) {
				for i, l := range n.Names {
					if v := elemVar(l); v != nil {
						s.assig[v] = append(s.assig[v], n.Values[i])
					}
				}
			}
		case *ast.CallExpr:
			se, ok := unparen(n.Fun).(*ast.SelectorExpr)
			if !ok || !listTakers[se.Sel.Name] || !isListType(t.typeOf(se.X)) {
				return true
			}
			l := t.listText(se.X)
			if l == "" {
				return true
			}
			for _, a := range n.Args {
				if v := elemVar(a); v != nil {
					if s.used[v] == nil {
						s.used[v] = map[string]bool{}
					}
					s.used[v][l] = true
				}
			}
		}
		return true
	})
	sort.Strings(s.lists)
	return s
}

// listsOf returns the lists element expression x may belong to.
func (t *translator) listsOf(s *listScope, x ast.Expr) map[string]bool {
	switch x := unparen(x).(type) {
	case *ast.CallExpr:
		se, ok := unparen(x.Fun).(*ast.SelectorExpr)
		if !ok {
			return nil
		}
		if listMakers[se.Sel.Name] && isListType(t.typeOf(se.X)) {
			if l := t.listText(se.X); l != "" {
				return map[string]bool{l: true}
			}
			return nil
		}
		if (se.Sel.Name == "Next" || se.Sel.Name == "Prev") && isListElem(t.typeOf(se.X)) {
			return t.listsOf(s, se.X)
		}
	case *ast.Ident:
		v, _ := t.info.ObjectOf(x).(*types.Var)
		if v == nil {
			return nil
		}
		if m, ok := s.memo[v]; ok {
			return m
		}
		if s.busy[v] {
			return nil // v = v.Next(): adds nothing
		}
		s.busy[v] = true
		// where it was made names its list; the lists it was passed to
		// only when nothing made it here (a foreign element passed to
		// another list's methods is Go's no-op)
		m := map[string]bool{}
		for _, r := range s.assig[v] {
			for l := range t.listsOf(s, r) {
				m[l] = true
			}
		}
		if len(m) == 0 {
			for l := range s.used[v] {
				m[l] = true
			}
		}
		s.busy[v] = false
		s.memo[v] = m
		return m
	}
	return nil
}

// listFor names the list of element expression x at a use, or reports
// why it cannot.
func (t *translator) listFor(s *listScope, x ast.Expr) string {
	var m map[string]bool
	if s != nil {
		m = t.listsOf(s, x)
	}
	var ls []string
	for l := range m {
		ls = append(ls, l)
	}
	sort.Strings(ls)
	switch {
	case len(ls) == 1:
		return t.guardedListText(ls[0], x.Pos())
	case len(ls) > 1:
		t.errorf(x.Pos(), "%s may be an element of more than one list (%s); GBC's list elements are handles that reach their values through their list (docs/design/0067-linked-containers.md): use one list per element variable", t.srcOf(x), strings.Join(ls, ", "))
		return ""
	}
	if s != nil && len(s.lists) == 1 {
		return t.guardedListText(s.lists[0], x.Pos())
	}
	t.errorf(x.Pos(), "cannot tell which list %s belongs to; GBC's list elements are handles that reach their values through their list (docs/design/0067-linked-containers.md): use the element in a function that also names its list (where it was made or passed to a list method, or the only list in reach)", t.srcOf(x))
	return ""
}

// guardedListText: list l ("s.waiters") at pos, named through the
// guard when it is a field its mutex guards and pos is in a lock region
// of s (or in a //gbc:locked helper, whose guard is the caller's):
// "_g.waiters" (0072 decision 4). The rewrite of guarded fields
// (mutex.go) works on the AST; a list named in inserted text needs the
// same name.
func (t *translator) guardedListText(l string, pos token.Pos) string {
	recv, field, ok := strings.Cut(l, ".")
	if !ok || strings.Contains(field, ".") {
		return l
	}
	for fv, p := range t.guardedBy {
		if p == nil || p.kind != muField || fv == nil || !fv.IsField() || fv.Name() != field {
			continue
		}
		if r := t.inRegion(p, pos); r != nil && r.recv == recv {
			return r.guard + "." + field
		}
	}
	return l
}

// genListHandles rewrites one file's uses of container/list elements.
func (t *translator) genListHandles(f *ast.File) {
	q := ""
	for _, is := range f.Imports {
		if is.Path.Value == `"container/list"` {
			q = "list"
			if is.Name != nil {
				q = is.Name.Name
			}
		}
	}
	if q == "" || q == "_" || q == "." {
		return
	}
	var scope *listScope
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if n.Body == nil {
				return false
			}
			prev := scope
			scope = t.newListScope(n)
			ast.Inspect(n.Body, visit)
			scope = prev
			return false
		case *ast.BinaryExpr:
			if n.Op != token.EQL && n.Op != token.NEQ {
				return true
			}
			x, y := n.X, n.Y
			if isNilIdent(t, x) {
				x, y = y, x
			}
			if !isNilIdent(t, y) && isListElem(t.typeOf(x)) && isListElem(t.typeOf(y)) {
				// e == f: the same handle
				if n.Op == token.NEQ {
					t.wrapNode(n, "!", "", lvAdapt)
				}
				t.replaceRange(x.End(), y.Pos(), ".Equal(")
				t.wrapNode(y, "", ")", lvClone+1)
				ast.Inspect(x, visit)
				ast.Inspect(y, visit)
				return false
			}
			if !isNilIdent(t, y) || !isListElem(t.typeOf(x)) {
				return true
			}
			if n.Op == token.NEQ {
				t.wrapNode(n, "!", "", lvAdapt)
			}
			if y == n.Y {
				t.replaceRange(x.End(), n.End(), ".IsNil()")
			} else {
				t.replaceRange(n.Pos(), x.Pos(), "")
				t.wrapNode(x, "", ".IsNil()", lvClone+1)
			}
			ast.Inspect(x, visit)
			return false
		case *ast.Ident:
			if n.Name == "nil" && isNilIdent(t, n) {
				if ty := t.contextType(n); ty != nil && isListElem(ty) {
					t.replaceNode(n, q+".Element{}")
				}
			}
		case *ast.ExprStmt:
			call, ok := unparen(n.X).(*ast.CallExpr)
			if !ok {
				return true
			}
			se, ok := unparen(call.Fun).(*ast.SelectorExpr)
			if ok && se.Sel.Name == "Remove" && isListType(t.typeOf(se.X)) {
				t.replaceNode(se.Sel, "Detach")
			}
		case *ast.AssignStmt:
			if len(n.Lhs) == 1 && len(n.Rhs) == 1 && n.Tok == token.ASSIGN {
				if se, ok := unparen(n.Lhs[0]).(*ast.SelectorExpr); ok && se.Sel.Name == "Value" && isListElem(t.typeOf(se.X)) {
					l := t.listFor(scope, se.X)
					if l == "" {
						return false
					}
					t.wrapNode(n, l+".SetValue(", ")", lvAdapt)
					t.replaceRange(se.X.End(), n.Rhs[0].Pos(), ", ")
					ast.Inspect(se.X, visit)
					ast.Inspect(n.Rhs[0], visit)
					return false
				}
			}
		case *ast.CallExpr:
			se, ok := unparen(n.Fun).(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch {
			case isListElem(t.typeOf(se.X)) && (se.Sel.Name == "Next" || se.Sel.Name == "Prev") && len(n.Args) == 0:
				l := t.listFor(scope, se.X)
				if l == "" {
					return false
				}
				t.wrapNode(n, l+"."+se.Sel.Name+"(", "", lvAdapt)
				t.replaceRange(se.X.End(), n.End(), ")")
				ast.Inspect(se.X, visit)
				return false
			case isListType(t.typeOf(se.X)) && se.Sel.Name == "Init" && len(n.Args) == 0:
				if _, stmt := t.parent[n].(*ast.ExprStmt); stmt {
					return true
				}
				if c, ok := unparen(se.X).(*ast.CallExpr); ok {
					if fs, ok := unparen(c.Fun).(*ast.SelectorExpr); ok && fs.Sel.Name == "New" && t.isPkgSel(fs.X, "container/list") {
						t.replaceRange(se.X.End(), n.End(), "") // list.New().Init(): list.New()
						return true
					}
				}
				t.errorf(n.Pos(), "the result of (*list.List).Init is not provided by GBC (GBC's Init returns nothing, docs/design/0067-linked-containers.md); call %s.Init() as a statement", t.srcOf(se.X))
				return false
			}
		case *ast.SelectorExpr:
			if n.Sel.Name != "Value" || !isListElem(t.typeOf(n.X)) {
				return true
			}
			l := t.listFor(scope, n.X)
			if l == "" {
				return false
			}
			acc := ".Value("
			if t.listValueWritten(n) {
				acc = ".ValueMut("
			} else if out := t.listValueCopy(n); out != nil {
				// a string field read out of the borrowed value where Go
				// copies it: an exact copy
				t.wrapNode(out, "clone(", ")", lvClone)
			}
			t.wrapNode(n, l+acc, "", lvAdapt)
			t.replaceRange(n.X.End(), n.End(), ")")
			ast.Inspect(n.X, visit)
			return false
		}
		return true
	}
	ast.Inspect(f, visit)
}

// listValueWritten reports whether the e.Value selector sel is written
// through: the base of an assignment or increment (e.Value.(*T).f = x),
// or bound to a variable that is (ent := e.Value.(*T); ent.f = x).
func (t *translator) listValueWritten(sel *ast.SelectorExpr) bool {
	var cur ast.Node = sel
	for {
		p := t.parent[cur]
		switch p := p.(type) {
		case *ast.ParenExpr, *ast.TypeAssertExpr, *ast.StarExpr, *ast.IndexExpr:
			cur = p
			continue
		case *ast.SelectorExpr:
			if p.X == cur {
				cur = p
				continue
			}
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if l == cur {
					return true
				}
			}
			if len(p.Lhs) == len(p.Rhs) {
				for i, r := range p.Rhs {
					if r == cur && cur != ast.Node(sel) {
						if id, ok := p.Lhs[i].(*ast.Ident); ok {
							if v, ok := t.info.ObjectOf(id).(*types.Var); ok && t.effects(v)&effMut != 0 {
								return true
							}
						}
					}
				}
			}
		case *ast.IncDecStmt:
			return true
		case *ast.UnaryExpr:
			return p.Op == token.AND
		}
		return false
	}
}

func isNilIdent(t *translator, x ast.Expr) bool {
	id, ok := unparen(x).(*ast.Ident)
	if !ok || id.Name != "nil" {
		return false
	}
	_, isNil := t.info.ObjectOf(id).(*types.Nil)
	return isNil
}

// isPkgSel reports whether x names the imported package path.
func (t *translator) isPkgSel(x ast.Expr, path string) bool {
	id, ok := x.(*ast.Ident)
	if !ok {
		return false
	}
	pn, ok := t.info.ObjectOf(id).(*types.PkgName)
	return ok && pn.Imported().Path() == path
}

// listValueCopy returns the outermost field selection out of a read of
// e.Value (e.Value.(*T).f.g) when it is not Copy, can be copied exactly
// and is used where Go copies it (stored, appended, returned, sent), or
// nil: the value is borrowed from the list, so GBC copies it there.
func (t *translator) listValueCopy(sel *ast.SelectorExpr) ast.Expr {
	var cur ast.Expr = sel
	field := false
	for {
		switch p := t.parent[cur].(type) {
		case *ast.ParenExpr:
			cur = p
			continue
		case *ast.TypeAssertExpr:
			cur = p
			continue
		case *ast.SelectorExpr:
			if p.X == cur {
				cur, field = p, true
				continue
			}
		}
		break
	}
	ty := t.typeOf(cur)
	if !field || isCopy(ty) || !t.exactClone(ty) {
		return nil
	}
	switch p := t.parent[cur].(type) {
	case *ast.AssignStmt:
		for _, r := range p.Rhs {
			if r == cur {
				return cur
			}
		}
	case *ast.ValueSpec, *ast.ReturnStmt, *ast.CompositeLit, *ast.KeyValueExpr:
		if kv, ok := p.(*ast.KeyValueExpr); ok && kv.Key == cur {
			return nil
		}
		return cur
	case *ast.SendStmt:
		if p.Value == cur {
			return cur
		}
	case *ast.CallExpr:
		if id, ok := unparen(p.Fun).(*ast.Ident); ok && id.Name == "append" && len(p.Args) > 0 && p.Args[0] != cur {
			if _, ok := t.info.ObjectOf(id).(*types.Builtin); ok {
				return cur
			}
		}
	}
	return nil
}
