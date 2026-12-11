package types

// Generics (M21, docs/design/0023-generics.md). Generic functions and types
// are monomorphized: every instantiation is a clone of the declaration's
// syntax, checked with the type parameters bound to the type arguments
// (TypeName.Alias in the instance's scope), and is then lowered, borrow
// checked and compiled like ordinary code. Each generic declaration is also
// checked once (or once per type-set class) with archetypes: opaque types
// that stand for "any type argument satisfying the constraint" (not
// copyable and with a destructor unless the constraint says otherwise, the
// constraint's methods, no zero value), so errors are reported at the
// definition, as in Go. Archetype instances are lowered and borrow checked
// but never compiled.

import (
	"fmt"
	"go/ast"
	"go/token"
	"reflect"
	"strings"

	"gbc/internal/diag"
)

// Term is one element of a type set: T, or ~T (every type whose
// underlying type is T).
type Term struct {
	Tilde bool
	Type  *Type
}

// Constraint is a resolved type parameter constraint.
type Constraint struct {
	HasTerms   bool    // only the types of Terms
	Terms      []*Term //
	Comparable bool    // == and != (GBC: basic types)
	Copyable   bool    // implicitly copyable
	Zeroable   bool    // has a zero value (zeroable, 0072 decision 9)
	Cloneable  bool    // an interface constraint that embeds cloneable (0039)
	Methods    []*IMethod
}

// TParam is a declared type parameter.
type TParam struct {
	Name  string
	Pos   token.Pos
	Expr  ast.Expr // the constraint expression
	Bound *Constraint
	// Dep: the constraint refers to the declaration's type parameters
	// (0026 decision 5); it is resolved per list of type arguments, with
	// the parameters of group bound in a scope of pkg.
	Dep   bool
	group []*TParam
	pkg   *Package
}

// GenericFunc describes a generic function.
type GenericFunc struct {
	Params    []*TParam
	Lifes     []string // lifetime parameters declared after the type parameters (0026)
	Instances map[string]*Func
	Pkg       *Package
	bad       bool // the constraints did not resolve
}

// GenericType describes a generic (struct, ...) type.
type GenericType struct {
	Params    []*TParam
	Lifes     []string // lifetime parameters declared after the type parameters (0026)
	Instances map[string]*TypeName
	Methods   []*genMethod
	Pkg       *Package
	bad       bool
}

type genMethod struct {
	decl  *ast.FuncDecl
	names []string // the receiver's type parameter names
}

// ---- declarations ----

// hasTypeParams reports whether a [...] list declares type parameters
// (rather than only lifetimes).
func hasTypeParams(fl *ast.FieldList) bool {
	if fl == nil {
		return false
	}
	for _, f := range fl.List {
		if id, ok := f.Type.(*ast.Ident); !ok || id.Name != "lifetime" {
			return true
		}
	}
	return false
}

func isLifetimeField(f *ast.Field) bool {
	id, ok := f.Type.(*ast.Ident)
	return ok && id.Name == "lifetime"
}

// lifeOnly returns the lifetime fields of a (cloned) parameter list, or
// nil: an instance of a generic declaration keeps its lifetime
// parameters (0026 decision 1).
func lifeOnly(fl *ast.FieldList) *ast.FieldList {
	if fl == nil {
		return nil
	}
	out := &ast.FieldList{Opening: fl.Opening, Closing: fl.Closing}
	for _, f := range fl.List {
		if isLifetimeField(f) {
			out.List = append(out.List, f)
		}
	}
	if len(out.List) == 0 {
		return nil
	}
	return out
}

// typeParams collects the declared type parameters (constraints are
// resolved later by resolveBounds) and the lifetime parameters that
// follow them (0026 decision 1).
func (c *checker) typeParams(fl *ast.FieldList) ([]*TParam, []string, bool) {
	var out []*TParam
	var lifes []string
	seen := map[string]bool{}
	for _, f := range fl.List {
		if isLifetimeField(f) {
			for _, n := range f.Names {
				if seen[n.Name] {
					c.errorf(n.Pos(), diag.Type, "%s redeclared", n.Name)
					return nil, nil, false
				}
				seen[n.Name] = true
				lifes = append(lifes, n.Name)
			}
			continue
		}
		if len(lifes) > 0 {
			c.errorf(f.Pos(), diag.Type, "lifetime parameters must follow type parameters")
			return nil, nil, false
		}
		for _, n := range f.Names {
			if seen[n.Name] {
				c.errorf(n.Pos(), diag.Type, "%s redeclared", n.Name)
				return nil, nil, false
			}
			seen[n.Name] = true
			out = append(out, &TParam{Name: n.Name, Pos: n.Pos(), Expr: f.Type})
		}
	}
	return out, lifes, true
}

// resolveBounds resolves the constraints of ps in the current package.
// A constraint that refers to the declaration's type parameters is
// resolved per list of type arguments (depBound).
func (c *checker) resolveBounds(ps []*TParam) bool {
	names := map[string]bool{}
	for _, p := range ps {
		names[p.Name] = true
	}
	ok := true
	for _, p := range ps {
		p.group, p.pkg = ps, c.pkgObj
		mentions := false
		ast.Inspect(p.Expr, func(n ast.Node) bool {
			if id, isID := n.(*ast.Ident); isID && names[id.Name] {
				mentions = true
			}
			return true
		})
		if mentions {
			p.Dep = true
			continue
		}
		if p.Bound = c.constraint(p.Expr); p.Bound == nil {
			ok = false
		}
	}
	return ok
}

// depBound resolves the constraint of p with its declaration's type
// parameters bound to targs (0026 decision 5: satisfaction substitutes the
// type arguments first). Quietly, errors are dropped and nil returned.
func (c *checker) depBound(p *TParam, targs []*Type, quiet bool) *Constraint {
	n := len(c.diags.Items)
	var b *Constraint
	c.inPackage(p.pkg, func() {
		c.scope = bindScope(p.pkg, paramNames(p.group), targs)
		b = c.constraint(p.Expr)
	})
	if quiet && len(c.diags.Items) > n {
		c.diags.Items = c.diags.Items[:n]
		return nil
	}
	return b
}

// boundFor is p's constraint for the type arguments targs.
func (c *checker) boundFor(p *TParam, targs []*Type) *Constraint {
	if !p.Dep {
		return p.Bound
	}
	return c.depBound(p, targs, true)
}

// genericFuncDecl declares a generic function (its signature and body are
// checked per instantiation).
func (c *checker) genericFuncDecl(fd *ast.FuncDecl) {
	if fd.Recv != nil {
		c.errorf(fd.Type.TypeParams.Pos(), diag.Type, "methods cannot have type parameters")
		return
	}
	ps, lifes, ok := c.typeParams(fd.Type.TypeParams)
	if !ok {
		return
	}
	if fd.Body == nil {
		c.errorf(fd.Pos(), diag.Unsupported, "generic functions must have a body")
		return
	}
	f := &Func{Name: fd.Name.Name, Decl: fd, Pos: fd.Name.Pos(), ID: c.id(), Pkg: c.pkgObj,
		Generic: &GenericFunc{Params: ps, Lifes: lifes, Instances: map[string]*Func{}, Pkg: c.pkgObj}}
	if fd.Name.Name == "init" || fd.Name.Name == "main" {
		c.errorf(fd.Name.Pos(), diag.Type, "func %s must have no type parameters", fd.Name.Name)
		return
	}
	if prev := c.pkg.Insert(f.Name, f); prev != nil {
		c.errorf(fd.Name.Pos(), diag.Type, "%s redeclared in this block", f.Name)
		return
	}
	c.info.Defs[fd.Name] = f
	c.genericFuncs = append(c.genericFuncs, f)
}

// genericTypeDecl declares a generic type.
func (c *checker) genericTypeDecl(ts *ast.TypeSpec) {
	ps, lifes, ok := c.typeParams(ts.TypeParams)
	if !ok {
		return
	}
	if ts.Assign.IsValid() {
		c.unsupported(ts.Pos(), "generic type alias")
		return
	}
	tn := &TypeName{Name: ts.Name.Name, Pos: ts.Name.Pos(), Spec: ts, Methods: map[string]*Func{}, ID: c.id(), Pkg: c.pkgObj,
		resolved: true, Underlying: TInvalid,
		Generic: &GenericType{Params: ps, Lifes: lifes, Instances: map[string]*TypeName{}, Pkg: c.pkgObj}}
	if ts.Name.Name == "_" {
		return
	}
	if prev := c.pkg.Insert(tn.Name, tn); prev != nil {
		c.errorf(ts.Name.Pos(), diag.Type, "%s redeclared in this block", tn.Name)
		return
	}
	c.info.Defs[ts.Name] = tn
	c.genericTypes = append(c.genericTypes, tn)
}

