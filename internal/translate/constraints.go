package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"
)

// Constraint strengthening (0016, "Generics"): a Go type parameter
// constrained by any may hold values of any type, and Go copies them
// freely; in GBC a type parameter constrained by any may stand for a type
// with a destructor, so its values only move (0023). When the GBC check
// reports a copy, a take or a zero value of such a type parameter, the
// translator constrains it with copyable instead (on its declaration: a
// method's receiver type parameters are the receiver type's). This keeps
// the program's meaning: if the program instantiates the generic with a
// type that is not copyable, GBC rejects that instantiation.
//
// A type parameter whose values are only zero-initialized (make([]T,
// n), var z T) is constrained with zeroable instead (0072 decision 9
// (B)): strings, slices and maps then stay valid type arguments. A copy
// of an element out of a []T by a range loop makes T copyable.

var (
	tparamDropRe     = regexp.MustCompile(`type parameter (\w+) may stand for a type with a destructor`)
	tparamCopyableRe = regexp.MustCompile(`^(\w+) does not satisfy copyable`)
	// a type parameter's name may be qualified by its package (pkg.T)
	tparamRangeRe    = regexp.MustCompile(`^cannot copy element of non-copyable type (?:\w+\.)?(\w+) out of `)
	tparamUninitRe   = regexp.MustCompile(`^use of possibly uninitialized \w+ \(type parameter (?:\w+\.)?(\w+) may stand for a type with a destructor, which has no zero value`)
	tparamMakeRe     = regexp.MustCompile(`^make\(\[\](?:\w+\.)?(\w+), n\) needs zero values but element type (?:\w+\.)?(\w+) has none`)
	tparamZeroableRe = regexp.MustCompile(`^(?:\w+\.)?(\w+) does not satisfy zeroable`)
)

// copyableRepair handles a GBC diagnostic about the type parameter name at
// pos; it reports whether a constraint changed.
func (t *translator) copyableRepair(pos token.Pos, msg string) bool {
	var name string
	zero := false
	if m := tparamUninitRe.FindStringSubmatch(msg); m != nil {
		name, zero = m[1], true
	} else if m := tparamMakeRe.FindStringSubmatch(msg); m != nil && m[1] == m[2] {
		name, zero = m[1], true
	} else if m := tparamZeroableRe.FindStringSubmatch(msg); m != nil {
		name, zero = m[1], true
	} else if m := tparamDropRe.FindStringSubmatch(msg); m != nil {
		name = m[1]
	} else if m := tparamCopyableRe.FindStringSubmatch(msg); m != nil {
		name = m[1]
	} else if m := tparamRangeRe.FindStringSubmatch(msg); m != nil {
		name = m[1]
	} else {
		return false
	}
	tp := t.tparamAt(pos, name)
	if tp == nil || t.moveSite(pos) {
		return false // //gbc:move: the move stands, T stays any
	}
	if zero {
		return t.markZeroable(tp)
	}
	return t.markCopyable(tp)
}

// markZeroable constrains tp's declaration with zeroable if it is
// constrained by any (copyable archetypes already have a zero value);
// it reports whether that changed anything.
func (t *translator) markZeroable(tp *types.TypeParam) bool {
	tp = t.declTParam(tp)
	if t.copyableTP[tp.Obj()] || t.zeroableTP[tp.Obj()] || t.anyTP[tp.Obj()] {
		return false
	}
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok || !iface.Empty() {
		return false
	}
	if t.zeroableTP == nil {
		t.zeroableTP = map[*types.TypeName]bool{}
	}
	t.zeroableTP[tp.Obj()] = true
	return true
}

// markCopyable constrains tp's declaration with copyable if it is
// constrained by any; it reports whether that changed anything.
func (t *translator) markCopyable(tp *types.TypeParam) bool {
	tp = t.declTParam(tp)
	if t.copyableTP[tp.Obj()] || t.anyTP[tp.Obj()] {
		return false // already copyable, or pinned any (//gbc:any)
	}
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok || !iface.Empty() {
		return false // a type set or methods: not ours to change
	}
	if t.copyableTP == nil {
		t.copyableTP = map[*types.TypeName]bool{}
	}
	t.copyableTP[tp.Obj()] = true
	return true
}

