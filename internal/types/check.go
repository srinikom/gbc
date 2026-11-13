package types

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"strconv"

	"gbc/internal/diag"
)

type checker struct {
	fset        *token.FileSet
	diags       *diag.List
	info        *Info
	pkg         *Scope
	scope       *Scope
	fn          *Func
	loopDepth   int
	switchDepth int
	nextID      int
	iotaStack   []int64
	litCount    map[*Func]int
	inReturn    bool
	blankFirst  bool // the first destination of the assignment being checked is _
}

// Check type-checks a package (all files must belong to package main).
func Check(fset *token.FileSet, files []*ast.File, diags *diag.List) *Info {
	c := &checker{
		fset:  fset,
		diags: diags,
		info: &Info{
			Types:      map[ast.Expr]TV{},
			Defs:       map[*ast.Ident]Object{},
			Uses:       map[*ast.Ident]Object{},
			Calls:      map[*ast.CallExpr]*CallInfo{},
			Fields:     map[*ast.SelectorExpr]int{},
			Implicit:   map[ast.Node]*Var{},
			Asserts:    map[*ast.TypeAssertExpr]*AssertInfo{},
			Switches:   map[*ast.TypeSwitchStmt]*TypeSwitchInfo{},
			MethodVals: map[*ast.SelectorExpr]*MethodVal{},
			MapIndex:   map[*ast.IndexExpr]*MapIndex{},
			Lits:       map[*ast.FuncLit]*Func{},
			FuncVals:   map[*ast.Ident]*Func{},
		},
		pkg: NewScope(universe),
	}
	c.scope = c.pkg
	c.checkPackage(files)
	return c.info
}

func (c *checker) errorf(pos token.Pos, cat, format string, args ...any) *diag.Diagnostic {
	return c.diags.Errorf(pos, cat, format, args...)
}

func (c *checker) unsupported(pos token.Pos, what string) {
	c.errorf(pos, diag.Unsupported, "%s is not supported by GBC (see docs/design/0001-ownership-model.md)", what)
}

func (c *checker) id() int { c.nextID++; return c.nextID }