// genericRecv recognizes the receiver type of a method of a generic type:
// G[T], ref[G[T]] or mut[G[T]]. It returns the type and the receiver's type
// parameter names.
func (c *checker) genericRecv(fd *ast.FuncDecl) (*TypeName, []string) {
	if fd.Recv == nil || len(fd.Recv.List) != 1 {
		return nil, nil
	}
	e := fd.Recv.List[0].Type
	if ix, ok := e.(*ast.IndexExpr); ok {
		if id, ok := ix.X.(*ast.Ident); ok && (id.Name == "ref" || id.Name == "mut") {
			e = ix.Index
		}
	}
	var base ast.Expr
	var args []ast.Expr
	switch x := e.(type) {
	case *ast.IndexExpr:
		base, args = x.X, []ast.Expr{x.Index}
	case *ast.IndexListExpr:
		base, args = x.X, x.Indices
	default:
		return nil, nil
	}
	id, ok := base.(*ast.Ident)
	if !ok {
		return nil, nil
	}
	tn, ok := c.pkg.Lookup(id.Name).(*TypeName)
	if !ok || tn.Generic == nil {
		return nil, nil
	}
	var names []string
	for _, a := range args {
		n, ok := a.(*ast.Ident)
		if !ok {
			c.errorf(a.Pos(), diag.Type, "receiver type parameter %s must be an identifier", exprStr(a))
			return tn, nil
		}
		names = append(names, n.Name)
	}
	np := len(tn.Generic.Params)
	if len(names) != np && len(names) != np+len(tn.Generic.Lifes) {
		c.errorf(e.Pos(), diag.Type, "receiver has %d type parameter(s), %s has %d", len(names), tn.Name, np)
		return tn, nil
	}
	return tn, names[:np] // the lifetimes are introduced by the receiver type
}

// ---- constraints ----

func isTermExpr(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BinaryExpr:
		return x.Op == token.OR
	case *ast.UnaryExpr:
		return x.Op == token.TILDE
	case *ast.ParenExpr:
		return isTermExpr(x.X)
	}
	return false
}

// terms resolves a union of type terms (A | ~B | ...).
func (c *checker) terms(e ast.Expr) ([]*Term, bool) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return c.terms(x.X)
	case *ast.BinaryExpr:
		if x.Op == token.OR {
			a, ok1 := c.terms(x.X)
			b, ok2 := c.terms(x.Y)
			return append(a, b...), ok1 && ok2
		}
	case *ast.UnaryExpr:
		if x.Op == token.TILDE {
			t := c.typ(x.X)
			if t.Kind == Invalid {
				return nil, false
			}
			if Under(t) != t {
				c.errorf(x.Pos(), diag.Type, "invalid use of ~ (underlying type of %s is %s)", t, Under(t))
				return nil, false
			}
			return []*Term{{Tilde: true, Type: t}}, true
		}
	}
	t := c.typ(e)
	if t.Kind == Invalid {
		return nil, false
	}
	if t.Kind == Named && !t.Name.resolved {
		c.resolveNamed(t.Name)
	}
	if IsIface(t) {
		// a constraint interface with a type set and nothing else
		// (Signed | Unsigned) contributes its terms, as in Go (0072
		// decision 6)
		if u := Under(t); u.HasTerms && len(u.Methods) == 0 && !u.NeedComparable && !u.NeedCopyable && !u.NeedZeroable && !u.NeedCloneable {
			return u.Terms, true
		}
		c.errorf(e.Pos(), diag.Unsupported, "interfaces in type unions are supported only when they have a type set and no methods")
		return nil, false
	}
	return []*Term{{Type: t}}, true
}

// constraint resolves a constraint expression.
func (c *checker) constraint(e ast.Expr) *Constraint {
	save := c.inConstraint
	c.inConstraint = true
	defer func() { c.inConstraint = save }()
	if isTermExpr(e) {
		ts, ok := c.terms(e)
		if !ok {
			return nil
		}
		return &Constraint{HasTerms: true, Terms: ts}
	}
	t := c.typ(e)
	if t.Kind == Invalid {
		return nil
	}
	if t.Kind == Named && !t.Name.resolved {
		c.resolveNamed(t.Name)
	}
	u := Under(t)
	if u.Kind == Iface {
		return &Constraint{HasTerms: u.HasTerms, Terms: u.Terms, Comparable: u.NeedComparable, Copyable: u.NeedCopyable, Zeroable: u.NeedZeroable, Cloneable: u.NeedCloneable, Methods: u.Methods}
	}
	return &Constraint{HasTerms: true, Terms: []*Term{{Type: t}}}
}

// IsConstraintIface reports whether t is an interface that may only be used
// as a constraint (it has a type set, comparable, copyable or zeroable).
func IsConstraintIface(t *Type) bool {
	u := Under(t)
	return u != nil && u.Kind == Iface && (u.HasTerms || u.NeedComparable || u.NeedCopyable || u.NeedZeroable)
}

// addTypeElem merges a type-set element of an interface literal (a union
// or a non-interface type) into t, intersecting with earlier ones.
func (c *checker) addTypeElem(t *Type, e ast.Expr) {
	ts, ok := c.terms(e)
	if !ok {
		return
	}
	c.intersectTerms(t, ts, true)
}

func (c *checker) intersectTerms(t *Type, ts []*Term, has bool) {
	if !has {
		return
	}
	if !t.HasTerms {
		t.HasTerms, t.Terms = true, ts
		return
	}
	var out []*Term
	for _, a := range t.Terms {
		for _, b := range ts {
			switch {
			case Identical(a.Type, b.Type):
				out = append(out, &Term{Tilde: a.Tilde && b.Tilde, Type: a.Type})
			case a.Tilde && Identical(Under(b.Type), a.Type):
				out = append(out, b)
			case b.Tilde && Identical(Under(a.Type), b.Type):
				out = append(out, a)
			}
		}
	}
	t.Terms = out
}

// inTerms reports whether t is in the type set of terms.
func inTerms(t *Type, terms []*Term) bool {
	for _, tm := range terms {
		if Identical(t, tm.Type) || tm.Tilde && Identical(Under(t), tm.Type) {
			return true
		}
	}
	return false
}

// ---- type arguments ----

// typeArgOK reports why t cannot be a type argument ("" if it can).
func typeArgOK(t *Type) string {
	switch t.Kind {
	case Invalid:
		return "invalid"
	case Tuple, WaitGroup, Guard, DeferList:
		return fmt.Sprintf("%s cannot be a type argument", t)
	}
	if IsUntyped(t) {
		return "untyped"
	}
	if IsConstraintIface(t) {
		return fmt.Sprintf("%s is a constraint, not a type", t)
	}
	if containsRef(t) {
		return fmt.Sprintf("type arguments must be owned types; %s holds a reference (references, views, borrowing closures and borrowing structs cannot be type arguments)", t)
	}
	return ""
}

// satisfies checks that targ satisfies the constraint of tp.
func (c *checker) satisfies(targ *Type, tp *TParam, b *Constraint, pos token.Pos, of string) bool {
	if why := typeArgOK(targ); why != "" {
		if why != "invalid" {
			c.errorf(pos, diag.Type, "cannot use %s as type argument for %s of %s: %s", targ, tp.Name, of, why)
		}
		return false
	}
	cons := exprStr(tp.Expr)
	if b == nil {
		if tp.Dep {
			c.errorf(pos, diag.Type, "%s does not satisfy %s (type argument for %s of %s): the constraint is not valid for these type arguments", targ, cons, tp.Name, of)
		}
		return false
	}
	fail := func(why string) bool {
		c.errorf(pos, diag.Type, "%s does not satisfy %s (type argument for %s of %s): %s", targ, cons, tp.Name, of, why)
		return false
	}
	if targ.Kind == Named && targ.Name.Archetype && targ.Name.Bound != nil {
		return c.implies(targ.Name.Bound, b, fail)
	}
	if b.HasTerms && !inTerms(targ, b.Terms) {
		return fail(fmt.Sprintf("%s is not in the type set", targ))
	}
	if b.Comparable && !Comparable(targ) {
		return fail("only booleans, numbers and strings are comparable")
	}
	if b.Copyable && !IsCopy(targ) {
		return fail(fmt.Sprintf("%s is not implicitly copyable", targ))
	}
	if b.Zeroable && !Zeroable(targ) {
		return fail(fmt.Sprintf("%s has no zero value", targ))
	}
	if len(b.Methods) > 0 || b.Cloneable {
		if ok, why := Implements(targ, &Type{Kind: Iface, Methods: b.Methods, NeedCloneable: b.Cloneable}); !ok {
			return fail(why)
		}
	}
	return true
}

