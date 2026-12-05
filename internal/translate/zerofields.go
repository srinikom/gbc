package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Empty views and definite initialization
// (docs/design/0052-owning-struct-fields.md decisions 1, 2).
//
// A borrowing view field left unset in a literal, or by var s S, is the
// empty view: a view of a zero-length package-level array declared next
// to the struct (var gbcNone_S_f [0]T), which borrows nothing and is
// valid for every lifetime (Rust's &[]). Fields without an empty value
// (mutview, ref, mut) must be set: by the literal, or, for var s S, by
// the field assignments that immediately follow the declaration, which
// become one literal s := S{f: e, ...}.

// unsetField is a borrowing field a literal leaves unset.
type unsetField struct {
	lit *ast.CompositeLit
	fi  int
}

// defInit is a var declaration initialized by the field assignments
// after it.
type defInit struct {
	bs   *borrowStruct
	spec *ast.ValueSpec
	name string
	run  []*ast.AssignStmt // s.f = e, in source order
}

// emptyName is the package-level empty array of field fi of bs.
func emptyName(bs *borrowStruct, fi int) string {
	st := bs.obj.Type().Underlying().(*types.Struct)
	return "gbcNone_" + bs.obj.Name() + "_" + st.Field(fi).Name()
}

// canEmpty reports whether field fi of bs may be the empty view: a
// read-only slice field of a non-generic struct of the package the use
// is in (the array is unexported).
func (t *translator) canEmpty(bs *borrowStruct, fi int, at token.Pos) bool {
	if bs.fields[fi] != mView {
		return false
	}
	if n, ok := bs.obj.Type().(*types.Named); ok && n.TypeParams() != nil {
		return false
	}
	f := t.fileIndex(at)
	return f >= 0 && t.pkgs[t.pkgOfFile[f]] == bs.obj.Pkg()
}

// planZeroFields decides the unset fields and zero declarations of the
// borrowing structs once their field modes are known.
func (t *translator) planZeroFields() {
	var objs []*types.TypeName
	for obj := range t.borrowStructs {
		objs = append(objs, obj)
	}
	sort.Slice(objs, func(i, j int) bool { return objs[i].Pos() < objs[j].Pos() })
	for _, obj := range objs {
		t.planZeroFieldsOf(t.borrowStructs[obj], nil)
	}
}

// planZeroFieldsOf plans the unset fields and zero declarations of bs;
// for a rejected struct (only != nil) it checks only the fields that
// were stored borrowed data.
func (t *translator) planZeroFieldsOf(bs *borrowStruct, only map[int]bool) {
	st := bs.obj.Type().Underlying().(*types.Struct)
	if only != nil {
		for fi := range bs.fields {
			if !only[fi] {
				delete(bs.fields, fi)
			}
		}
	}
	for _, u := range bs.unset {
		if _, isB := bs.fields[u.fi]; !isB {
			continue
		}
		if bs.maybe[u.fi] {
			continue // a maybe field's zero value is the owned empty slice (0052 decision 4b)
		}
		if t.canEmpty(bs, u.fi, u.lit.Pos()) {
			t.emptyFields[u.lit] = append(t.emptyFields[u.lit], u.fi)
			bs.empty[u.fi] = true
			continue
		}
		t.errorf(u.lit.Pos(), "%s literal leaves %s unset; a borrowing field must refer to something%s", bs.obj.Name(), st.Field(u.fi).Name(), t.noEmptyWhy(bs, u.fi))
	}
	for _, spec := range bs.zeros {
		t.planZeroDecl(bs, spec)
	}
}

// noEmptyWhy explains why a field has no empty value.
func (t *translator) noEmptyWhy(bs *borrowStruct, fi int) string {
	switch bs.fields[fi] {
	case mMutView:
		return " (it is written through, and only a read-only slice field can be left empty)"
	case mRef, mMut:
		return " (a pointer field has no empty value)"
	}
	return ""
}