func (c *checker) checkPackage(files []*ast.File) {
	var typeSpecs []*ast.TypeSpec
	var funcs []*ast.FuncDecl
	var consts []*ast.GenDecl
	for _, f := range files {
		if f.Name.Name != "main" {
			c.errorf(f.Name.Pos(), diag.Unsupported, "only package main is supported (got package %s)", f.Name.Name)
		}
		fileScope := map[string]bool{}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			switch path {
			case "fmt":
				name := "fmt"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				if name == "_" || name == "." {
					c.unsupported(imp.Pos(), "blank or dot import")
					continue
				}
				fileScope[name] = true
				c.pkg.Insert(name, &PkgName{Name: name, Path: "fmt"})
			case "errors":
				name := "errors"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				if name == "_" || name == "." {
					c.unsupported(imp.Pos(), "blank or dot import")
					continue
				}
				c.pkg.Insert(name, &PkgName{Name: name, Path: "errors"})
			case "unsafe":
				c.errorf(imp.Pos(), diag.Unsupported, "package unsafe is not supported: GBC has no unchecked pointer operations in safe code")
			case "C":
				c.errorf(imp.Pos(), diag.Unsupported, "cgo is not supported")
			case "reflect", "runtime":
				c.errorf(imp.Pos(), diag.Unsupported, "package %s depends on the Go runtime/GC and is not supported", path)
			default:
				c.errorf(imp.Pos(), diag.Unsupported, "import %q is not supported; only \"fmt\" and \"errors\" are available", path)
			}
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				funcs = append(funcs, d)
			case *ast.GenDecl:
				switch d.Tok {
				case token.TYPE:
					for _, s := range d.Specs {
						typeSpecs = append(typeSpecs, s.(*ast.TypeSpec))
					}
				case token.CONST:
					consts = append(consts, d)
				case token.VAR:
					c.errorf(d.Pos(), diag.Unsupported, "package-level variables are not supported: global ownership has no deterministic cleanup point; declare them in main and pass borrows")
				}
			default:
				c.errorf(d.Pos(), diag.Syntax, "unexpected declaration")
			}
		}
	}

	// 1. Declare type names.
	for _, ts := range typeSpecs {
		if ts.TypeParams != nil && len(ts.TypeParams.List) > 0 {
			c.unsupported(ts.Pos(), "generic type declaration")
			continue
		}
		if ts.Assign.IsValid() {
			c.unsupported(ts.Pos(), "type alias")
			continue
		}
		tn := &TypeName{Name: ts.Name.Name, Pos: ts.Name.Pos(), Spec: ts, Methods: map[string]*Func{}, ID: c.id()}
		if ts.Name.Name == "_" {
			continue
		}
		if prev := c.pkg.Insert(tn.Name, tn); prev != nil {
			c.errorf(ts.Name.Pos(), diag.Type, "%s redeclared in this block", tn.Name)
			continue
		}
		c.info.Defs[ts.Name] = tn
		c.info.TypeNames = append(c.info.TypeNames, tn)
	}
	// 2. Constants (may be used in array lengths).
	for _, d := range consts {
		c.constDecl(d)
	}
	// 3. Resolve underlying types.
	for _, tn := range c.info.TypeNames {
		c.resolveNamed(tn)
	}
	// 4. Function signatures and methods.
	var bodies []*Func
	for _, fd := range funcs {
		if f := c.funcDecl(fd); f != nil {
			bodies = append(bodies, f)
		}
	}
	// 5. Recursive-type and Drop validation.
	for _, tn := range c.info.TypeNames {
		c.checkCycle(tn, nil)
	}
	for _, tn := range c.info.TypeNames {
		if tn.cyclic {
			// Recursive predicates (IsCopy, NeedsDrop, ...) must never see
			// a type that contains itself by value.
			tn.Underlying = TInvalid
		}
	}
	for _, tn := range c.info.TypeNames {
		if d, ok := tn.Methods["Drop"]; ok {
			if tn.Underlying.Kind != Struct {
				c.errorf(d.Pos, diag.Unsupported, "Drop methods are only supported on struct types")
			}
			if d.RecvKind != RecvMut || len(d.Params) != 0 || len(d.Results) != 0 {
				c.errorf(d.Pos, diag.Type, "Drop method must have the signature func (x mut[%s]) Drop()", tn.Name)
			}
		}
	}
	for _, tn := range c.info.TypeNames {
		if IsIface(tn.Underlying) && len(tn.Methods) > 0 {
			for _, m := range tn.Methods {
				c.errorf(m.Pos, diag.Type, "invalid receiver type %s (methods cannot be declared on interface types)", tn.Name)
			}
		}
	}
	if f, ok := c.pkg.objs[ErrorsNewName].(*Func); ok {
		c.info.ErrorsNew = f
	}
	if o, ok := c.pkg.objs["main"].(*Func); !ok {
		c.errorf(token.NoPos, diag.Type, "function main is undeclared in the main package")
	} else {
		c.info.Main = o
		if len(o.Params) != 0 || len(o.Results) != 0 {
			c.errorf(o.Pos, diag.Type, "func main must have no arguments and no return values")
		}
	}
	// 6. Bodies.
	for _, f := range bodies {
		c.funcBody(f)
	}
}

