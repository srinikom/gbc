package types

// Interfaces (docs/design/0005-interfaces.md): declarations, method sets,
// conversions, method calls, type assertions and type switches.

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"

	"gbc/internal/diag"
)

// ErrorsNewName is the prelude function implementing errors.New.
const ErrorsNewName = "__gbc_errorsNew"

// RuntimeErrorNewName is the prelude function making the error value that
// recover returns for a runtime error (docs/design/0009-panics.md).
const RuntimeErrorNewName = "__gbc_runtimeErrorNew"

// interfaceType resolves an interface type literal.
func (c *checker) interfaceType(e *ast.InterfaceType) *Type {
	t := &Type{Kind: Iface}
	byName := map[string]*IMethod{}
	add := func(m *IMethod) {
		if prev, ok := byName[m.Name]; ok {
			if prev.Mut != m.Mut || !SameSignature(prev.Sig, m.Sig) {
				c.errorf(m.Pos, diag.Type, "duplicate method %s", m.Name)
			}
			return
		}
		byName[m.Name] = m
		t.Methods = append(t.Methods, m)
	}
	for _, f := range e.Methods.List {
		if len(f.Names) == 0 {
			if isTermExpr(f.Type) {
				save := c.inConstraint
				c.inConstraint = true
				c.addTypeElem(t, f.Type)
				c.inConstraint = save
				continue
			}
			save, saveE := c.inConstraint, c.inIfaceEmbed
			c.inConstraint, c.inIfaceEmbed = true, true
			et := c.typ(f.Type)
			c.inConstraint, c.inIfaceEmbed = save, saveE
			if et.Kind == Named && !et.Name.resolved {
				c.resolveNamed(et.Name)
			}
			if et.Kind == Invalid {
				continue
			}
			if !IsIface(et) {
				// a type element with a single term
				if IsConstraintIface(et) {
					continue
				}
				c.intersectTerms(t, []*Term{{Type: et}}, true)
				continue
			}
			u := Under(et)
			for _, m := range u.Methods {
				add(m)
			}
			c.intersectTerms(t, u.Terms, u.HasTerms)
			t.NeedComparable = t.NeedComparable || u.NeedComparable
			t.NeedCopyable = t.NeedCopyable || u.NeedCopyable
			t.NeedZeroable = t.NeedZeroable || u.NeedZeroable
			t.NeedCloneable = t.NeedCloneable || u.NeedCloneable
			continue
		}
		ft, ok := f.Type.(*ast.FuncType)
		if !ok {
			c.errorf(f.Pos(), diag.Syntax, "invalid interface method")
			continue
		}
		for _, n := range f.Names {
			if n.Name == "Drop" {
				c.errorf(n.Pos(), diag.Type, "interfaces cannot declare Drop: destructors run automatically and cannot be called")
				continue
			}
			mut, params := splitMutMarker(ft.Params)
			sig := c.funcType(&ast.FuncType{Func: ft.Func, Params: params, Results: ft.Results})
			if sig.Kind == Invalid {
				continue
			}
			im := &IMethod{Name: n.Name, Sig: sig, Mut: mut, Pos: n.Pos()}
			if c.pkgObj.Std && f.Doc != nil {
				for _, cm := range f.Doc.List {
					im.CallSite = im.CallSite || cm.Text == "//gbc:callsite"
					im.Helper = im.Helper || cm.Text == "//gbc:helper"
				}
			}
			add(im)
		}
	}
	sort.Slice(t.Methods, func(i, j int) bool { return t.Methods[i].Name < t.Methods[j].Name })
	return t
}

// constraintName reports whether tn names a constraint-only interface
// (resolving it on demand).
func (c *checker) constraintName(tn *TypeName) bool {
	if tn.Spec != nil && !tn.resolved {
		if _, ok := tn.Spec.Type.(*ast.InterfaceType); !ok {
			return false
		}
		if tn.Pkg != nil {
			c.inPackage(tn.Pkg, func() { c.resolveNamed(tn) })
		} else {
			c.resolveNamed(tn)
		}
	}
	return tn.Underlying != nil && IsConstraintIface(tn.Type())
}

// splitMutMarker recognizes the mutating-method marker written as the first
// parameter: M(mut), M(mut, x T) (parsed as names "mut", "x"), M(_ mut, ...).
func splitMutMarker(fl *ast.FieldList) (bool, *ast.FieldList) {
	return splitMarker(fl, "mut")
}