// implies checks that every type satisfying a (an archetype's constraint)
// satisfies b.
func (c *checker) implies(a, b *Constraint, fail func(string) bool) bool {
	if b.HasTerms {
		if !a.HasTerms {
			return fail("its type set is not restricted to the required types")
		}
		for _, t := range a.Terms {
			ok := false
			for _, u := range b.Terms {
				if Identical(t.Type, u.Type) && (u.Tilde || !t.Tilde) {
					ok = true
				}
			}
			if !ok {
				return fail(fmt.Sprintf("%s is not in the type set", termString(t)))
			}
		}
	}
	all := func(p func(*Type) bool) bool {
		if !a.HasTerms {
			return false
		}
		for _, t := range a.Terms {
			if !p(t.Type) {
				return false
			}
		}
		return true
	}
	if b.Comparable && !a.Comparable && !all(Comparable) {
		return fail("it is not constrained to be comparable")
	}
	if b.Copyable && !a.Copyable && !all(IsCopy) {
		return fail("it is not constrained to be copyable")
	}
	// type arguments are owned types, and an owned copyable or
	// comparable type (numbers, booleans, strings, structs and arrays of
	// numbers; no Drop) always has a zero value
	if b.Zeroable && !a.Zeroable && !a.Copyable && !a.Comparable && !all(Zeroable) {
		return fail("it is not constrained to have a zero value")
	}
	for _, m := range b.Methods {
		var have *IMethod
		for _, n := range a.Methods {
			if n.Name == m.Name {
				have = n
			}
		}
		if have == nil {
			return fail("missing method " + m.Name)
		}
		if !SameSignature(have.Sig, m.Sig) || have.Mut && !m.Mut {
			return fail("method " + m.Name + " has a different signature or receiver")
		}
	}
	return true
}

func termString(t *Term) string {
	if t.Tilde {
		return "~" + t.Type.String()
	}
	return t.Type.String()
}

func typeListString(ts []*Type) string {
	var parts []string
	for _, t := range ts {
		parts = append(parts, t.String())
	}
	return strings.Join(parts, ",")
}

// maxTypeDepth bounds the nesting of type arguments, which stops
// polymorphic recursion (F[T] instantiating F[[]T]).
const maxTypeDepth = 16

func typeDepth(ts []*Type) int {
	d := 0
	var walk func(t *Type, n int)
	walk = func(t *Type, n int) {
		if t == nil || n > maxTypeDepth+1 {
			return
		}
		if n > d {
			d = n
		}
		switch t.Kind {
		case Named:
			for _, a := range t.Name.TArgs {
				walk(a, n+1)
			}
			return
		case Struct:
			for _, f := range t.Fields {
				walk(f.Type, n+1)
			}
		case Fn, OwnFn, StaticFn:
			for _, p := range t.Params {
				walk(p, n+1)
			}
		}
		walk(t.Elem, n+1)
		walk(t.Key, n+1)
	}
	for _, t := range ts {
		walk(t, 1)
	}
	return d
}

// typeKey identifies a type argument list (named types by identity, at
// any depth: []x/util.T and []y/util.T are different arguments although
// both print as []util.T).
func typeKey(ts []*Type) string {
	var b strings.Builder
	var walk func(t *Type)
	walk = func(t *Type) {
		if t == nil {
			b.WriteString("nil")
			return
		}
		if t.Kind == Named {
			fmt.Fprintf(&b, "N%d", t.Name.ID)
			for _, l := range t.LifeArgs {
				fmt.Fprintf(&b, "'%p", l)
			}
			return
		}
		b.WriteString(t.str(func(tn *TypeName) string { return fmt.Sprintf("N%d", tn.ID) }))
	}
	for _, t := range ts {
		walk(t)
		b.WriteString(";")
	}
	return b.String()
}

// hasArchetype reports whether t mentions an archetype.
func hasArchetype(t *Type) bool {
	if t == nil {
		return false
	}
	switch t.Kind {
	case Named:
		return t.Name.Archetype
	case Struct:
		for _, f := range t.Fields {
			if hasArchetype(f.Type) {
				return true
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if hasArchetype(e) {
				return true
			}
		}
	case Fn, OwnFn, StaticFn:
		for _, p := range t.Params {
			if hasArchetype(p) {
				return true
			}
		}
	}
	return hasArchetype(t.Elem) || hasArchetype(t.Key)
}

// ---- instantiation ----

// ctxState is the checker state saved around an instantiation, which may
// happen in the middle of checking another declaration.
type ctxState struct {
	pkg                    *Scope
	pkgObj                 *Package
	scope                  *Scope
	fn                     *Func
	loopDepth, switchDepth int
	iotaStack              []int64
	deferLit               *ast.FuncLit
	inReturn, blankFirst   bool
	lifes                  map[string]*Lifetime
	implicitLifes          bool
	borrowStruct           *TypeName
	noNamedLifes           string
	wgDecl, inConstraint   bool
	initSpec               *globalSpec
	instName               string
	instMethod, inTypeDecl bool
}

func (c *checker) save() ctxState {
	return ctxState{c.pkg, c.pkgObj, c.scope, c.fn, c.loopDepth, c.switchDepth, c.iotaStack, c.deferLit,
		c.inReturn, c.blankFirst, c.lifes, c.implicitLifes, c.borrowStruct, c.noNamedLifes, c.wgDecl,
		c.inConstraint, c.initSpec, c.instName, c.instMethod, c.inTypeDecl}
}

func (c *checker) restore(s ctxState) {
	c.pkg, c.pkgObj, c.scope, c.fn, c.loopDepth, c.switchDepth, c.iotaStack, c.deferLit = s.pkg, s.pkgObj, s.scope, s.fn, s.loopDepth, s.switchDepth, s.iotaStack, s.deferLit
	c.inReturn, c.blankFirst, c.lifes, c.implicitLifes, c.borrowStruct, c.noNamedLifes, c.wgDecl = s.inReturn, s.blankFirst, s.lifes, s.implicitLifes, s.borrowStruct, s.noNamedLifes, s.wgDecl
	c.inConstraint, c.initSpec, c.instName, c.instMethod, c.inTypeDecl = s.inConstraint, s.initSpec, s.instName, s.instMethod, s.inTypeDecl
}

// inPackage runs f in a fresh declaration context of package p.
func (c *checker) inPackage(p *Package, f func()) {
	s := c.save()
	c.pkg, c.pkgObj, c.scope, c.fn = p.Scope, p, p.Scope, nil
	c.loopDepth, c.switchDepth, c.iotaStack, c.deferLit = 0, 0, nil, nil
	c.inReturn, c.blankFirst, c.lifes, c.implicitLifes, c.borrowStruct, c.noNamedLifes, c.wgDecl = false, false, nil, false, nil, "", false
	c.inConstraint, c.initSpec, c.instName, c.instMethod, c.inTypeDecl = false, nil, "", false, false
	f()
	c.restore(s)
}

// bindScope returns a scope of p binding names to targs.
func bindScope(p *Package, names []string, targs []*Type) *Scope {
	s := NewScope(p.Scope)
	for i, n := range names {
		if n != "_" {
			s.Insert(n, &TypeName{Name: n, Alias: targs[i], resolved: true, Pkg: p})
		}
	}
	return s
}

func paramNames(ps []*TParam) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Name)
	}
	return out
}

// instantiateFunc returns the instance of generic function g for targs
// (already validated), creating and queueing it on first use.
func (c *checker) instantiateFunc(g *Func, targs []*Type, pos token.Pos) *Func {
	gf := g.Generic
	key := typeKey(targs)
	if f, ok := gf.Instances[key]; ok {
		return f
	}
	if typeDepth(targs) > maxTypeDepth {
		c.errorf(pos, diag.Type, "instantiation cycle: %s is instantiated with ever larger type arguments (%s)", g.Name, typeListString(targs))
		gf.Instances[key] = nil
		return nil
	}
	fd := cloneAST(g.Decl)
	fd.Type.TypeParams = lifeOnly(fd.Type.TypeParams)
	scope := bindScope(gf.Pkg, paramNames(gf.Params), targs)
	arch := false
	for _, t := range targs {
		arch = arch || hasArchetype(t)
	}
	var f *Func
	c.inPackage(gf.Pkg, func() {
		c.scope = scope
		c.instName = g.Name + "[" + typeListString(targs) + "]"
		f = c.funcDecl(fd)
	})
	gf.Instances[key] = f
	if f == nil {
		return nil
	}
	f.Origin, f.TArgs, f.TScope, f.Archetype, f.InstPos = g, targs, scope, arch, pos
	f.Source = g.Decl
	c.pending = append(c.pending, f)
	return f
}