func (c *checker) constDecl(d *ast.GenDecl) {
	var last *ast.ValueSpec
	for iota, s := range d.Specs {
		vs := s.(*ast.ValueSpec)
		values, typ := vs.Values, vs.Type
		if len(values) == 0 && last != nil {
			values, typ = last.Values, last.Type
		} else {
			last = vs
		}
		_ = iota
		var t *Type
		if typ != nil {
			t = c.typ(typ)
		}
		for i, name := range vs.Names {
			if i >= len(values) {
				c.errorf(name.Pos(), diag.Type, "missing init expr for const declaration")
				break
			}
			tv := c.withIota(int64(iota), func() TV { return c.expr(values[i], t) })
			if tv.Mode != Constant {
				c.errorf(values[i].Pos(), diag.Type, "%s is not constant", exprStr(values[i]))
				continue
			}
			if t != nil {
				tv = c.convert(values[i], tv, t)
			}
			k := &Const{Name: name.Name, Type: tv.Type, Val: tv.Val, Pos: name.Pos()}
			if name.Name == "_" {
				continue
			}
			if prev := c.scope.Insert(name.Name, k); prev != nil {
				c.errorf(name.Pos(), diag.Type, "%s redeclared in this block", name.Name)
			}
			c.info.Defs[name] = k
		}
	}
}

func (c *checker) withIota(v int64, f func() TV) TV {
	c.iotaStack = append(c.iotaStack, v)
	defer func() { c.iotaStack = c.iotaStack[:len(c.iotaStack)-1] }()
	return f()
}

func (c *checker) resolveNamed(tn *TypeName) {
	if tn.resolved {
		return
	}
	tn.resolved = true
	tn.Underlying = TInvalid
	u := c.typ(tn.Spec.Type)
	if u.Kind == Named {
		c.resolveNamed(u.Name)
		u = Under(u)
	}
	tn.Underlying = u
	if IsRef(u) {
		c.noRefInside(u, tn.Spec.Type.Pos(), "a type definition")
	}
}

// noRefInside rejects reference types nested inside aggregates.
func (c *checker) noRefInside(t *Type, pos token.Pos, where string) {
	if containsRef(t) {
		c.errorf(pos, diag.Unsupported, "reference types (ref/mut/view/mutview/func) cannot be stored in %s; references may only be locals, parameters or single results", where)
	}
}