// splitMarker recognizes a marker parameter written first in a parameter
// list: the mutating-method marker mut, and the thread-safe function
// type marker sync (func(sync, x T), parsed as names "sync", "x";
// func(sync, T); func(sync); 0048).
func splitMarker(fl *ast.FieldList, marker string) (bool, *ast.FieldList) {
	if fl == nil || len(fl.List) == 0 {
		return false, fl
	}
	first := fl.List[0]
	isMutIdent := func(e ast.Expr) bool { id, ok := e.(*ast.Ident); return ok && id.Name == marker }
	rest := &ast.FieldList{Opening: fl.Opening, Closing: fl.Closing}
	switch {
	case len(first.Names) == 0 && isMutIdent(first.Type):
		rest.List = fl.List[1:]
	case len(first.Names) == 1 && isMutIdent(first.Type):
		rest.List = fl.List[1:]
	case len(first.Names) > 1 && first.Names[0].Name == marker:
		nf := *first
		nf.Names = first.Names[1:]
		rest.List = append([]*ast.Field{&nf}, fl.List[1:]...)
	default:
		return false, fl
	}
	return true, rest
}

// GoName spells t as Go's %T and run-time panics do: named types are
// qualified by their package (main.P, main.Pair[int,main.P]), a box is
// *T; GBC-only types keep their GBC spelling (ref[main.P], view[int],
// mutex[int], *func() int) without lifetimes (docs/design/0024-go-compat-gaps.md).
func GoName(t *Type) string { return goName(t, false) }

// GoSourceName is GoName for a program translated from Go input
// (docs/design/0024-go-compat-gaps.md): types the translator inferred
// print as the Go types they were written as. ref[T] and mut[T] are *T,
// view[T] and mutview[T] are []T, rc[cell[T]], arc[mutex[T]] and
// weak[cell[T]] (the -rc and //gbc:weak rewrites) are *T, and an owning
// closure *func() is func().
func GoSourceName(t *Type) string { return goName(t, true) }

func goName(t *Type, src bool) string {
	if t == nil {
		return "<nil>"
	}
	switch t.Kind {
	case Named:
		tn := t.Name
		if tn.Name == "error" && tn.Methods == nil {
			return "error"
		}
		name := strings.TrimPrefix(tn.Name, "__gbc_") // prelude types: errors.errorString
		if i := strings.Index(name, "·"); i >= 0 && tn.Local {
			name = name[:i] // a local type's source name (0033)
		}
		if len(tn.LocalTArgs) > 0 {
			name += "[" + goNames(tn.LocalTArgs, ",", src) + "]"
		}
		if tn.Name == "__gbc_wrapError" && tn.Pkg != nil && tn.Pkg.Hidden {
			return "fmt.wrapError" // Go's name for fmt.Errorf with %w
		}
		if tn.Name == "__gbc_syncMap" && tn.Pkg != nil && tn.Pkg.Hidden {
			return "sync.Map"
		}
		if tn.Origin != nil {
			name = tn.Origin.Name + "[" + goNames(tn.TArgs, ",", src) + "]"
		}
		if tn.Pkg != nil && !tn.Pkg.Main {
			return tn.Pkg.Name + "." + name
		}
		return "main." + name
	case Iface:
		if len(t.Methods) == 0 {
			return "interface {}"
		}
		var ms []string
		for _, m := range t.Methods {
			ms = append(ms, m.Name+goSig(m.Sig, src))
		}
		return "interface { " + strings.Join(ms, "; ") + " }"
	case Array:
		return fmt.Sprintf("[%d]%s", t.Len, goName(t.Elem, src))
	case Slice:
		return "[]" + goName(t.Elem, src)
	case Map:
		return "map[" + goName(t.Key, src) + "]" + goName(t.Elem, src)
	case Chan:
		switch t.Dir {
		case ChanSend:
			return "chan<- " + goName(t.Elem, src)
		case ChanRecv:
			return "<-chan " + goName(t.Elem, src)
		}
		if t.Elem.Kind == Chan && t.Elem.Dir == ChanRecv {
			return "chan (" + goName(t.Elem, src) + ")"
		}
		return "chan " + goName(t.Elem, src)
	case Box:
		return "*" + goName(t.Elem, src)
	case Ref, MutRef, View, MutView, Mutex, RWMutex, Once, Cell, Rc, Arc, Weak:
		if src {
			switch t.Kind {
			case Ref, MutRef:
				return "*" + goName(t.Elem, src)
			case View, MutView:
				return "[]" + goName(t.Elem, src)
			case Rc, Arc, Weak:
				if e := t.Elem; e != nil && (e.Kind == Cell || e.Kind == Mutex) {
					return "*" + goName(e.Elem, src)
				}
			}
		}
		ctor := map[Kind]string{Ref: "ref", MutRef: "mut", View: "view", MutView: "mutview", Mutex: "mutex", RWMutex: "rwmutex", Once: "once", Cell: "cell", Rc: "rc", Arc: "arc", Weak: "weak"}[t.Kind]
		return ctor + "[" + goName(t.Elem, src) + "]"
	case Fn, OwnFn, StaticFn:
		s := "func" + goSig(t, src)
		if t.Kind == OwnFn && !src {
			s = "*" + s
		}
		return s
	case Struct:
		if len(t.Fields) == 0 {
			return "struct {}"
		}
		var fs []string
		for _, f := range t.Fields {
			if f.Embedded {
				fs = append(fs, goName(f.Type, src))
			} else {
				fs = append(fs, f.Name+" "+goName(f.Type, src))
			}
		}
		return "struct { " + strings.Join(fs, "; ") + " }"
	case Tuple:
		return "(" + goNames(t.Elems, ", ", src) + ")"
	}
	return t.String()
}

