package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
)

// Interface method mutability across packages (docs/design/0040-go-source-mode.md
// review Q5, M48 T12): an interface method is mutating when it is marked
// //gbc:mut, or when an implementation in the interface's own package
// mutates its receiver (inferred there, as before). An implementation in
// another package cannot make it mutating: a mutating one is an error at
// the implementation that names the interface method and suggests the
// directive, so a package's interfaces do not change with its importers.

// ifaceMutMarks returns the interface methods marked //gbc:mut.
func (t *translator) ifaceMutMarks() map[*types.Func]bool {
	marks := map[*types.Func]bool{}
	for _, d := range t.directives {
		f, ok := d.Node.(*ast.Field)
		if !ok || d.Name != "mut" || len(f.Names) != 1 {
			continue
		}
		if fn, ok := t.info.Defs[f.Names[0]].(*types.Func); ok {
			marks[fn] = true
		}
	}
	return marks
}

// foreignMut is a mutating implementation fn, in another package, of
// interface method m (declared in interface iface) that is not marked.
type foreignMut struct {
	fn, m *types.Func
	iface string
}

// reportForeignMut reports the foreign mutating implementations that the
// last inference found, in source order.
func (t *translator) reportForeignMut() {
	var ds []Diag
	seen := map[foreignMut]bool{}
	for _, fm := range t.foreignMuts {
		fd := t.funcs[fm.fn]
		if fd == nil || seen[fm] {
			continue // an implementation reached through two interfaces
		}
		seen[fm] = true
		at := t.fset.Position(fm.m.Pos())
		ds = append(ds, Diag{Pos: t.fset.Position(fd.Name.Pos()), Fix: Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:mut"}, Msg: fmt.Sprintf(
			"%s mutates its receiver, but %s.%s (%s) is read-only; add //gbc:mut above it",
			methodName(fm.fn), fm.iface, fm.m.Name(), t.shortPos(fm.m.Pos()))})
	}
	sort.SliceStable(ds, func(i, j int) bool { return lessPos(ds[i].Pos, ds[j].Pos) })
	t.errs = append(t.errs, ds...)
}

// foreignParam is an implementation, in another package, of a module
// interface's method: its parameter v takes the interface's mode want
// (M49 rule 1, human 2026-12-04).
type foreignParam struct {
	fn, m *types.Func
	iface string
	v     *types.Var
	want  mode
	// unseen: fn's package does not import the interface's, so fn keeps
	// its own modes; a conversion to the interface must match them
	unseen bool
}

// reportForeignParams reports the implementations whose body needs more
// than the interface's mode for a parameter, suggesting //gbc:param on
// the interface method.
func (t *translator) reportForeignParams() {
	seen := map[*types.Var]bool{}
	var ds []Diag
	for _, fp := range t.foreignParams {
		fd := t.funcs[fp.fn]
		if fd == nil || seen[fp.v] {
			continue
		}
		seen[fp.v] = true
		if fp.unseen {
			if d, ok := t.unseenMismatch(fp); ok {
				ds = append(ds, d)
			}
			continue
		}
		need := t.modeFor(fp.v, t.effects(fp.v))
		if joinMode(fp.want, need) == fp.want {
			continue
		}
		at := t.fset.Position(fp.m.Pos())
		fix := Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:param " + fp.v.Name() + "=" + pinName(need)}
		ds = append(ds, Diag{Pos: t.fset.Position(fd.Name.Pos()), Fix: fix, Msg: fmt.Sprintf(
			"%s needs its parameter %s as %s, but %s.%s (%s) takes it as %s; %s",
			methodName(fp.fn), fp.v.Name(), pinName(need), fp.iface, fp.m.Name(), t.shortPos(fp.m.Pos()), pinName(fp.want), fix.add(t.fset.Position(fd.Name.Pos())))})
	}
	sort.SliceStable(ds, func(i, j int) bool { return lessPos(ds[i].Pos, ds[j].Pos) })
	t.errs = append(t.errs, ds...)
}

// unseenMismatch: fp's implementation keeps a mode other than the
// interface's; the first conversion of its type to an interface with
// that method is an error suggesting a //gbc:param pin on the
// implementation. Without a conversion there is nothing to report.
func (t *translator) unseenMismatch(fp foreignParam) (Diag, bool) {
	have, ok := t.modes[fp.v]
	if !ok || have == fp.want {
		return Diag{}, false
	}
	var site ast.Expr
	for _, f := range t.files {
		if site != nil {
			break
		}
		ast.Inspect(f, func(n ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok || site != nil {
				return site == nil
			}
			target := t.ifaceTarget(e)
			if target == nil || !isIfaceType(target) {
				return true
			}
			if obj, _, _ := types.LookupFieldOrMethod(target, false, fp.m.Pkg(), fp.m.Name()); obj != fp.m {
				return true
			}
			ty := t.typeOf(e)
			if ty == nil {
				return true
			}
			if obj, _, _ := types.LookupFieldOrMethod(ty, true, fp.fn.Pkg(), fp.fn.Name()); obj == fp.fn {
				site = e
			}
			return true
		})
	}
	if site == nil {
		return Diag{}, false
	}
	fd := t.funcs[fp.fn]
	at := t.fset.Position(fd.Pos())
	fix := Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:param " + fp.v.Name() + "=" + pinName(fp.want)}
	pos := t.fset.Position(site.Pos())
	return Diag{Pos: pos, Fix: fix, Msg: fmt.Sprintf(
		"%s is used as %s.%s, but %s takes its parameter %s as %s and %s.%s (%s) takes it as %s; %s",
		t.srcOf(site), fp.m.Pkg().Name(), fp.iface, methodName(fp.fn), fp.v.Name(), pinName(have), fp.iface, fp.m.Name(), t.shortPos(fp.m.Pos()), pinName(fp.want), fix.add(pos))}, true
}

// methodName is a method's Go name with its receiver: (*T).M or T.M.
func methodName(fn *types.Func) string {
	recv := fn.Type().(*types.Signature).Recv().Type()
	if p, ok := recv.(*types.Pointer); ok {
		return "(*" + typeName(p.Elem()) + ")." + fn.Name()
	}
	return typeName(recv) + "." + fn.Name()
}

func typeName(ty types.Type) string {
	if n, ok := ty.(*types.Named); ok {
		return n.Obj().Name()
	}
	return types.TypeString(ty, func(*types.Package) string { return "" })
}

// shortPos is pos as file:line, the file relative to the module root
// (its base name outside a module).
func (t *translator) shortPos(pos token.Pos) string {
	p := t.fset.Position(pos)
	name := filepath.Base(p.Filename)
	if t.mod.root != "" {
		if abs, err := filepath.Abs(p.Filename); err == nil {
			if rel, err := filepath.Rel(t.mod.root, abs); err == nil && !strings.HasPrefix(rel, "..") {
				name = filepath.ToSlash(rel)
			}
		}
	}
	return fmt.Sprintf("%s:%d", name, p.Line)
}