// planZeroDecl plans var s S: an empty literal when every borrowing
// field can be empty, else the run of field assignments after it.
func (t *translator) planZeroDecl(bs *borrowStruct, spec *ast.ValueSpec) {
	st := bs.obj.Type().Underlying().(*types.Struct)
	name := spec.Names[0].Name
	var need []int // fields without an empty value
	for _, fi := range sortedFields(bs) {
		if !t.canEmpty(bs, fi, spec.Pos()) {
			need = append(need, fi)
		}
	}
	if len(need) == 0 {
		t.zeroDecls[spec] = bs
		for _, fi := range sortedFields(bs) {
			bs.empty[fi] = true
		}
		return
	}
	fail := func(fi int) {
		f := st.Field(fi).Name()
		t.errorf(spec.Names[0].Pos(), "%s has no zero value (var %s): set %s.%s in the statements right after the declaration, before any other use of %s%s", bs.obj.Name(), name, name, f, name, t.noEmptyWhy(bs, fi))
	}
	gd, _ := t.parent[spec].(*ast.GenDecl)
	ds, _ := t.parent[gd].(*ast.DeclStmt)
	if gd == nil || ds == nil || len(gd.Specs) != 1 || spec.Type == nil {
		fail(need[0])
		return
	}
	v, _ := t.info.Defs[spec.Names[0]].(*types.Var)
	var list []ast.Stmt
	switch b := t.parent[ds].(type) {
	case *ast.BlockStmt:
		list = b.List
	case *ast.CaseClause:
		list = b.Body
	case *ast.CommClause:
		list = b.Body
	}
	at := -1
	for i, s := range list {
		if s == ds {
			at = i
		}
	}
	set := map[int]bool{}
	var run []*ast.AssignStmt
	missing := func() int {
		for _, fi := range need {
			if !set[fi] {
				return fi
			}
		}
		return -1
	}
	for i := at + 1; at >= 0 && i < len(list) && missing() >= 0; i++ {
		as, ok := list[i].(*ast.AssignStmt)
		if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			break
		}
		sel, ok := unparen(as.Lhs[0]).(*ast.SelectorExpr)
		if !ok {
			break
		}
		id, ok := unparen(sel.X).(*ast.Ident)
		if !ok || t.info.Uses[id] != v {
			break
		}
		fi := t.fieldIndex(bs.obj, sel.Sel.Name)
		if fi < 0 || set[fi] || t.mentionsVar(as.Rhs[0], v) {
			break
		}
		set[fi] = true
		run = append(run, as)
	}
	if fi := missing(); fi >= 0 {
		fail(fi)
		return
	}
	for _, fi := range sortedFields(bs) {
		if !set[fi] && t.canEmpty(bs, fi, spec.Pos()) {
			bs.empty[fi] = true
		}
	}
	t.defInits[ds] = &defInit{bs: bs, spec: spec, name: name, run: run}
}

// mentionsVar reports whether n uses v.
func (t *translator) mentionsVar(n ast.Node, v *types.Var) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok && t.info.Uses[id] == v {
			found = true
		}
		return !found
	})
	return found
}

// emptyElts renders "f: gbcNone_S_f[:]" for the given fields.
func emptyElts(bs *borrowStruct, fis []int) []string {
	st := bs.obj.Type().Underlying().(*types.Struct)
	var out []string
	for _, fi := range fis {
		out = append(out, st.Field(fi).Name()+": "+emptyName(bs, fi)+"[:]")
	}
	return out
}

// genZeroFields rewrites the literals, declarations and assignment runs
// planned by planZeroFields in file f.
func (t *translator) genZeroFields(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			fis := t.emptyFields[n]
			if len(fis) == 0 {
				return true
			}
			bs := t.borrowStructs[t.typeOf(n).(*types.Named).Obj()]
			if bs == nil {
				return true // rejected (reported)
			}
			text := strings.Join(emptyElts(bs, fis), ", ")
			if len(n.Elts) > 0 {
				t.insertAt(n.Elts[len(n.Elts)-1].End(), ", "+text)
			} else {
				t.insertAt(n.Rbrace, text)
			}
		case *ast.ValueSpec:
			bs := t.zeroDecls[n]
			if bs == nil || t.borrowStructs[bs.obj] == nil {
				return true
			}
			var fis []int
			for _, fi := range sortedFields(bs) {
				fis = append(fis, fi)
			}
			t.replaceRange(n.Names[0].End(), n.Type.End(), " = "+t.srcOf(n.Type)+"{"+strings.Join(emptyElts(bs, fis), ", ")+"}")
		case *ast.DeclStmt:
			di := t.defInits[n]
			if di == nil || t.borrowStructs[di.bs.obj] == nil {
				return true
			}
			t.replaceNode(n, "")
			set := map[int]bool{}
			for i, as := range di.run {
				sel := unparen(as.Lhs[0]).(*ast.SelectorExpr)
				set[t.fieldIndex(di.bs.obj, sel.Sel.Name)] = true
				if i == 0 {
					t.replaceRange(as.Pos(), as.Rhs[0].Pos(), di.name+" := "+t.srcOf(di.spec.Type)+"{"+sel.Sel.Name+": ")
				} else {
					t.replaceRange(di.run[i-1].Rhs[0].End(), as.Rhs[0].Pos(), ", "+sel.Sel.Name+": ")
				}
			}
			var rest []int
			for _, fi := range sortedFields(di.bs) {
				if !set[fi] {
					rest = append(rest, fi)
				}
			}
			tail := "}"
			if len(rest) > 0 {
				tail = ", " + strings.Join(emptyElts(di.bs, rest), ", ") + "}"
			}
			t.insertAt(di.run[len(di.run)-1].Rhs[0].End(), tail)
		}
		return true
	})
}

// genEmptyArrays declares the empty arrays of the borrowing structs
// declared in f, after each struct's declaration.
func (t *translator) genEmptyArrays(gd *ast.GenDecl, ts *ast.TypeSpec, bs *borrowStruct) {
	if len(bs.empty) == 0 {
		return
	}
	st := bs.obj.Type().Underlying().(*types.Struct)
	var decls []string
	for _, fi := range sortedFields(bs) {
		if bs.empty[fi] {
			elem := st.Field(fi).Type().Underlying().(*types.Slice).Elem()
			decls = append(decls, "var "+emptyName(bs, fi)+" [0]"+t.gbcType(elem))
		}
	}
	at := ts.End()
	if gd.Rparen.IsValid() {
		at = gd.Rparen + 1
	}
	t.insertAt(at, "\n\n"+strings.Join(decls, "\n"))
}