func goNames(ts []*Type, sep string, src bool) string {
	var ss []string
	for _, t := range ts {
		ss = append(ss, goName(t, src))
	}
	return strings.Join(ss, sep)
}

// goSig spells a function signature: (int, ...string) (int, error).
func goSig(t *Type, src bool) string {
	var ps []string
	for i, p := range t.Params {
		if t.Variadic && i == len(t.Params)-1 && p.Elem != nil {
			ps = append(ps, "..."+goName(p.Elem, src))
			continue
		}
		ps = append(ps, goName(p, src))
	}
	s := "(" + strings.Join(ps, ", ") + ")"
	switch r := t.Elem; {
	case r == nil || (r.Kind == Tuple && len(r.Elems) == 0):
	case r.Kind == Tuple:
		s += " (" + goNames(r.Elems, ", ", src) + ")"
	default:
		s += " " + goName(r, src)
	}
	return s
}

// Implements reports whether a value of concrete or interface type t can
// be used as interface type it, and if not, why.
func Implements(t, it *Type) (bool, string) {
	iu := Under(it)
	if iu.NeedCloneable && !Cloneable(t) {
		// 0039 decision 2
		if IsIface(t) {
			return false, fmt.Sprintf("%s is not cloneable", t)
		}
		return false, fmt.Sprintf("%s is not cloneable: %s", t, NotCloneableWhy(t))
	}
	if IsIface(t) {
		tu := Under(t)
		for _, m := range iu.Methods {
			i := t.MethodIndex(m.Name)
			if i < 0 {
				return false, fmt.Sprintf("missing method %s", m.Name)
			}
			n := tu.Methods[i]
			if !SameSignature(n.Sig, m.Sig) {
				return false, fmt.Sprintf("method %s has signature %s, want %s", m.Name, n, m)
			}
			if n.Mut && !m.Mut {
				return false, fmt.Sprintf("method %s is mutating in %s but shared in %s", m.Name, t, it)
			}
		}
		return true, ""
	}
	if len(iu.Methods) == 0 {
		return true, ""
	}
	if t.Kind == Arc && t.Elem != nil && t.Elem.Kind == Named {
		// an arc handle has the methods of its value that take a shared
		// receiver (or a Copy one by value), declared on the type itself:
		// the handle shares the value, so no method that changes it
		// (M99 T10: *slog.LevelVar, a //gbc:shared arc handle, as a
		// slog.Leveler, docs/design/0078-os-net-http-slog-coverage.md
		// decision 8)
		for _, m := range iu.Methods {
			if m.Mut {
				return false, fmt.Sprintf("method %s is mutating in %s, and %s only shares its value", m.Name, it, t)
			}
			f := t.Elem.Name.Methods[m.Name]
			if f == nil {
				return false, fmt.Sprintf("missing method %s", m.Name)
			}
			if f.RecvKind == RecvMut {
				return false, fmt.Sprintf("method %s has receiver mut[%s], and %s only shares its value", m.Name, t.Elem, t)
			}
		}
		shared := *iu
		shared.NeedCloneable = false // the handle is cloned, not the value
		return Implements(t.Elem, &shared)
	}
	if t.Kind != Named {
		return false, fmt.Sprintf("missing method %s", iu.Methods[0].Name)
	}
	for _, m := range iu.Methods {
		var f *Func
		recvT := t
		if t.Name.Methods != nil {
			f = t.Name.Methods[m.Name]
		}
		if f == nil {
			// a method promoted from an embedded field (0021)
			pm := PromotedMethod(t, m.Name)
			if pm == nil {
				return false, fmt.Sprintf("missing method %s", m.Name)
			}
			if pm.Iface != nil {
				n := Under(pm.Iface).Methods[pm.Index]
				if !SameSignature(n.Sig, m.Sig) {
					return false, fmt.Sprintf("method %s has signature %s, want %s", m.Name, n.Sig, m.Sig)
				}
				if n.Mut && !m.Mut {
					return false, fmt.Sprintf("method %s is mutating in %s but shared in %s", m.Name, pm.Iface, it)
				}
				continue
			}
			f = pm.Func
			recvT = pm.Recv
		}
		if !SameSignature(f.Sig(), m.Sig) {
			return false, fmt.Sprintf("method %s has signature %s, want %s", m.Name, f.Sig(), m.Sig)
		}
		set := map[*Lifetime]bool{}
		for _, p := range f.Params {
			Lifetimes(p.Type, set)
		}
		if len(set) > 0 {
			return false, fmt.Sprintf("method %s names lifetimes in its parameters, which an interface call cannot express", m.Name)
		}
		if f.RecvSharesLifetimes() {
			return false, fmt.Sprintf("method %s's receiver %s names one lifetime twice, which an interface call cannot express", m.Name, f.Recv.Type)
		}

		switch f.RecvKind {
		case RecvMut:
			if !m.Mut {
				return false, fmt.Sprintf("method %s has receiver mut[%s] but %s declares it shared; mark it mutating in the interface: %s(mut, ...)", m.Name, recvT, it, m.Name)
			}
		case RecvValue:
			if !IsCopy(recvT) {
				return false, fmt.Sprintf("method %s takes its receiver of non-copyable type %s by value; use a ref[%s] or mut[%s] receiver", m.Name, recvT, recvT, recvT)
			}
		}
	}
	return true, ""
}