// instantiateType returns the instance of generic type tn for targs.
func (c *checker) instantiateType(tn *TypeName, targs []*Type, pos token.Pos) *TypeName {
	gt := tn.Generic
	key := typeKey(targs)
	if inst, ok := gt.Instances[key]; ok {
		return inst
	}
	if typeDepth(targs) > maxTypeDepth {
		c.errorf(pos, diag.Type, "instantiation cycle: %s is instantiated with ever larger type arguments", tn.Name)
		return nil
	}
	spec := cloneAST(tn.Spec)
	spec.TypeParams = lifeOnly(spec.TypeParams)
	arch := false
	for _, t := range targs {
		arch = arch || hasArchetype(t)
	}
	scope := bindScope(gt.Pkg, paramNames(gt.Params), targs)
	inst := &TypeName{Name: tn.Name + "[" + typeListString(targs) + "]", Pos: tn.Pos, Spec: spec, Methods: map[string]*Func{},
		ID: c.id(), Pkg: gt.Pkg, Origin: tn, TArgs: targs, TScope: scope, Archetype: arch}
	if spec.TypeParams != nil {
		inst.LifeParams, _ = c.lifetimeParams(spec.TypeParams, nil) // a borrowing struct (0026)
	}
	gt.Instances[key] = inst
	c.instDepth++
	c.inPackage(gt.Pkg, func() {
		c.scope = scope
		c.resolveNamed(inst)
		for _, m := range gt.Methods {
			fd := cloneAST(m.decl)
			ms := bindScope(gt.Pkg, m.names, targs)
			c.scope, c.instMethod = ms, true
			f := c.funcDecl(fd)
			c.instMethod = false
			if f != nil {
				f.TScope, f.Archetype, f.TArgs, f.InstPos = ms, arch, targs, pos
				f.Source = m.decl
				c.pending = append(c.pending, f)
			}
		}
	})
	c.instDepth--
	c.info.TypeNames = append(c.info.TypeNames, inst)
	if c.typesDone {
		c.validateTypes([]*TypeName{inst})
	}
	return inst
}

// typeArgs resolves explicit type arguments and checks them against ps.
func (c *checker) typeArgs(args []ast.Expr, ps []*TParam, of string, pos token.Pos, partial bool) ([]*Type, bool) {
	if len(args) > len(ps) || !partial && len(args) < len(ps) {
		c.errorf(pos, diag.Type, "got %d type arguments but %s has %d type parameters", len(args), of, len(ps))
		return nil, false
	}
	var out []*Type
	ok := true
	for _, a := range args {
		t := c.typ(a)
		if t.Kind == Invalid {
			ok = false
		}
		out = append(out, t)
	}
	return out, ok
}

// checkTypeArgs validates complete type arguments against ps.
func (c *checker) checkTypeArgs(targs []*Type, ps []*TParam, of string, pos token.Pos) bool {
	ok := true
	for i, t := range targs {
		if !c.satisfies(t, ps[i], c.boundFor(ps[i], targs), pos, of) {
			ok = false
		}
	}
	return ok
}

// genericTypeInstance resolves G[args] for a generic type G.
func (c *checker) genericTypeInstance(e ast.Expr, tn *TypeName, args []ast.Expr) *Type {
	if tn.Generic.bad {
		return TInvalid
	}
	gt := tn.Generic
	var lifeArgs []ast.Expr
	if n := len(gt.Params); len(gt.Lifes) > 0 && len(args) > n {
		args, lifeArgs = args[:n], args[n:] // G[T, a]: lifetimes follow (0026 decision 3)
		if len(lifeArgs) != len(gt.Lifes) {
			c.errorf(e.Pos(), diag.Type, "%s has %d lifetime parameter(s), got %d", tn.Name, len(gt.Lifes), len(lifeArgs))
			return TInvalid
		}
	}
	targs, ok := c.typeArgs(args, gt.Params, tn.Name, e.Pos(), false)
	if !ok || !c.checkTypeArgs(targs, gt.Params, tn.Name, e.Pos()) {
		return TInvalid
	}
	inst := c.instantiateType(tn, targs, e.Pos())
	if inst == nil {
		return TInvalid
	}
	if lifeArgs == nil {
		return inst.Type() // elided lifetimes
	}
	var ls []*Lifetime
	for _, a := range lifeArgs {
		l := c.lifetime(a)
		if l == nil {
			return TInvalid
		}
		ls = append(ls, l)
	}
	return inst.Instance(ls)
}

// ---- calls and inference ----

// isGenericTypeExpr reports whether e names a generic type.
func (c *checker) isGenericTypeExpr(e ast.Expr) bool {
	switch x := unparen(e).(type) {
	case *ast.Ident:
		tn, ok := c.scope.Lookup(x.Name).(*TypeName)
		return ok && tn.Generic != nil
	case *ast.SelectorExpr:
		if _, pk := c.userPkg(x.X); pk != nil && pk.Pkg.Scope != nil {
			tn, ok := pk.Pkg.Scope.objs[x.Sel.Name].(*TypeName)
			return ok && tn.Generic != nil
		}
	}
	return false
}

// genericFuncExpr recognizes F, pkg.F, F[T...] and pkg.F[T...] for a
// generic function F, returning F and the explicit type arguments.
func (c *checker) genericFuncExpr(fun ast.Expr) (*Func, []ast.Expr) {
	var targs []ast.Expr
	base := fun
	switch x := fun.(type) {
	case *ast.IndexExpr:
		base, targs = unparen(x.X), []ast.Expr{x.Index}
	case *ast.IndexListExpr:
		base, targs = unparen(x.X), x.Indices
	}
	var f *Func
	switch x := base.(type) {
	case *ast.Ident:
		g, ok := c.scope.Lookup(x.Name).(*Func)
		if !ok || g.Generic == nil {
			return nil, nil
		}
		c.info.Uses[x] = g
		f = g
	case *ast.SelectorExpr:
		id, pk := c.userPkg(x.X)
		if pk == nil || pk.Pkg.Scope == nil {
			return nil, nil
		}
		if g, ok := pk.Pkg.Scope.objs[x.Sel.Name].(*Func); !ok || g.Generic == nil {
			return nil, nil
		}
		g, ok := c.pkgObject(x, id, pk).(*Func)
		if !ok {
			return nil, nil
		}
		f = g
	}
	return f, targs
}

// genericFuncValue checks generic function g used as a value with the
// explicit type arguments targs (0029): the instance is an ordinary
// function value of its instantiated signature, the same compiled
// function calls use.
func (c *checker) genericFuncValue(e ast.Expr, g *Func, explicit []ast.Expr) TV {
	gf := g.Generic
	c.noteRef(g)
	if gf.bad {
		return invalid
	}
	if fl := g.Decl.Type.TypeParams; fl != nil {
		for _, f := range fl.List {
			if isLifetimeField(f) {
				c.errorf(e.Pos(), diag.Unsupported, "generic function %s has lifetime parameters and cannot be used as a value (function types carry no lifetime parameters)", g.Name)
				return invalid
			}
		}
	}
	pos := e.Pos()
	hint := c.valueHint
	c.valueHint = nil
	if hint != nil && hint.Kind != Fn && hint.Kind != OwnFn {
		hint = nil
	}
	if hint == nil && len(explicit) == 0 {
		c.errorf(pos, diag.Type, "cannot use generic function %s without instantiation", g.Name)
		return invalid
	}
	targs, ok := c.typeArgs(explicit, gf.Params, g.Name, pos, hint != nil)
	if !ok {
		return invalid
	}
	if len(targs) < len(gf.Params) {
		if hint == nil {
			c.errorf(pos, diag.Type, "cannot use generic function %s without instantiation", g.Name)
			return invalid
		}
		if targs, ok = c.inferFromTarget(e, g, targs, hint); !ok {
			return invalid
		}
	}
	if !c.checkTypeArgs(targs, gf.Params, g.Name, pos) {
		return invalid
	}
	inst := c.instantiateFunc(g, targs, pos)
	if inst == nil {
		return invalid
	}
	if hint != nil && len(explicit) < len(gf.Params) {
		if why := sigMismatch(g, inst.Sig(), hint); why != "" {
			c.errorf(pos, diag.Type, "cannot use generic function %s as %s value (%s)", g.Name, WithOwned(hint, false), why)
			return invalid
		}
	}
	if inst.HasNamedLifetimes() {
		c.errorf(pos, diag.Unsupported, "function %s names lifetimes in its signature and cannot be used as a function value (function types elide lifetimes)", exprStr(e))
		return invalid
	}
	c.noteRef(inst)
	c.info.FuncVals[funcValIdent(e)] = inst
	return TV{Mode: Value, Type: inst.Sig()}
}