func containsRef(t *Type) bool {
	switch t.Kind {
	case Ref, MutRef, View, MutView, Fn:
		return true
	case Array, Slice, Box:
		return containsRef(t.Elem)
	case Map:
		return containsRef(t.Key) || containsRef(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if containsRef(f.Type) {
				return true
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if containsRef(e) {
				return true
			}
		}
	}
	return false
}

// checkCycle rejects types that contain themselves by value.
func (c *checker) checkCycle(tn *TypeName, path []*TypeName) {
	for _, p := range path {
		if p == tn {
			if !tn.cyclic {
				c.errorf(tn.Pos, diag.Type, "invalid recursive type %s (use *%s for an owning indirection)", tn.Name, tn.Name)
			}
			for _, q := range path {
				q.cyclic = true
			}
			return
		}
	}
	if tn.cyclic && len(path) > 0 {
		return
	}
	path = append(path, tn)
	var walk func(t *Type)
	walk = func(t *Type) {
		switch t.Kind {
		case Named:
			if len(path) < 64 {
				c.checkCycle(t.Name, path)
			}
		case Array:
			walk(t.Elem)
		case Struct:
			for _, f := range t.Fields {
				walk(f.Type)
			}
		}
	}
	walk(tn.Underlying)
}

// typ resolves a type expression.
func (c *checker) typ(e ast.Expr) *Type {
	switch e := e.(type) {
	case *ast.Ident:
		o := c.scope.Lookup(e.Name)
		if o == nil {
			c.errorf(e.Pos(), diag.Type, "undefined type: %s", e.Name)
			return TInvalid
		}
		tn, ok := o.(*TypeName)
		if !ok {
			c.errorf(e.Pos(), diag.Type, "%s is not a type", e.Name)
			return TInvalid
		}
		c.info.Uses[e] = tn
		return tn.Type()
	case *ast.ParenExpr:
		return c.typ(e.X)
	case *ast.StarExpr:
		elem := c.typ(e.X)
		if elem.Kind == Fn {
			return NewFunc(elem.Params, elem.Elem, true)
		}
		if IsIface(elem) {
			c.errorf(e.Pos(), diag.Unsupported, "pointer to interface type %s is not supported: an interface value already owns its dynamic value", elem)
			return TInvalid
		}
		if IsRef(elem) {
			c.noRefInside(elem, e.Pos(), "a box")
		}
		return NewBox(elem)
	case *ast.ArrayType:
		elem := c.typ(e.Elt)
		c.noRefInside(elem, e.Elt.Pos(), "a slice or array")
		if e.Len == nil {
			return NewSlice(elem)
		}
		if _, ok := e.Len.(*ast.Ellipsis); ok {
			c.errorf(e.Pos(), diag.Type, "invalid use of [...] array outside a composite literal")
			return TInvalid
		}
		tv := c.expr(e.Len, nil)
		if tv.Mode != Constant || tv.Val.Kind() != constant.Int {
			c.errorf(e.Len.Pos(), diag.Type, "array length must be a constant integer")
			return TInvalid
		}
		n, ok := constant.Int64Val(tv.Val)
		if !ok || n < 0 || n > 1<<24 {
			c.errorf(e.Len.Pos(), diag.Type, "invalid array length %s", tv.Val)
			return TInvalid
		}
		return NewArray(elem, n)
	case *ast.IndexExpr:
		if id, ok := e.X.(*ast.Ident); ok {
			if b, ok := c.scope.Lookup(id.Name).(*Builtin); ok && isRefCtor(b.Name) {
				elem := c.typ(e.Index)
				if IsRef(elem) {
					c.errorf(e.Index.Pos(), diag.Unsupported, "references to references are not supported")
					return TInvalid
				}
				switch b.Name {
				case "ref":
					return NewRef(elem)
				case "mut":
					return NewMutRef(elem)
				case "view":
					return NewView(elem)
				}
				return NewMutView(elem)
			}
		}
		c.unsupported(e.Pos(), "generic type instantiation")
		return TInvalid
	case *ast.StructType:
		st := &Type{Kind: Struct}
		seen := map[string]bool{}
		for _, f := range e.Fields.List {
			ft := c.typ(f.Type)
			c.noRefInside(ft, f.Type.Pos(), "a struct field")
			if len(f.Names) == 0 {
				c.unsupported(f.Pos(), "embedded field")
				continue
			}
			if f.Tag != nil {
				c.unsupported(f.Tag.Pos(), "struct tag")
			}
			for _, n := range f.Names {
				if seen[n.Name] && n.Name != "_" {
					c.errorf(n.Pos(), diag.Type, "duplicate field %s", n.Name)
				}
				seen[n.Name] = true
				st.Fields = append(st.Fields, &Field{Name: n.Name, Type: ft, Pos: n.Pos(), Index: len(st.Fields)})
			}
		}
		return st
	case *ast.MapType:
		k := c.typ(e.Key)
		v := c.typ(e.Value)
		if k.Kind == Invalid || v.Kind == Invalid {
			return TInvalid
		}
		c.noRefInside(k, e.Key.Pos(), "a map")
		c.noRefInside(v, e.Value.Pos(), "a map")
		if !containsRef(k) && !Hashable(k) {
			c.errorf(e.Key.Pos(), diag.Type, "invalid map key type %s (keys must be booleans, numbers, strings, or arrays/structs of them)", k)
			return TInvalid
		}
		return NewMap(k, v)
	case *ast.ChanType:
		c.unsupported(e.Pos(), "channel type (concurrency is disabled until transfer rules are designed)")
	case *ast.FuncType:
		return c.funcType(e)
	case *ast.InterfaceType:
		return c.interfaceType(e)
	case *ast.SelectorExpr:
		c.unsupported(e.Pos(), "qualified type "+exprStr(e))
	case *ast.Ellipsis:
		c.unsupported(e.Pos(), "variadic parameter")
	case *ast.IndexListExpr:
		c.unsupported(e.Pos(), "generic type instantiation")
	default:
		c.errorf(e.Pos(), diag.Type, "%s is not a type", exprStr(e))
	}
	return TInvalid
}

func (c *checker) funcDecl(fd *ast.FuncDecl) *Func {
	f := &Func{Name: fd.Name.Name, Decl: fd, Pos: fd.Name.Pos(), ID: c.id()}
	if fd.Type.TypeParams != nil && len(fd.Type.TypeParams.List) > 0 {
		c.unsupported(fd.Pos(), "generic function")
		return nil
	}
	if fd.Body == nil {
		c.errorf(fd.Pos(), diag.Unsupported, "function declarations without a body (external/assembly functions) are not supported")
		return nil
	}
	if fd.Recv != nil {
		if len(fd.Recv.List) != 1 {
			c.errorf(fd.Recv.Pos(), diag.Type, "method has multiple receivers")
			return nil
		}
		r := fd.Recv.List[0]
		rt := c.typ(r.Type)
		base := rt
		switch rt.Kind {
		case Ref:
			f.RecvKind, base = RecvRef, rt.Elem
		case MutRef:
			f.RecvKind, base = RecvMut, rt.Elem
		case Box:
			c.errorf(r.Type.Pos(), diag.Type, "pointer receiver *%s would take ownership of a box; use mut[%s] for a mutating method or ref[%s] for a read-only one", rt.Elem, rt.Elem, rt.Elem)
			return nil
		default:
			f.RecvKind = RecvValue
		}
		if base.Kind != Named || base.Name.Methods == nil {
			if base.Kind != Invalid {
				c.errorf(r.Type.Pos(), diag.Type, "invalid receiver type %s (must be a type declared in this package)", rt)
			}
			return nil
		}
		f.RecvBase = base.Name
		name := "_"
		pos := r.Type.Pos()
		if len(r.Names) == 1 {
			name, pos = r.Names[0].Name, r.Names[0].Pos()
		}
		f.Recv = &Var{Name: name, Type: rt, Pos: pos, ID: c.id(), Param: true, Owner: f}
		if len(r.Names) == 1 {
			c.info.Defs[r.Names[0]] = f.Recv
		}
		if _, dup := base.Name.Methods[f.Name]; dup {
			c.errorf(fd.Name.Pos(), diag.Type, "method %s.%s already declared", base.Name.Name, f.Name)
			return nil
		}
		if st := StructOf(base); st != nil && st.FieldIndex(f.Name) >= 0 {
			c.errorf(fd.Name.Pos(), diag.Type, "field and method with the same name %s", f.Name)
		}
		base.Name.Methods[f.Name] = f
	} else {
		if f.Name == "init" {
			c.unsupported(fd.Pos(), "init function")
			return nil
		}
		if f.Name != "_" {
			if prev := c.pkg.Insert(f.Name, f); prev != nil {
				c.errorf(fd.Name.Pos(), diag.Type, "%s redeclared in this block", f.Name)
				return nil
			}
		}
	}
	c.info.Defs[fd.Name] = f
	for _, p := range fd.Type.Params.List {
		if _, ok := p.Type.(*ast.Ellipsis); ok {
			c.unsupported(p.Pos(), "variadic parameter")
			continue
		}
		pt := c.typ(p.Type)
		if len(p.Names) == 0 {
			f.Params = append(f.Params, &Var{Name: "_", Type: pt, Pos: p.Pos(), ID: c.id(), Param: true, Owner: f})
		}
		for _, n := range p.Names {
			v := &Var{Name: n.Name, Type: pt, Pos: n.Pos(), ID: c.id(), Param: true, Owner: f}
			f.Params = append(f.Params, v)
			c.info.Defs[n] = v
		}
	}
	if fd.Type.Results != nil {
		for _, r := range fd.Type.Results.List {
			if len(r.Names) > 0 {
				c.unsupported(r.Pos(), "named result")
			}
			rt := c.typ(r.Type)
			n := len(r.Names)
			if n == 0 {
				n = 1
			}
			for i := 0; i < n; i++ {
				f.Results = append(f.Results, rt)
			}
		}
		if len(f.Results) > 1 {
			for _, r := range f.Results {
				if IsRef(r) {
					c.errorf(fd.Type.Results.Pos(), diag.Unsupported, "reference results are only supported for single-result functions")
					break
				}
			}
		}
	}
	c.info.Funcs = append(c.info.Funcs, f)
	return f
}

func (c *checker) funcBody(f *Func) {
	c.fn = f
	c.scope = NewScope(c.pkg)
	if f.Recv != nil && f.Recv.Name != "_" {
		c.scope.Insert(f.Recv.Name, f.Recv)
	}
	for _, p := range f.Params {
		if p.Name != "_" {
			if prev := c.scope.Insert(p.Name, p); prev != nil {
				c.errorf(p.Pos, diag.Type, "duplicate argument %s", p.Name)
			}
		}
	}
	c.loopDepth = 0
	c.blockStmts(f.Body().List)
	if len(f.Results) > 0 && !c.isTerminatingList(f.Body().List) {
		c.errorf(f.Body().Rbrace, diag.Type, "missing return")
	}
	c.scope = c.pkg
	c.fn = nil
}

func exprStr(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return exprStr(e.X) + "." + e.Sel.Name
	case *ast.StarExpr:
		return "*" + exprStr(e.X)
	case *ast.ParenExpr:
		return "(" + exprStr(e.X) + ")"
	case *ast.IndexExpr:
		return exprStr(e.X) + "[" + exprStr(e.Index) + "]"
	case *ast.SliceExpr:
		s := exprStr(e.X) + "["
		if e.Low != nil {
			s += exprStr(e.Low)
		}
		s += ":"
		if e.High != nil {
			s += exprStr(e.High)
		}
		return s + "]"
	case *ast.BasicLit:
		return e.Value
	case *ast.CallExpr:
		return exprStr(e.Fun) + "(...)"
	case *ast.FuncLit:
		return "func literal"
	case *ast.UnaryExpr:
		return e.Op.String() + exprStr(e.X)
	case *ast.BinaryExpr:
		return exprStr(e.X) + " " + e.Op.String() + " " + exprStr(e.Y)
	case *ast.CompositeLit:
		if e.Type != nil {
			return exprStr(e.Type) + "{...}"
		}
		return "{...}"
	case *ast.ArrayType:
		if e.Len == nil {
			return "[]" + exprStr(e.Elt)
		}
		return "[" + exprStr(e.Len) + "]" + exprStr(e.Elt)
	}
	return "expression"
}