// stripBoxes removes owning box layers: the dynamic value of an interface
// is never itself a box.
func stripBoxes(t *Type) *Type {
	for t.Kind == Box {
		t = t.Elem
	}
	return t
}

// ifaceAssignable checks implicit conversions to interface types (owned I,
// ref[I], mut[I]). It returns handled=false if `to` is not interface-like.
func (c *checker) ifaceAssignable(e ast.Expr, from, to *Type, ctx string) (handled, ok bool) {
	switch {
	case IsIface(to):
		// an owned interface value is Send and Sync (sendSync), so its
		// dynamic value must be both: it may be moved to another goroutine
		// or shared by reference (arc[I], a package-level error)
		if dyn := stripBoxes(from); !IsIface(from) && from.Kind != Tuple && !IsRef(from) && !(sendSync(dyn, true, map[*TypeName]bool{}) && sendSync(dyn, false, map[*TypeName]bool{})) {
			c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as %s value in %s: an interface value may be sent to or shared between goroutines, and %s", exprStr(e), from, to, ctx, notSendWhy(dyn))
			return true, false
		}
		switch {
		case from.Kind == Box && Borrows(from) && !to.LifeIface:
			// *S[a] (0052 decision 5): a lifetime-free interface cannot
			// hold borrowed data; I[a] can (decision 6)
			c.errorf(e.Pos(), diag.Lifetime, "cannot use %s (type %s) as %s value in %s: its value borrows, and an owned interface value cannot hold borrowed data (an interface value carrying a lifetime, %s, can)", exprStr(e), from, to, ctx, IfaceLife(to, &Lifetime{Name: "a"}))
			return true, false
		case IsIface(from) && from.LifeIface && !to.LifeIface:
			// I[a] -> I (0052 decision 6)
			l := ""
			if from.Life != nil {
				l = " for " + from.Life.Name
			}
			c.errorf(e.Pos(), diag.Lifetime, "cannot convert %s (type %s) to %s in %s: its value borrows%s", exprStr(e), from, to, ctx, l)
			return true, false
		case from.Kind == Box && !IsIface(stripBoxes(from)):
			dyn := stripBoxes(from)
			if ok, why := Implements(dyn, to); !ok {
				c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: %s does not implement %s (%s)", exprStr(e), from, to, ctx, dyn, to, why)
				return true, false
			}
			if from.Elem.Kind == Box {
				c.errorf(e.Pos(), diag.Unsupported, "cannot use %s (type %s) as %s value: nested boxes cannot be interface values", exprStr(e), from, to)
				return true, false
			}
			return true, true
		case IsIface(from):
			if ok, why := Implements(from, to); !ok {
				c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: %s", exprStr(e), from, to, ctx, why)
				return true, false
			}
			return true, true
		case IsIfaceRef(from) || from.Kind == Ref || from.Kind == MutRef:
			c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: an owned interface value cannot be made from a reference; use ref[%s] / mut[%s], or move a box", exprStr(e), from, to, ctx, to, to)
			return true, false
		case IsRef(from) || from.Kind == Tuple:
			return false, false
		}
		if ok, why := Implements(from, to); !ok {
			c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: %s does not implement %s (%s)", exprStr(e), from, to, ctx, from, to, why)
			return true, false
		}
		if IsBoxable(from) {
			return true, true // boxed implicitly (docs/design/0019-variadics.md)
		}
		if Borrows(from) {
			c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: an interface value owns its value, and %s holds borrowed references", exprStr(e), from, to, ctx, from)
			return true, false
		}
		if from.Kind == Named && from.Name.Archetype {
			c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: interface values own a heap value; use a box *%s", exprStr(e), from, to, ctx, from)
			return true, false
		}
		return true, true // any other value is boxed implicitly (docs/design/0043-translator-corpus-gaps.md decision 2)
	case IsIfaceRef(to):
		if to.SyncMark && !c.syncIfaceLend(e, from, to, ctx) {
			return true, false
		}
		if from.Kind != Ref && from.Kind != MutRef {
			if from.Kind == Box {
				if u, ok := unparen(e).(*ast.UnaryExpr); ok && u.Op == token.AND {
					c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: &T{...} creates an owned box, not a borrow; borrow a variable (v := T{...}; &v) or use an owned %s", exprStr(e), from, to, ctx, to.Elem)
				} else {
					c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: borrow the box contents with &*%s", exprStr(e), from, to, ctx, exprStr(e))
				}
				return true, false
			}
			if IsIface(from) {
				c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: borrow it with &%s or mut(%s)", exprStr(e), from, to, ctx, exprStr(e), exprStr(e))
				return true, false
			}
			return false, false
		}
		if to.Kind == MutRef && from.Kind != MutRef {
			c.errorf(e.Pos(), diag.Mutability, "cannot use shared reference %s (type %s) as %s; borrow mutably with mut(...)", exprStr(e), from, to)
			return true, false
		}
		dyn := stripBoxes(from.Elem)
		if ok, why := Implements(dyn, to.Elem); !ok {
			c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as %s value in %s: %s does not implement %s (%s)", exprStr(e), from, to, ctx, dyn, to.Elem, why)
			return true, false
		}
		// any value may be lent: the borrowed interface itself is neither
		// Send nor Sync (sendSync, docs/design/0051-borrowed-interface-send.md)
		return true, true
	}
	return false, false
}