// inferFromGenericArg binds type parameters of the called generic g
// (tps, bind) from an argument that is generic function ga used as a
// value for a parameter of type pe: ga's type arguments are inferred from
// the parts of pe already known, and its instance's signature is unified
// with pe. Failures are left to the argument's own check.
func (c *checker) inferFromGenericArg(g *Func, tps map[string]bool, bind map[string]*Type, ga *Func, explicit []ast.Expr, pe ast.Expr) {
	ft, isFunc := unparen(pe).(*ast.FuncType)
	if !isFunc || ga.Generic.bad {
		return
	}
	known := func(x ast.Expr) bool {
		ok := true
		ast.Inspect(x, func(n ast.Node) bool {
			if id, isID := n.(*ast.Ident); isID && tps[id.Name] && bind[id.Name] == nil {
				ok = false
			}
			return ok
		})
		return ok
	}
	resolve := func(x ast.Expr) *Type {
		var names []string
		var targs []*Type
		for _, p := range g.Generic.Params {
			if t := bind[p.Name]; t != nil {
				names, targs = append(names, p.Name), append(targs, t)
			}
		}
		var t *Type
		c.inPackage(g.Generic.Pkg, func() {
			c.scope = bindScope(g.Generic.Pkg, names, targs)
			t = c.typ(cloneAST(x))
		})
		return t
	}
	itps := map[string]bool{}
	ibind := map[string]*Type{}
	targs, ok := c.typeArgs(explicit, ga.Generic.Params, ga.Name, pe.Pos(), true)
	if !ok {
		return
	}
	for i, p := range ga.Generic.Params {
		itps[p.Name] = true
		if i < len(targs) {
			ibind[p.Name] = targs[i]
		}
	}
	ops, ors := declExprs(ft)
	ips, irs := declExprs(ga.Decl.Type)
	if len(ops) != len(ips) || len(ors) != len(irs) {
		return
	}
	restore := c.declScope(ga.Generic.Pkg)
	defer func() { restore() }()
	for i := range ops {
		if known(ops[i]) {
			if t := resolve(ops[i]); t.Kind != Invalid && !c.unify(ips[i], t, itps, ibind) {
				return
			}
		}
	}
	for i := range ors {
		if known(ors[i]) {
			if t := resolve(ors[i]); t.Kind != Invalid && !c.unify(irs[i], t, itps, ibind) {
				return
			}
		}
	}
	var all []*Type
	for _, p := range ga.Generic.Params {
		if ibind[p.Name] == nil {
			return
		}
		all = append(all, ibind[p.Name])
	}
	if !c.checkTypeArgs(all, ga.Generic.Params, ga.Name, pe.Pos()) {
		return
	}
	restore()
	restore = c.declScope(g.Generic.Pkg)
	inst := c.instantiateFunc(ga, all, pe.Pos())
	if inst == nil {
		return
	}
	c.unify(ft, inst.Sig(), tps, bind)
}

// declExprs returns the parameter and result type expressions of a
// function declaration, one per parameter or result.
func declExprs(ft *ast.FuncType) (params, results []ast.Expr) {
	list := func(fl *ast.FieldList) []ast.Expr {
		var out []ast.Expr
		if fl == nil {
			return nil
		}
		for _, f := range fl.List {
			n := max(len(f.Names), 1)
			for i := 0; i < n; i++ {
				out = append(out, f.Type)
			}
		}
		return out
	}
	return list(ft.Params), list(ft.Results)
}

// resultTypes returns the result types of function type t.
func resultTypes(t *Type) []*Type {
	switch {
	case t.Elem == nil:
		return nil
	case t.Elem.Kind == Tuple: // TVoid is the empty tuple
		return t.Elem.Elems
	}
	return []*Type{t.Elem}
}

// inferFromTarget infers the type arguments of generic function g used as
// a value of function type target (0029 decision 2): its declared
// signature is unified with target, as Go does.
func (c *checker) inferFromTarget(e ast.Expr, g *Func, known []*Type, target *Type) ([]*Type, bool) {
	gf := g.Generic
	defer c.declScope(gf.Pkg)()
	tps := map[string]bool{}
	bind := map[string]*Type{}
	for i, p := range gf.Params {
		tps[p.Name] = true
		if i < len(known) {
			bind[p.Name] = known[i]
		}
	}
	tstr := WithOwned(target, false)
	ps, rs := declExprs(g.Decl.Type)
	trs := resultTypes(target)
	variadic := len(ps) > 0 && isEllipsis(ps[len(ps)-1])
	switch {
	case len(ps) != len(target.Params) || variadic != target.Variadic:
		c.errorf(e.Pos(), diag.Type, "cannot use generic function %s as %s value (%s has %d parameters)", g.Name, tstr, g.Name, len(ps))
		return nil, false
	case len(rs) != len(trs):
		c.errorf(e.Pos(), diag.Type, "cannot use generic function %s as %s value (%s has %d results)", g.Name, tstr, g.Name, len(rs))
		return nil, false
	}
	for i, pe := range ps {
		if ell, ok := pe.(*ast.Ellipsis); ok {
			pe = &ast.ArrayType{Elt: ell.Elt}
		}
		if !c.unify(pe, target.Params[i], tps, bind) {
			c.errorf(e.Pos(), diag.Type, "cannot use generic function %s as %s value (%s)", g.Name, tstr, position(g.Name, "parameter", i, len(ps), ps[i]))
			return nil, false
		}
	}
	for i, re := range rs {
		if !c.unify(re, trs[i], tps, bind) {
			c.errorf(e.Pos(), diag.Type, "cannot use generic function %s as %s value (%s)", g.Name, tstr, position(g.Name, "result", i, len(rs), rs[i]))
			return nil, false
		}
	}
	c.coreInfer(gf.Params, tps, bind)
	var out []*Type
	for _, p := range gf.Params {
		t := bind[p.Name]
		if t == nil {
			// a parameter or result mentioning p whose target type did not
			// bind it does not match (ref[T] against int); otherwise the
			// target says nothing about p
			why := ""
			for i, x := range append(append([]ast.Expr{}, ps...), rs...) {
				if why == "" && mentionsName(x, p.Name) {
					if i < len(ps) {
						why = position(g.Name, "parameter", i, len(ps), x)
					} else {
						why = position(g.Name, "result", i-len(ps), len(rs), x)
					}
				}
			}
			if why != "" {
				c.errorf(e.Pos(), diag.Type, "cannot use generic function %s as %s value (%s)", g.Name, tstr, why)
			} else {
				c.errorf(e.Pos(), diag.Type, "cannot use generic function %s as %s value: cannot infer %s", g.Name, tstr, p.Name)
			}
			return nil, false
		}
		out = append(out, t)
	}
	return out, true
}

// mentionsName reports whether type expression x uses the identifier name.
func mentionsName(x ast.Expr, name string) bool {
	found := false
	ast.Inspect(x, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
		}
		return !found
	})
	return found
}

func isEllipsis(e ast.Expr) bool {
	_, ok := e.(*ast.Ellipsis)
	return ok
}

// position describes the i-th parameter or result of g: "Show's
// parameter is ref[T]", "Pair's parameter 2 is V".
func position(g, what string, i, n int, x ast.Expr) string {
	if n == 1 {
		return fmt.Sprintf("%s's %s is %s", g, what, exprStr(x))
	}
	return fmt.Sprintf("%s's %s %d is %s", g, what, i+1, exprStr(x))
}

// sigMismatch explains how the instance signature sig of g differs from
// the target function type, or returns "".
func sigMismatch(g *Func, sig, target *Type) string {
	ps, rs := declExprs(g.Decl.Type)
	for i := range sig.Params {
		if i < len(target.Params) && !Identical(sig.Params[i], target.Params[i]) {
			return position(g.Name, "parameter", i, len(ps), ps[i])
		}
	}
	srs, trs := resultTypes(sig), resultTypes(target)
	for i := range srs {
		if i < len(trs) && !Identical(srs[i], trs[i]) {
			return position(g.Name, "result", i, len(rs), rs[i])
		}
	}
	return ""
}

// funcValIdent returns F for F, pkg.F, F[...] and pkg.F[...].
func funcValIdent(e ast.Expr) *ast.Ident {
	e = unparen(e)
	switch x := e.(type) {
	case *ast.IndexExpr:
		e = unparen(x.X)
	case *ast.IndexListExpr:
		e = unparen(x.X)
	}
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return sel.Sel
	}
	return e.(*ast.Ident)
}

// genericFuncCall checks a call of generic function g with explicit type
// arguments explicit (possibly fewer than its parameters; the rest are
// inferred from the arguments).
func (c *checker) genericFuncCall(e *ast.CallExpr, g *Func, explicit []ast.Expr) TV {
	gf := g.Generic
	c.noteRef(g)
	if gf.bad {
		c.argsOnly(e)
		return invalid
	}
	if v := c.refVariant(e, g, explicit); v != nil {
		g, gf = v, v.Generic
	}
	targs, ok := c.typeArgs(explicit, gf.Params, g.Name, e.Fun.Pos(), true)
	if !ok {
		c.argsOnly(e)
		return invalid
	}
	if len(targs) < len(gf.Params) {
		targs, ok = c.infer(e, g, targs)
		if !ok {
			c.argsOnly(e)
			return invalid
		}
	}
	if !c.checkTypeArgs(targs, gf.Params, g.Name, e.Fun.Pos()) {
		c.argsOnly(e)
		return invalid
	}
	if v := c.copyVariant(g, targs); v != nil {
		g = v
	}
	inst := c.instantiateFunc(g, targs, e.Fun.Pos())
	if inst == nil {
		c.argsOnly(e)
		return invalid
	}
	c.noteRef(inst)
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	c.info.Calls[e] = &CallInfo{Kind: CallFunc, Func: inst}
	c.args(e, inst.Params, exprStr(e.Fun), inst.Variadic)
	return c.result(inst)
}

