package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"

	"gbc/internal/directive"
)

// //gbc:shared arc on a library type (docs/design/0076-database-sql.md
// decisions 2 and 8, M80 T3): *T is an arc[T] handle wherever the type
// is used, as 0060 decision 5 lowers a struct holding a WaitGroup (the
// arc types of countingwg.go), and the package summary records it
// (Shared "arc"), so every importer lowers *T the same way. The type
// must be shareable as it is (checkSharedArc, also run by gbc vet):
// no field is exported, every method takes a shared receiver, and every
// field changed after construction is guarded by a mutex
// (//gbc:guards), so that what goroutines change goes through the
// mutex, an atomic or a channel. The directive relaxes nothing: an arc
// hands out shared access only, and GBC's checker rejects any write
// through it ("cannot assign ... through a shared reference"). A
// //gbc:closer Close runs when the last handle drops (closer.go).

// planSharedArc records a //gbc:shared arc type (planShared).
func (t *translator) planSharedArc(i int, d directive.Directive, tn *types.TypeName) {
	t.dirUsed[i] = true
	if _, ok := tn.Type().Underlying().(*types.Struct); !ok {
		t.dirErrorf(d, "%s is not a struct", tn.Name())
		return
	}
	if _, ok := tn.Type().(*types.Named); !ok || tn.Type().(*types.Named).TypeParams().Len() > 0 {
		t.dirErrorf(d, "not supported on generic types")
		return
	}
	if wgStruct(tn.Type().(*types.Named)) {
		t.dirErrorf(d, "%s has a sync.WaitGroup field, so it is shared through arc[%s] already; remove the directive (docs/design/0060-shared-waitgroup.md)", tn.Name(), tn.Name())
		return
	}
	t.arcTypes[tn] = true
	t.rcTypes[tn] = true
	t.sharedArc[tn] = i
}

// checkSharedArc checks the //gbc:shared arc types once the receivers'
// modes are inferred (decision 8's "what the type must satisfy").
func (t *translator) checkSharedArc() {
	tns := make([]*types.TypeName, 0, len(t.sharedArc))
	for tn := range t.sharedArc {
		tns = append(tns, tn)
	}
	sort.Slice(tns, func(i, j int) bool { return t.sharedArc[tns[i]] < t.sharedArc[tns[j]] })
	for _, tn := range tns {
		for _, msg := range t.sharedArcFindings(tn) {
			t.dirErrorf(t.directives[t.sharedArc[tn]], "%s", msg)
		}
	}
}

// sharedArcFindings lists what keeps tn from being shared through arc
// handles, in source order.
func (t *translator) sharedArcFindings(tn *types.TypeName) []string {
	var out []string
	st := tn.Type().Underlying().(*types.Struct)
	own := map[*types.Var]bool{}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		own[f] = true
		if f.Exported() {
			out = append(out, fmt.Sprintf("field %s is exported; the fields of a //gbc:shared arc type stay unexported, so only its methods reach them", f.Name()))
		}
	}
	// its methods: a pointer receiver each, through which they change
	// guarded fields only (a write elsewhere is through a handle, which
	// GBC's checker rejects at the write)
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		sig := fn.Type().(*types.Signature)
		if fd == nil || sig.Recv() == nil || fd.Body == nil {
			continue
		}
		rt := sig.Recv().Type()
		ptr := false
		if p, ok := rt.(*types.Pointer); ok {
			rt, ptr = p.Elem(), true
		}
		if n, ok := rt.(*types.Named); !ok || n.Obj() != tn {
			continue
		}
		if !ptr {
			out = append(out, fmt.Sprintf("method %s has a value receiver; the methods of a //gbc:shared arc type take a pointer receiver they only share", fn.Name()))
			continue
		}
		wrote := false
		check := func(lhs ast.Expr) {
			if v := t.ownFieldWritten(lhs, own); v != nil && t.guardedBy[v] == nil {
				out = append(out, fmt.Sprintf("method %s changes field %s (%s); a //gbc:shared arc type's methods share their receiver, so a field they change is guarded by a mutex (//gbc:guards), or is an atomic or a channel changed through its methods", fn.Name(), v.Name(), t.shortPos(lhs.Pos())))
				wrote = true
			}
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, l := range n.Lhs {
					check(l)
				}
			case *ast.IncDecStmt:
				check(n.X)
			case *ast.RangeStmt:
				if n.Tok == token.ASSIGN {
					if n.Key != nil {
						check(n.Key)
					}
					if n.Value != nil {
						check(n.Value)
					}
				}
			}
			return true
		})
		if !wrote && t.recvMode(fn) == mMut {
			out = append(out, fmt.Sprintf("method %s changes the value through its receiver (GBC would give it a mut receiver, which an arc handle cannot lend); guard what it changes with a mutex (//gbc:guards), or use an atomic or a channel", fn.Name()))
		}
	}
	return out
}

// ownFieldWritten returns the field of own that a write to lhs changes
// (p.f = v, p.f[i] = v, p.f.g++), if any.
func (t *translator) ownFieldWritten(lhs ast.Expr, own map[*types.Var]bool) *types.Var {
	var found *types.Var
	x := lhs
	for {
		switch e := x.(type) {
		case *ast.ParenExpr:
			x = e.X
			continue
		case *ast.StarExpr:
			x = e.X
			continue
		case *ast.IndexExpr:
			if t.throughHandle(e.X) {
				return nil
			}
			x = e.X // an element of a field's slice, map or array
			continue
		case *ast.SelectorExpr:
			if sel := t.info.Selections[e]; sel != nil && sel.Kind() == types.FieldVal {
				if t.throughHandle(e.X) {
					return nil
				}
				if v, ok := sel.Obj().(*types.Var); ok && own[v] {
					found = v // the outermost own field wins
				}
				x = e.X
				continue
			}
		}
		return found
	}
}

// throughHandle: x, a field or an element (not a variable), holds a
// handle to another shared object (rc, arc), so a write through it
// changes that object, which its own type guards, not the field (M80
// T4: db.p.closed = true under db.p.mu).
func (t *translator) throughHandle(x ast.Expr) bool {
	if _, ok := ast.Unparen(x).(*ast.Ident); ok {
		return false
	}
	return t.rcElem(t.typeOf(x)) != nil
}

// pkgIndexOf returns the index in t.srcPkgs of a translated package.
func (t *translator) pkgIndexOf(p *types.Package) int {
	for i, sp := range t.srcPkgs {
		if sp.path == p.Path() {
			return i
		}
	}
	return -1
}

// VetSharedArc runs the //gbc:shared arc check over the package in dir
// (gbc vet, decision 8: a package outside the standard library uses the
// directive only if it passes): the package translates up to the check,
// and its errors, the check's included, are returned.
func VetSharedArc(dir string) ([]Diag, error) {
	res, err := Translate([]string{dir}, Options{noStale: true, vetArc: true})
	if err != nil {
		return nil, err
	}
	return res.Errors, nil
}