// syncIfaceLend checks a value lent as a thread-safe borrowed interface
// ref[I, sync] (0048 decision 5): another ref[J, sync], a borrow of an
// owned interface variable (&x: its dynamic value was checked Send and
// Sync when it was made, 0011), or a borrow of a concrete Sync value.
// A ref[I] or mut[I] is rejected: its dynamic value is unknown.
func (c *checker) syncIfaceLend(e ast.Expr, from, to *Type, ctx string) bool {
	if from.Kind != Ref && from.Kind != MutRef {
		return true // reported by the caller
	}
	if from.SyncMark {
		return true
	}
	dyn := stripBoxes(from.Elem)
	if IsIface(dyn) {
		if u, ok := unparen(e).(*ast.UnaryExpr); ok && u.Op == token.AND && IsIface(c.info.Types[u.X].Type) && !derefs(u.X) {
			return true // &x of an owned interface (not &*r of a borrowed one)
		}
		c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as %s value in %s: a borrowed interface may refer to a value that is not safe to share between goroutines; lend the value itself or an owned interface", exprStr(e), from, to, ctx)
		return false
	}
	if IsIfaceRef(from) || !Sync(dyn) {
		c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as %s value in %s: %s", exprStr(e), from, to, ctx, notSyncWhy(dyn))
		return false
	}
	return true
}

// derefs reports whether a place expression goes through a dereference
// (*r), whose interface value may be a borrowed one's.
func derefs(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			return true
		case *ast.Ident:
			return false
		default:
			return true
		}
	}
}

// IfaceCoercible reports whether a reference converts implicitly to a
// borrowed interface (ref/mut of T or of another interface).
func IfaceCoercible(from, to *Type) bool {
	if !IsIfaceRef(to) || (from.Kind != Ref && from.Kind != MutRef) || (to.Kind == MutRef && from.Kind != MutRef) {
		return false
	}
	dyn := stripBoxes(from.Elem)
	ok, _ := Implements(dyn, to.Elem)
	return ok // any value may be lent (0051)
}