// infer infers the missing type arguments of a call of g from the types of
// its arguments (Go's function argument type inference, without core
// types): typed arguments first, then untyped constants take their default
// type.
func (c *checker) infer(e *ast.CallExpr, g *Func, known []*Type) ([]*Type, bool) {
	gf := g.Generic
	defer c.declScope(gf.Pkg)()
	tps := map[string]bool{}
	bind := map[string]*Type{}
	for i, p := range gf.Params {
		tps[p.Name] = true
		if i < len(known) {
			bind[p.Name] = known[i]
		}
	}
	var pexprs []ast.Expr
	for _, f := range g.Decl.Type.Params.List {
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		for i := 0; i < n; i++ {
			pexprs = append(pexprs, f.Type)
		}
	}
	mentions := func(x ast.Expr) bool {
		found := false
		ast.Inspect(x, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && tps[id.Name] {
				found = true
			}
			return !found
		})
		return found
	}
	type untyped struct {
		param string
		t     *Type
	}
	var consts []untyped
	type genericArg struct {
		g        *Func
		explicit []ast.Expr
		pe       ast.Expr
	}
	var deferred []genericArg
	ok := true
	args := c.expandArgs(e, nil) // f(g()) infers from g's results (0024)
	defer c.endArgs(e)
	for i, a := range args {
		var pe ast.Expr
		switch {
		case i < len(pexprs):
			pe = pexprs[i]
		case len(pexprs) > 0:
			pe = pexprs[len(pexprs)-1]
		default:
			continue
		}
		if ell, isEll := pe.(*ast.Ellipsis); isEll {
			if e.Ellipsis.IsValid() {
				pe = &ast.ArrayType{Elt: ell.Elt}
			} else {
				pe = ell.Elt
			}
		} else if i >= len(pexprs) {
			continue
		}
		if !mentions(pe) {
			continue
		}
		var at *Type
		if fl, isLit := unparen(a).(*ast.FuncLit); isLit {
			at = c.funcType(fl.Type)
		} else if u, isAddr := unparen(a).(*ast.UnaryExpr); isAddr && u.Op == token.AND && isFuncLitExpr(u.X) {
			// &func(...) {...}: an owning closure literal (0072 7e)
			at = WithOwned(c.funcType(unparen(u.X).(*ast.FuncLit).Type), true)
		} else if containsFuncLit(a) {
			continue
		} else if ga, ta := c.genericFuncExpr(unparen(a)); ga != nil && len(ta) < len(ga.Generic.Params) {
			// a generic function value: its type arguments come from this
			// parameter's type once the call's are known (0029 decision 2)
			deferred = append(deferred, genericArg{ga, ta, pe})
			continue
		} else {
			tv := c.expr(a, nil)
			if tv.Type.Kind == Invalid {
				ok = false
				continue
			}
			if tv.Mode == Constant && IsUntyped(tv.Type) {
				if id, isID := unparen(pe).(*ast.Ident); isID && tps[id.Name] {
					consts = append(consts, untyped{id.Name, tv.Type})
				}
				continue
			}
			if tv.Type.Kind == UntypedNil {
				continue
			}
			at = tv.Type
		}
		if at.Kind == Invalid {
			ok = false
			continue
		}
		if !c.unify(pe, at, tps, bind) {
			c.errorf(a.Pos(), diag.Type, "in call to %s, type %s of %s does not match inferred type", g.Name, at, exprStr(a))
			ok = false
		}
	}
	// untyped constants: the default type of the "largest" kind
	rank := func(t *Type) int {
		switch t.Kind {
		case UntypedBool:
			return 0
		case UntypedInt:
			return 1
		case UntypedRune:
			return 2
		case UntypedFloat:
			return 3
		case UntypedComplex:
			return 4
		}
		return 5
	}
	best := map[string]*Type{}
	for _, u := range consts {
		if bind[u.param] != nil {
			continue
		}
		if b := best[u.param]; b == nil || rank(u.t) > rank(b) {
			best[u.param] = u.t
		}
	}
	for n, t := range best {
		bind[n] = Default(t)
	}
	// generic function arguments last, as Go does: instantiated from the
	// parameter types known so far, their signatures bind the rest
	// (Map(xs, Show) infers U from Show[T]'s result)
	for _, d := range deferred {
		if ok {
			c.inferFromGenericArg(g, tps, bind, d.g, d.explicit, d.pe)
		}
	}
	if ok {
		c.coreInfer(gf.Params, tps, bind)
	}
	var out []*Type
	for _, p := range gf.Params {
		t := bind[p.Name]
		if t == nil {
			if ok {
				c.errorf(e.Rparen, diag.Type, "in call to %s, cannot infer %s", g.Name, p.Name)
			}
			return nil, false
		}
		out = append(out, t)
	}
	return out, ok
}

// coreTerm returns X for a constraint expression ~X or X that is a single
// type literal mentioning type parameters (S ~[]E, M ~map[K]V).
func coreTerm(e ast.Expr) ast.Expr {
	switch x := unparen(e).(type) {
	case *ast.UnaryExpr:
		if x.Op == token.TILDE {
			return unparen(x.X)
		}
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType:
		return x
	}
	return nil
}

// coreInfer is Go's core-type inference (0026 decision 6): a parameter
// whose constraint is a single term ~X (or X) mentioning other type
// parameters is unified with X: S = []int gives E = int, and an unbound
// S whose X is fully known becomes X.
func (c *checker) coreInfer(ps []*TParam, tps map[string]bool, bind map[string]*Type) {
	for round := 0; round < len(ps); round++ {
		changed := false
		for _, p := range ps {
			if !p.Dep {
				continue
			}
			x := coreTerm(p.Expr)
			if x == nil {
				continue
			}
			if t := bind[p.Name]; t != nil {
				before := len(bind)
				c.unify(x, Under(t), tps, bind)
				changed = changed || len(bind) > before
				continue
			}
			known := true
			ast.Inspect(x, func(n ast.Node) bool {
				if id, isID := n.(*ast.Ident); isID && tps[id.Name] && bind[id.Name] == nil {
					known = false
				}
				return known
			})
			if !known {
				continue
			}
			var targs []*Type
			for _, q := range ps {
				targs = append(targs, bind[q.Name])
			}
			var t *Type
			c.inPackage(p.pkg, func() {
				c.scope = bindScope(p.pkg, paramNames(p.group), targs)
				t = c.typ(x)
			})
			if t != nil && t.Kind != Invalid {
				bind[p.Name] = t
				changed = true
			}
		}
		if !changed {
			return
		}
	}
}

func containsFuncLit(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			found = true
		}
		return !found
	})
	return found
}

// unify matches the parameter type expression pe against the argument
// type at, binding type parameters; it reports false on a conflicting
// binding (structural mismatches are left to the assignment check).
// declScope makes unify resolve the names of a generic declaration in
// pkg's scope until the returned function restores the previous one.
func (c *checker) declScope(pkg *Package) func() {
	saved := c.uscope
	if pkg != nil && pkg.Scope != nil {
		c.uscope = pkg.Scope
	}
	return func() { c.uscope = saved }
}