// ExprString renders an expression for diagnostics.
func ExprString(e ast.Expr) string { return exprStr(e) }

// isRefCtor reports whether name is a builtin reference type constructor.
func isRefCtor(name string) bool {
	return name == "ref" || name == "mut" || name == "view" || name == "mutview"
}

// funcType resolves a function type to a borrowing func type.
func (c *checker) funcType(e *ast.FuncType) *Type {
	if e.TypeParams != nil && len(e.TypeParams.List) > 0 {
		c.unsupported(e.Pos(), "generic function type")
		return TInvalid
	}
	var params, results []*Type
	for _, p := range e.Params.List {
		if _, ok := p.Type.(*ast.Ellipsis); ok {
			c.unsupported(p.Pos(), "variadic parameter")
			return TInvalid
		}
		t := c.typ(p.Type)
		for i := 0; i < max(1, len(p.Names)); i++ {
			params = append(params, t)
		}
	}
	if e.Results != nil {
		for _, r := range e.Results.List {
			t := c.typ(r.Type)
			if IsRef(t) {
				c.errorf(r.Type.Pos(), diag.Unsupported, "function values cannot return references (%s); planned with lifetime annotations", t)
				return TInvalid
			}
			for i := 0; i < max(1, len(r.Names)); i++ {
				results = append(results, t)
			}
		}
	}
	for _, t := range append(append([]*Type(nil), params...), results...) {
		if t.Kind == Invalid {
			return TInvalid
		}
	}
	return NewFunc(params, (&Func{Results: results}).Result(), false)
}