// assertSubject classifies the operand of x.(T) / x.(type): its interface
// type and whether the result borrows mutably.
func (c *checker) assertSubject(x ast.Expr) (TV, *Type, bool, bool) {
	tv := c.expr(x, nil)
	if tv.Type.Kind == Invalid || !c.isValue(x, tv) {
		return tv, nil, false, false
	}
	switch {
	case IsIface(tv.Type):
		return tv, tv.Type, false, true
	case IsIfaceRef(tv.Type):
		return tv, tv.Type.Elem, tv.Type.Kind == MutRef, true
	}
	c.errorf(x.Pos(), diag.Type, "invalid operation: %s (type %s) is not an interface", exprStr(x), tv.Type)
	return tv, nil, false, false
}

// assertTarget resolves the T of x.(T) for interface it.
func (c *checker) assertTarget(e ast.Expr, it *Type) *Type {
	t := c.typ(e)
	c.info.Types[e] = TV{Mode: TypeExpr, Type: t}
	if t.Kind == Invalid {
		return t
	}
	t = stripBoxes(t)
	if IsRef(t) {
		c.errorf(e.Pos(), diag.Type, "cannot assert to reference type %s: interfaces never hold references", t)
		return TInvalid
	}
	if t.Kind == Named && t.Name.IsBorrowing() && it.LifeIface && it.Life != nil {
		// x.(*S) on an I[a] lends S[a, ...]: every position of S is a
		// (0052 decision 6; borrowing structs are covariant)
		ls := make([]*Lifetime, len(t.Name.LifeParams))
		for i := range ls {
			ls[i] = it.Life
		}
		t = t.Name.Instance(ls)
	}
	if !IsIface(t) {
		if ok, why := Implements(t, it); !ok {
			c.errorf(e.Pos(), diag.Type, "impossible type assertion: %s does not implement %s (%s)", t, it, why)
			return TInvalid
		}
	}
	return t
}

// slotCase reports whether type switch case e is *any (Go's case *any:
// the destination is a pointer to an any variable), recording its type.
func (c *checker) slotCase(e ast.Expr) bool {
	st, ok := unparen(e).(*ast.StarExpr)
	if !ok {
		return false
	}
	x, isId := unparen(st.X).(*ast.Ident)
	if !isId && !isEmptyIfaceLit(st.X) {
		return false
	}
	if isId {
		tn, _ := c.scope.Lookup(x.Name).(*TypeName)
		if tn == nil || !IsSlotAny(tn.Type()) {
			return false
		}
	}
	t := c.typ(st.X)
	if !IsSlotAny(t) {
		return false
	}
	c.info.Types[e] = TV{Mode: TypeExpr, Type: NewSlotRef(t)}
	return true
}

// isEmptyIfaceLit reports whether e is interface{}.
func isEmptyIfaceLit(e ast.Expr) bool {
	it, ok := unparen(e).(*ast.InterfaceType)
	return ok && (it.Methods == nil || len(it.Methods.List) == 0)
}

func refTo(t *Type, mut bool) *Type {
	if mut {
		return NewMutRef(t)
	}
	return NewRef(t)
}

// typeAssert checks x.(T): a borrow of the dynamic value.
func (c *checker) typeAssert(e *ast.TypeAssertExpr, commaOk bool) TV {
	if e.Type == nil {
		c.errorf(e.Pos(), diag.Type, "invalid syntax tree: use of .(type) outside type switch")
		return invalid
	}
	_, it, mut, ok := c.assertSubject(e.X)
	if !ok {
		c.typ(e.Type)
		return invalid
	}
	t := c.assertTarget(e.Type, it)
	if t.Kind == Invalid {
		return invalid
	}
	if commaOk {
		if mut {
			c.errorf(e.Pos(), diag.Unsupported, "comma-ok type assertion on a mutable interface reference is not supported; use a type switch")
			return invalid
		}
		if !IsIface(t) && !Zeroable(t) {
			c.errorf(e.Pos(), diag.Type, "comma-ok type assertion to %s needs a zero value to refer to on failure; use a type switch", t)
			return invalid
		}
	}
	c.info.Asserts[e] = &AssertInfo{Iface: it, Target: t, Mut: mut, CommaOk: commaOk}
	return TV{Mode: Value, Type: refTo(t, mut)}
}

// ifaceCall checks a method call through an interface value.
func (c *checker) ifaceCall(e *ast.CallExpr, sel *ast.SelectorExpr, it *Type, idx int, shared bool) TV {
	m := Under(it).Methods[idx]
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	if m.Mut && shared {
		c.errorf(sel.Pos(), diag.Mutability, "cannot call mutating method %s.%s through a shared reference %s (use a mut[%s])", it, m.Name, exprStr(sel.X), it)
	}
	c.info.Calls[e] = &CallInfo{Kind: CallIface, Recv: sel.X, Iface: it, Index: idx, Mut: m.Mut, Sig: m.Sig}
	if m.Helper && c.fn != nil && c.fn.Lit == nil {
		c.fn.CallSite = true // tb.Helper(): see noteHelper
	}
	var params []*Var
	for _, p := range m.Sig.Params {
		params = append(params, &Var{Name: "_", Type: p})
	}
	c.args(e, params, fmt.Sprintf("%s.%s", it, m.Name), m.Sig.Variadic)
	if m.Sig.Elem.Kind == Tuple && len(m.Sig.Elem.Elems) == 0 {
		return TV{Mode: NoValue, Type: TVoid}
	}
	return TV{Mode: Value, Type: m.Sig.Elem}
}

