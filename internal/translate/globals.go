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
	name string // initializer function
}

// planGlobals classifies the package-level variables written after
// initialization.
func (t *translator) planGlobals() {
	t.atomics = map[*types.Var]*atomicPlan{}
	t.inits = map[*ast.FuncDecl]*initPlan{}
	writes := map[*types.Var][]*ast.Ident{}
	var order []*types.Var
	for v, ids := range t.uses {
		if v == nil || !t.global(v) || t.guardedBy[v] != nil {
			continue
		}
		if _, ok := t.mutexes[v]; ok {
			continue
		}
		for _, id := range ids {
			if t.useEffect(id)&(effMut|effLocal|effReassign) != 0 || t.isAddrOf(id) {
				if len(writes[v]) == 0 {
					order = append(order, v)
				}
				writes[v] = append(writes[v], id)
			}
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Pos() < order[j].Pos() })
	// init functions that fill one variable
	initOf := map[*types.Var]*ast.FuncDecl{}
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != "init" || fd.Recv != nil {
				continue
			}
			var w *types.Var
			ok = true
			for _, v := range order {
				for _, id := range writes[v] {
					if fd.Pos() <= id.Pos() && id.Pos() < fd.End() {
						if w != nil && w != v {
							ok = false
						}
						w = v
					}
				}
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
	for _, v := range order {
		ids := writes[v]
		if fd := initOf[v]; fd != nil {
			only := true
			for _, id := range ids {
				if !(fd.Pos() <= id.Pos() && id.Pos() < fd.End()) {
					only = false
				}
			}
			if only {
				t.inits[fd] = &initPlan{fd: fd, v: v, name: t.freshTypeName("init" + upperFirst(v.Name()))}
				continue
			}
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
		t.errorf(ids[0].Pos(), "package-level variable %s is modified after initialization; GBC globals are read-only (guard it with a sync.Mutex declared just before it, or compute it in its initializer)", v.Name())
	}
}

func upperFirst(s string) string {
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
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
		ty := t.gbcType(ip.v.Type())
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
		t.replaceRange(fd.Name.Pos(), fd.Body.Lbrace+1, ip.name+"() "+ty+" {\n\t"+start)
		t.insertAt(fd.Body.Rbrace, "\treturn "+ip.v.Name()+"\n")
	}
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