// tparamAt returns the type parameter called name in scope at pos.
func (t *translator) tparamAt(pos token.Pos, name string) *types.TypeParam {
	if !pos.IsValid() {
		return nil
	}
	for _, p := range t.pkgs {
		s := p.Scope().Innermost(pos)
		if s == nil {
			continue
		}
		_, obj := s.LookupParent(name, pos)
		if tn, ok := obj.(*types.TypeName); ok {
			if tp, ok := tn.Type().(*types.TypeParam); ok {
				return tp
			}
		}
		return nil
	}
	return nil
}

// declTParam maps a method's receiver type parameter to the receiver
// type's declared one.
func (t *translator) declTParam(tp *types.TypeParam) *types.TypeParam {
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil {
				continue
			}
			fn, ok := t.info.Defs[fd.Name].(*types.Func)
			if !ok {
				continue
			}
			sig := fn.Type().(*types.Signature)
			rtps := sig.RecvTypeParams()
			for i := 0; i < rtps.Len(); i++ {
				if rtps.At(i) != tp {
					continue
				}
				rt := sig.Recv().Type()
				if p, ok := rt.(*types.Pointer); ok {
					rt = p.Elem()
				}
				if n, ok := rt.(*types.Named); ok && n.Origin().TypeParams().Len() > i {
					return n.Origin().TypeParams().At(i)
				}
			}
		}
	}
	return tp
}

// genConstraints writes copyable (or zeroable) for the type parameters
// marked by copyableRepair.
func (t *translator) genConstraints(f *ast.File) {
	if len(t.copyableTP) == 0 && len(t.zeroableTP) == 0 {
		return
	}
	marked := func(tn *types.TypeName) string {
		switch {
		case t.copyableTP[tn]:
			return "copyable"
		case t.zeroableTP[tn]:
			return "zeroable"
		}
		return ""
	}
	rewrite := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, field := range fl.List {
			cons := make([]string, len(field.Names))
			same := true
			for i, n := range field.Names {
				if tn, ok := t.info.Defs[n].(*types.TypeName); ok {
					cons[i] = marked(tn)
				}
				same = same && cons[i] == cons[0]
			}
			switch {
			case len(cons) == 0 || same && cons[0] == "":
			case same:
				t.replaceNode(field.Type, cons[0])
			default:
				// [A, B any] with only B copied: [A any, B copyable]
				parts := make([]string, len(field.Names))
				for i, n := range field.Names {
					c := cons[i]
					if c == "" {
						c = t.srcOf(field.Type)
					}
					parts[i] = n.Name + " " + c
				}
				t.replaceNode(field, strings.Join(parts, ", "))
			}
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				rewrite(d.Type.TypeParams)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				if ts, ok := s.(*ast.TypeSpec); ok {
					rewrite(ts.TypeParams)
				}
			}
		}
	}
}

// planAnyDirs reads //gbc:any T U (0045 decision 9): the named type
// parameters keep the constraint any, so a copy of their values is
// GBC's error in the generic body rather than a copyable constraint.
func (t *translator) planAnyDirs() {
	t.anyTP = map[*types.TypeName]bool{}
	for i, d := range t.directives {
		if d.Name != "any" {
			continue
		}
		t.dirUsed[i] = true
		var tps *ast.FieldList
		switch n := d.Node.(type) {
		case *ast.FuncDecl:
			tps = n.Type.TypeParams
		case *ast.TypeSpec:
			tps = n.TypeParams
		}
		if tps == nil {
			continue // reported by the directive check
		}
		for _, f := range tps.List {
			for _, n := range f.Names {
				for _, a := range d.Args {
					if n.Name == a {
						if tn, ok := t.info.Defs[n].(*types.TypeName); ok {
							t.anyTP[tn] = true
						}
					}
				}
			}
		}
	}
}