// typeSwitch checks `switch [v :=] x.(type) { ... }`.
func (c *checker) typeSwitch(s *ast.TypeSwitchStmt) {
	c.openScope()
	defer c.closeScope()
	if s.Init != nil {
		c.stmt(s.Init)
	}
	var ta *ast.TypeAssertExpr
	var bind *ast.Ident
	switch a := s.Assign.(type) {
	case *ast.AssignStmt:
		if len(a.Lhs) == 1 && len(a.Rhs) == 1 && a.Tok == token.DEFINE {
			bind, _ = a.Lhs[0].(*ast.Ident)
			ta, _ = a.Rhs[0].(*ast.TypeAssertExpr)
		}
	case *ast.ExprStmt:
		ta, _ = a.X.(*ast.TypeAssertExpr)
	}
	if ta == nil || ta.Type != nil {
		c.errorf(s.Assign.Pos(), diag.Syntax, "invalid type switch guard")
		return
	}
	if bind != nil && bind.Name == "_" {
		c.errorf(bind.Pos(), diag.Type, "no new variable on left side of :=")
		bind = nil
	}
	_, it, mut, ok := c.assertSubject(ta.X)
	info := &TypeSwitchInfo{Iface: it, Mut: mut}
	seenDefault := false
	for _, cl := range s.Body.List {
		cc := cl.(*ast.CaseClause)
		var cases []*Type
		if cc.List == nil {
			if seenDefault {
				c.errorf(cc.Pos(), diag.Type, "multiple defaults in switch")
			}
			seenDefault = true
		}
		for _, e := range cc.List {
			if id, isId := e.(*ast.Ident); isId && id.Name == "nil" {
				if _, isConst := c.scope.Lookup("nil").(*Const); isConst {
					cases = append(cases, nil)
					continue
				}
			}
			if !ok {
				c.typ(e)
				continue
			}
			if mut && IsSlotAny(it) && c.slotCase(e) {
				// case *any over a mut[any]: the borrowed place is an any
				// variable, lent itself (0076 decision 1 (A))
				cases = append(cases, NewSlotRef(it))
				continue
			}
			cases = append(cases, c.assertTarget(e, it))
		}
		info.Cases = append(info.Cases, cases)
		c.openScope()
		var v *Var
		if bind != nil && ok {
			vt := refTo(it, mut)
			if len(cases) == 1 && cases[0] != nil {
				vt = refTo(cases[0], mut)
				if cases[0].AnySlot {
					vt = cases[0]
				}
			}
			v = &Var{Name: bind.Name, Type: vt, Pos: bind.Pos(), ID: c.id(), Owner: c.fn}
			c.scope.Insert(bind.Name, v)
			c.info.Implicit[cc] = v
		}
		info.Vars = append(info.Vars, v)
		c.breakable(func() { c.blockStmts(cc.Body) })
		c.closeScope()
	}
	if ok {
		c.info.Switches[s] = info
	}
}

// fmtMethod returns the Error or String method fmt uses for values of t
// (Go's method-set rule: by-value methods of Copy types apply to values;
// ref methods only to references, boxes and interface contents).
func FmtMethod(t *Type) (*Func, bool) {
	ptr := false
	// an rc or arc handle prints through its value's method as Go's
	// pointer does (*slog.LevelVar, M99 T10)
	if t.Kind == Box || t.Kind == Ref || t.Kind == MutRef || t.Kind == Rc || t.Kind == Arc {
		t, ptr = t.Elem, true
	}
	if t.Kind != Named || t.Name.Methods == nil {
		return nil, false
	}
	for _, name := range []string{"Error", "String"} {
		f, ok := t.Name.Methods[name]
		if !ok || len(f.Params) != 0 || len(f.Results) != 1 || Under(f.Results[0]).Kind != String {
			continue
		}
		switch f.RecvKind {
		case RecvValue:
			if IsCopy(t) {
				return f, ptr
			}
		case RecvRef:
			if ptr || f.GoValue {
				return f, ptr
			}
		}
	}
	return nil, false
}