func (c *checker) unify(pe ast.Expr, at *Type, tps map[string]bool, bind map[string]*Type) bool {
	switch x := pe.(type) {
	case *ast.ParenExpr:
		return c.unify(x.X, at, tps, bind)
	case *ast.Ident:
		if !tps[x.Name] {
			return true
		}
		if prev := bind[x.Name]; prev != nil {
			return Identical(prev, at)
		}
		bind[x.Name] = at
		return true
	case *ast.StarExpr:
		switch at.Kind {
		case Box:
			return c.unify(x.X, at.Elem, tps, bind)
		case OwnFn:
			return c.unify(x.X, WithOwned(at, false), tps, bind)
		}
	case *ast.ArrayType:
		u := Under(at)
		if x.Len == nil && u.Kind == Slice || x.Len != nil && u.Kind == Array {
			return c.unify(x.Elt, u.Elem, tps, bind)
		}
	case *ast.MapType:
		if u := Under(at); u.Kind == Map {
			return c.unify(x.Key, u.Key, tps, bind) && c.unify(x.Value, u.Elem, tps, bind)
		}
	case *ast.ChanType:
		if u := Under(at); u.Kind == Chan {
			return c.unify(x.Value, u.Elem, tps, bind)
		}
	case *ast.FuncType:
		u := Under(at)
		if u.Kind != Fn && u.Kind != OwnFn {
			return true
		}
		var ps []ast.Expr
		for _, f := range x.Params.List {
			n := len(f.Names)
			if n == 0 {
				n = 1
			}
			for i := 0; i < n; i++ {
				ps = append(ps, f.Type)
			}
		}
		for i := 0; i < len(ps) && i < len(u.Params); i++ {
			if !c.unify(ps[i], u.Params[i], tps, bind) {
				return false
			}
		}
		var rs []ast.Expr
		if x.Results != nil {
			for _, f := range x.Results.List {
				n := len(f.Names)
				if n == 0 {
					n = 1
				}
				for i := 0; i < n; i++ {
					rs = append(rs, f.Type)
				}
			}
		}
		switch {
		case len(rs) == 1:
			return c.unify(rs[0], u.Elem, tps, bind)
		case len(rs) > 1 && u.Elem.Kind == Tuple:
			for i := 0; i < len(rs) && i < len(u.Elem.Elems); i++ {
				if !c.unify(rs[i], u.Elem.Elems[i], tps, bind) {
					return false
				}
			}
		}
	case *ast.IndexExpr, *ast.IndexListExpr:
		var base ast.Expr
		var args []ast.Expr
		if ix, ok := x.(*ast.IndexExpr); ok {
			base, args = ix.X, []ast.Expr{ix.Index}
		} else {
			il := x.(*ast.IndexListExpr)
			base, args = il.X, il.Indices
		}
		if sel, ok := base.(*ast.SelectorExpr); ok {
			// iter.Seq[T] / iter.Seq2[K, V]: the yield function's
			// parameters (0034 decision 1)
			if pid, ok := sel.X.(*ast.Ident); ok {
				if pk, ok := c.lookupForUnify(pid.Name).(*PkgName); ok && pk.Path == "iter" {
					if y := iterYield(at); y != nil && len(y.Params) == len(args) {
						for i, ix := range args {
							if !c.unify(ix, y.Params[i], tps, bind) {
								return false
							}
						}
					}
				}
			}
			return true
		}
		id, ok := base.(*ast.Ident)
		if !ok {
			return true
		}
		scope := c.scope
		if c.uscope != nil {
			// the generic's declaration is resolved in its own package
			// (a generic of another package names its types unqualified)
			scope = c.uscope
		}
		switch o := scope.Lookup(id.Name).(type) {
		case *Builtin:
			elem := func() *Type {
				switch at.Kind {
				case Ref, MutRef, View, MutView, Box:
					return at.Elem
				}
				if o.Name == "ref" || o.Name == "mut" {
					// ref[V] against a slice: the argument is not a
					// borrow (a Go callback over []int values passed
					// to maps.DeleteFunc); V is not its element type,
					// and the argument check reports the mismatch the
					// translator repairs (0058)
					return nil
				}
				if u := Under(at); u.Kind == Slice || u.Kind == Array {
					return u.Elem
				}
				return nil
			}()
			if (o.Name == "view" || o.Name == "mutview") && (at.Kind == Ref || at.Kind == MutRef) {
				if u := Under(at.Elem); u.Kind == Slice || u.Kind == Array {
					elem = u.Elem
				}
			}
			if elem != nil && len(args) > 0 {
				return c.unify(args[0], elem, tps, bind)
			}
		case *TypeName:
			if o.Generic != nil && at.Kind == Named && at.Name.Origin == o {
				for i := 0; i < len(args) && i < len(at.Name.TArgs); i++ {
					if !c.unify(args[i], at.Name.TArgs[i], tps, bind) {
						return false
					}
				}
			} else if o.Generic != nil && o.Spec != nil && isFuncTypeExpr(o.Spec.Type) && (at.Kind == Fn || at.Kind == OwnFn) {
				// a generic defined function type (type Op[T any]
				// *func() (T, error)) given a function value: unify
				// its declaration with the value's type, then the type
				// arguments with what that binds (0072 decision 7e)
				inner := map[string]bool{}
				for _, p := range o.Generic.Params {
					inner[p.Name] = true
				}
				ib := map[string]*Type{}
				decl := o.Spec.Type
				if st, ok := decl.(*ast.StarExpr); ok {
					decl = st.X // *func(...) or a named function's func(...)
				}
				if c.unify(decl, at, inner, ib) {
					for i := 0; i < len(args) && i < len(o.Generic.Params); i++ {
						if b := ib[o.Generic.Params[i].Name]; b != nil {
							if !c.unify(args[i], b, tps, bind) {
								return false
							}
						}
					}
				}
			}
		}
	}
	return true
}

// ---- definition checks ----

// archetype makes the type standing for any type argument of p with
// underlying type under (nil: an opaque struct).
func (c *checker) archetype(p *TParam, under *Type) *Type {
	return c.archetypeB(p, p.Bound, under)
}

func (c *checker) archetypeB(p *TParam, b *Constraint, under *Type) *Type {
	tn := &TypeName{Name: p.Name, Pos: p.Pos, Methods: map[string]*Func{}, ID: c.id(), Pkg: c.pkgObj,
		resolved: true, Archetype: true, Bound: b}
	opaque := under == nil
	if opaque {
		under = &Type{Kind: Struct}
	}
	tn.Underlying = under
	t := tn.Type()
	c.archetypeMethods(tn, b, opaque)
	return t
}

// archetypeMethods gives archetype tn the methods of its constraint b
// (and a destructor when opaque and not copyable).
func (c *checker) archetypeMethods(tn *TypeName, b *Constraint, opaque bool) {
	t := tn.Type()
	p := tn
	add := func(name string, kind RecvKind, sig *Type) {
		f := &Func{Name: name, RecvKind: kind, RecvBase: tn, Pos: p.Pos, ID: c.id(), Pkg: c.pkgObj, Archetype: true}
		rt := NewRef(t)
		if kind == RecvMut {
			rt = NewMutRef(t)
		}
		f.Recv = &Var{Name: "_", Type: rt, Pos: p.Pos, ID: c.id(), Param: true, Owner: f}
		if sig != nil {
			for _, pt := range sig.Params {
				f.Params = append(f.Params, &Var{Name: "_", Type: pt, Pos: p.Pos, ID: c.id(), Param: true, Owner: f})
			}
			switch {
			case sig.Elem.Kind == Tuple:
				f.Results = append(f.Results, sig.Elem.Elems...)
			default:
				f.Results = []*Type{sig.Elem}
			}
			f.Variadic = sig.Variadic
		}
		tn.Methods[name] = f
	}
	for _, m := range b.Methods {
		kind := RecvRef
		if m.Mut {
			kind = RecvMut
		}
		add(m.Name, kind, m.Sig)
	}
	if opaque && !b.Copyable {
		add("Drop", RecvMut, nil) // may have a destructor; no zero value
	}
}

// archetypeSets returns the type argument lists a definition is checked
// with: for a type set, one representative per class of underlying type
// (boolean, signed, unsigned, float, string, other); comparable stands for
// booleans and strings. The lists are combined diagonally.
func (c *checker) archetypeSets(ps []*TParam) [][]*Type {
	var per [][]*Type
	n := 1
	for _, p := range ps {
		var reps []*Type
		switch {
		case p.Dep:
			reps = []*Type{nil} // filled per set below
		case p.Bound.HasTerms:
			seen := map[string]bool{}
			for _, tm := range p.Bound.Terms {
				u := Under(tm.Type)
				cl := typeClass(u)
				if seen[cl] {
					continue
				}
				seen[cl] = true
				if tm.Tilde || tm.Type.Kind != Named {
					reps = append(reps, c.archetype(p, u))
				} else {
					reps = append(reps, tm.Type) // an exact named type
				}
			}
		case p.Bound.Comparable:
			reps = []*Type{c.archetype(p, TBool), c.archetype(p, TString)}
		default:
			reps = []*Type{c.archetype(p, nil)}
		}
		if len(reps) == 0 {
			reps = []*Type{c.archetype(p, nil)} // empty type set: nothing to instantiate
		}
		per = append(per, reps)
		if len(reps) > n {
			n = len(reps)
		}
	}
	var out [][]*Type
	for i := 0; i < n; i++ {
		var set []*Type
		for _, reps := range per {
			j := i
			if j >= len(reps) {
				j = len(reps) - 1
			}
			set = append(set, reps[j])
		}
		out = append(out, set)
	}
	for k, set := range out {
		if !c.fillDepArchetypes(ps, set, k > 0) {
			return nil
		}
	}
	return out
}