// funcLit checks a function literal: a borrowing closure, or an owning one
// for &func (docs/design/0004-closures.md).
func (c *checker) funcLit(e *ast.FuncLit, owned bool) TV {
	parent := c.fn
	if parent == nil {
		c.unsupported(e.Pos(), "function literal outside a function")
		return invalid
	}
	root := parent
	for root.Parent != nil {
		root = root.Parent
	}
	if c.litCount == nil {
		c.litCount = map[*Func]int{}
	}
	c.litCount[root]++
	lit := &Func{Name: fmt.Sprintf("%s.func%d", root.FullName(), c.litCount[root]), Lit: e, Parent: parent, Pos: e.Pos(), ID: c.id(), Owned: owned}
	if e.Type.TypeParams != nil && len(e.Type.TypeParams.List) > 0 {
		c.unsupported(e.Pos(), "generic function literal")
		return invalid
	}
	bad := false
	for _, p := range e.Type.Params.List {
		if _, ok := p.Type.(*ast.Ellipsis); ok {
			c.unsupported(p.Pos(), "variadic parameter")
			bad = true
			continue
		}
		pt := c.typ(p.Type)
		if len(p.Names) == 0 {
			lit.Params = append(lit.Params, &Var{Name: "_", Type: pt, Pos: p.Pos(), ID: c.id(), Param: true, Owner: lit})
		}
		for _, n := range p.Names {
			v := &Var{Name: n.Name, Type: pt, Pos: n.Pos(), ID: c.id(), Param: true, Owner: lit}
			lit.Params = append(lit.Params, v)
			c.info.Defs[n] = v
		}
	}
	if e.Type.Results != nil {
		for _, r := range e.Type.Results.List {
			if len(r.Names) > 0 {
				c.unsupported(r.Pos(), "named result")
				bad = true
			}
			rt := c.typ(r.Type)
			if IsRef(rt) {
				c.errorf(r.Type.Pos(), diag.Unsupported, "function literals cannot return references (%s); planned with lifetime annotations", rt)
				bad = true
			}
			for i := 0; i < max(1, len(r.Names)); i++ {
				lit.Results = append(lit.Results, rt)
			}
		}
	}
	// Check the body in its own function context.
	saveFn, saveScope, saveLoop, saveSwitch := c.fn, c.scope, c.loopDepth, c.switchDepth
	c.fn, c.scope, c.loopDepth, c.switchDepth = lit, NewScope(c.scope), 0, 0
	for _, p := range lit.Params {
		if p.Name != "_" {
			if prev := c.scope.Insert(p.Name, p); prev != nil {
				c.errorf(p.Pos, diag.Type, "duplicate argument %s", p.Name)
			}
		}
	}
	c.blockStmts(e.Body.List)
	if len(lit.Results) > 0 && !c.isTerminatingList(e.Body.List) {
		c.errorf(e.Body.Rbrace, diag.Type, "missing return")
	}
	c.fn, c.scope, c.loopDepth, c.switchDepth = saveFn, saveScope, saveLoop, saveSwitch
	// Captures: variables of enclosing functions used in the body
	// (including through nested literals), in order of first use.
	seen := map[*Var]bool{}
	ast.Inspect(e.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, ok := c.info.Uses[id].(*Var)
		if !ok || seen[v] || v.Owner == nil || !v.Owner.encloses(lit) {
			return true
		}
		seen[v] = true
		lit.Captures = append(lit.Captures, v)
		if owned && IsRef(v.Type) {
			c.errorf(id.Pos(), diag.Lifetime, "owning closure cannot capture %s (type %s): the closure may outlive the borrowed data", v.Name, v.Type)
			bad = true
		}
		return true
	})
	c.info.Lits[e] = lit
	if bad {
		return invalid
	}
	sig := lit.Sig()
	return TV{Mode: Value, Type: NewFunc(sig.Params, sig.Elem, owned)}
}