// FmtGoString returns the GoString method fmt's %#v uses for values of t
// (Go's GoStringer), under FmtMethod's method-set rule.
func FmtGoString(t *Type) (*Func, bool) {
	ptr := false
	if t.Kind == Box || t.Kind == Ref || t.Kind == MutRef {
		t, ptr = t.Elem, true
	}
	if t.Kind != Named || t.Name.Methods == nil {
		return nil, false
	}
	f, ok := t.Name.Methods["GoString"]
	if !ok || f == nil || len(f.Params) != 0 || len(f.Results) != 1 || Under(f.Results[0]).Kind != String {
		return nil, false
	}
	if f.RecvKind == RecvValue && IsCopy(t) || f.RecvKind == RecvRef && (ptr || f.GoValue) {
		return f, ptr
	}
	return nil, false
}

// FmtPromoted is FmtMethod for an Error or String method promoted from an
// embedded field (docs/design/0021-embedding.md); it returns the method
// name ("" if none). Codegen calls it through the type's method-table
// trampoline, which follows the embedding path.
func FmtPromoted(t *Type) (string, bool) {
	ptr := false
	if t.Kind == Box || t.Kind == Ref || t.Kind == MutRef {
		t, ptr = t.Elem, true
	}
	if t.Kind != Named || StructOf(t) == nil {
		return "", false
	}
	for _, name := range []string{"Error", "String"} {
		if f, ok := t.Name.Methods[name]; ok && f != nil {
			return "", false // an own method of that name (unusable or not) hides promotion
		}
		pm := PromotedMethod(t, name)
		if pm == nil {
			continue
		}
		if pm.Iface != nil {
			m := Under(pm.Iface).Methods[pm.Index]
			if len(m.Sig.Params) == 0 && Under(m.Sig.Elem).Kind == String && !m.Mut {
				return name, ptr
			}
			continue
		}
		f := pm.Func
		if len(f.Params) != 0 || len(f.Results) != 1 || Under(f.Results[0]).Kind != String {
			continue
		}
		boxed := false
		cur := t
		for _, i := range pm.Path {
			ft := StructOf(cur).Fields[i].Type
			boxed = boxed || ft.Kind == Box
			cur = embedTarget(ft)
		}
		switch f.RecvKind {
		case RecvValue:
			if IsCopy(pm.Recv) {
				return name, ptr
			}
		case RecvRef:
			if ptr || boxed || f.GoValue {
				return name, ptr
			}
		}
	}
	return "", false
}

// methodValue checks x.M used as a value (docs/design/0006-method-values.md).
func (c *checker) methodValue(e *ast.SelectorExpr, x TV, mv *MethodVal, shared bool) TV {
	name := mv.Name()
	if mv.Func != nil {
		m := mv.Func
		c.info.Uses[e.Sel] = m
		c.noteRef(m)
		if c.foreign(m.Pkg, m.Name) {
			c.errorf(e.Sel.Pos(), diag.Type, "%s undefined (cannot refer to unexported method %s of %s)", exprStr(e), m.Name, m.RecvBase.QualName())
			return invalid
		}
		if m.Name == "Drop" {
			c.errorf(e.Sel.Pos(), diag.Type, "Drop cannot be used as a value: it runs automatically when the value is destroyed")
			return invalid
		}
		if m.RecvKind == RecvValue && !IsCopy(m.RecvBase.Type()) {
			c.errorf(e.Pos(), diag.Type, "cannot use method %s as a value: its receiver of non-copyable type %s is taken by value (use a ref[%s] receiver)", name, m.RecvBase.Name, m.RecvBase.Name)
			return invalid
		}
	}
	if Borrows(mv.Sig.Elem) {
		c.errorf(e.Pos(), diag.Unsupported, "method %s returns a reference and cannot be used as a function value", name)
		return invalid
	}
	if mv.Func != nil && mv.Func.HasNamedLifetimes() {
		c.errorf(e.Pos(), diag.Unsupported, "method %s names lifetimes in its parameters and cannot be used as a function value (function types elide lifetimes)", name)
		return invalid
	}
	if mv.Func != nil && mv.Func.RecvSharesLifetimes() {
		c.errorf(e.Pos(), diag.Unsupported, "method %s's receiver %s names one lifetime twice and cannot be used as a function value (function types elide lifetimes)", name, mv.Func.Recv.Type)
		return invalid
	}

	if mv.Mut && shared {
		c.errorf(e.Pos(), diag.Mutability, "cannot use mutating method %s as a value through a shared reference %s", name, exprStr(e.X))
		return invalid
	}
	c.info.MethodVals[e] = mv
	return TV{Mode: Value, Type: WithOwned(mv.Sig, false)}
}