// fillDepArchetypes creates the archetypes of the parameters whose
// constraints refer to type parameters (0026 decision 5): placeholders
// first, so constraints may refer to any parameter (T Lesser[T]); then
// each constraint is resolved with set bound, and the archetype gets its
// methods and, for a single ~X term, the underlying type X (S ~[]E: S's
// underlying type is []E for the archetype of E).
func (c *checker) fillDepArchetypes(ps []*TParam, set []*Type, quiet bool) bool {
	holders := map[int]*TypeName{}
	for i, p := range ps {
		if !p.Dep {
			continue
		}
		tn := &TypeName{Name: p.Name, Pos: p.Pos, Methods: map[string]*Func{}, ID: c.id(), Pkg: c.pkgObj,
			resolved: true, Archetype: true, Underlying: &Type{Kind: Struct}}
		holders[i] = tn
		set[i] = tn.Type()
	}
	for i, p := range ps {
		tn := holders[i]
		if tn == nil {
			continue
		}
		b := c.depBound(p, set, quiet)
		if b == nil {
			return false
		}
		tn.Bound = b
		opaque := true
		if b.HasTerms && len(b.Terms) == 1 {
			if tm := b.Terms[0]; tm.Tilde || tm.Type.Kind != Named {
				tn.Underlying, opaque = Under(tm.Type), false
			}
		}
		c.archetypeMethods(tn, b, opaque)
	}
	return true
}

func typeClass(u *Type) string {
	switch {
	case IsBoolean(u):
		return "bool"
	case IsUnsigned(u):
		return "uint"
	case IsInteger(u):
		return "int"
	case IsFloat(u):
		return "float"
	case IsComplex(u):
		return "complex"
	case IsString(u):
		return "string"
	}
	return u.String()
}

// resolveAllBounds resolves the constraints of the package's generic
// declarations (before any instantiation).
func (c *checker) resolveAllBounds() {
	for _, g := range c.genericFuncs {
		if !c.resolveBounds(g.Generic.Params) {
			g.Generic.bad = true
		}
	}
	for _, tn := range c.genericTypes {
		if !c.resolveBounds(tn.Generic.Params) {
			tn.Generic.bad = true
		}
	}
}

// archetypeChecks instantiates every generic declaration of the package
// with archetypes.
func (c *checker) archetypeChecks() {
	for _, g := range c.genericFuncs {
		if g.Generic.bad {
			continue
		}
		sets := c.archetypeSets(g.Generic.Params)
		if sets == nil {
			g.Generic.bad = true
		}
		for _, set := range sets {
			c.instantiateFunc(g, set, token.NoPos)
		}
	}
	for _, tn := range c.genericTypes {
		if tn.Generic.bad {
			continue
		}
		sets := c.archetypeSets(tn.Generic.Params)
		if sets == nil {
			tn.Generic.bad = true
		}
		for _, set := range sets {
			c.instantiateType(tn, set, token.NoPos)
		}
	}
}

// drainPending checks the bodies of queued instances, archetype
// instances first (so errors in a generic declaration are reported once,
// without an instantiation note). Errors in other instances get a note
// naming the instance and where it was requested.
func (c *checker) drainPending() {
	for len(c.pending) > 0 {
		i := 0
		for j, f := range c.pending {
			if f.Archetype {
				i = j
				break
			}
		}
		f := c.pending[i]
		c.pending = append(c.pending[:i:i], c.pending[i+1:]...)
		src := f.Source
		if !f.Archetype && c.defErr[src] {
			continue // the generic declaration has errors (already reported)
		}
		n := len(c.diags.Items)
		c.instDepth++
		c.inPackage(f.Pkg, func() { c.funcBody(f) })
		c.instDepth--
		if f.Archetype && len(c.diags.Items) > n {
			c.defErr[src] = true
		}
		if !f.Archetype && f.InstPos.IsValid() {
			for k := n; k < len(c.diags.Items); k++ {
				d := &c.diags.Items[k]
				d.Notes = append(d.Notes, diag.Note{Pos: c.fset.Position(f.InstPos), Msg: "in " + f.FullName() + " (instantiated here)"})
			}
		}
	}
}

// ---- syntax cloning ----

var (
	objPtr   = reflect.TypeOf((*ast.Object)(nil))
	scopePtr = reflect.TypeOf((*ast.Scope)(nil))
	cmtPtr   = reflect.TypeOf((*ast.CommentGroup)(nil))
)

// cloneAST deep-copies a syntax tree (positions are kept, so diagnostics
// in an instance point at the generic declaration).
func cloneAST[T ast.Node](n T) T {
	return cloneValue(reflect.ValueOf(n)).Interface().(T)
}

func cloneValue(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		switch v.Type() {
		case objPtr, scopePtr:
			return reflect.Zero(v.Type())
		case cmtPtr:
			return v
		}
		n := reflect.New(v.Elem().Type())
		n.Elem().Set(cloneValue(v.Elem()))
		return n
	case reflect.Struct:
		n := reflect.New(v.Type()).Elem()
		for i := 0; i < v.NumField(); i++ {
			if n.Field(i).CanSet() {
				n.Field(i).Set(cloneValue(v.Field(i)))
			}
		}
		return n
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		n := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			n.Index(i).Set(cloneValue(v.Index(i)))
		}
		return n
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		n := reflect.New(v.Type()).Elem()
		n.Set(cloneValue(v.Elem()))
		return n
	}
	return v
}

// Library iterators (docs/design/0034-iterators.md decisions 2 and 6): a
// standard-library function F may have unexported variants, written in
// the same package, that the checker picks by the element types:
//
//   - fCopy (lower-case first letter): used when the inferred type
//     arguments satisfy its constraints (copyable element types), so
//     slices.All(s) yields values for Copy elements and borrows (ref[T])
//     otherwise, like 0030 decision 6's Copy-dependent built-ins;
//   - fRef: used when the first argument is an iterator yielding a
//     reference (slices.Collect(maps.Keys(&m)) with string keys clones
//     each key).
func (c *checker) libVariant(g *Func, suffix string) *Func {
	gf := g.Generic
	if gf == nil || gf.Pkg == nil || !gf.Pkg.Std || g.Name == "" {
		return nil
	}
	name := strings.ToLower(g.Name[:1]) + g.Name[1:] + suffix
	v, _ := gf.Pkg.Scope.Lookup(name).(*Func)
	if v == nil || v.Generic == nil || len(v.Generic.Params) != len(gf.Params) {
		return nil
	}
	return v
}

func (c *checker) copyVariant(g *Func, targs []*Type) *Func {
	v := c.libVariant(g, "Copy")
	if v == nil {
		return nil
	}
	save := c.diags
	c.diags = diag.NewList(save.Fset)
	ok := c.checkTypeArgs(targs, v.Generic.Params, v.Name, token.NoPos)
	c.diags = save
	if !ok {
		return nil
	}
	return v
}

func (c *checker) refVariant(e *ast.CallExpr, g *Func, explicit []ast.Expr) *Func {
	if len(explicit) > 0 || len(e.Args) == 0 {
		return nil
	}
	v := c.libVariant(g, "Ref")
	if v == nil {
		return nil
	}
	i := iterParam(g)
	if i >= len(e.Args) {
		return nil
	}
	save := c.diags
	c.diags = diag.NewList(save.Fset)
	t := c.exprProbe(e.Args[i])
	c.diags = save
	if t == nil {
		return nil
	}
	y := iterYield(t)
	if y == nil || len(y.Params) == 0 {
		return nil
	}
	for _, p := range y.Params {
		if p.Kind == Ref {
			return v
		}
	}
	return nil
}

// iterParam returns the index of g's first parameter declared as an
// iterator (iter.Seq or iter.Seq2: the seq of maps.Insert(m, seq), 0071
// decision 3), or 0.
func iterParam(g *Func) int {
	if g.Decl == nil {
		return 0
	}
	i := 0
	for _, f := range g.Decl.Type.Params.List {
		t := f.Type
		switch x := t.(type) {
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		}
		if sel, ok := t.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "iter" && (sel.Sel.Name == "Seq" || sel.Sel.Name == "Seq2") {
				return i
			}
		}
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		i += n
	}
	return 0
}

// lookupForUnify resolves a name in the scope of the declaration being
// unified (c.uscope) or the current scope.
func (c *checker) lookupForUnify(name string) Object {
	if c.uscope != nil {
		return c.uscope.Lookup(name)
	}
	return c.scope.Lookup(name)
}

// isFuncTypeExpr reports whether e is func(...) or *func(...).
func isFuncTypeExpr(e ast.Expr) bool {
	if st, ok := e.(*ast.StarExpr); ok {
		e = st.X
	}
	_, ok := e.(*ast.FuncType)
	return ok
}

func isFuncLitExpr(e ast.Expr) bool {
	_, ok := unparen(e).(*ast.FuncLit)
	return ok
}
