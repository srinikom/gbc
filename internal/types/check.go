package types

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"strconv"
	"strings"

	"gbc/internal/diag"
)

type checker struct {
	fnPtrPending []fnPtrCheck // function-pointer globals set by initializer functions (pkg.go)
	// goValue holds the methods whose ref receiver carries the
	// /*gbc:value*/ marker (a Go value receiver the translator borrows).
	goValue map[*ast.FuncDecl]bool
	// promoted holds the selectors promote wrote for the path through
	// embedded fields: x.f for an unexported embedded f of another
	// package's type is allowed there (checked again by compound
	// assignments).
	promoted map[*ast.SelectorExpr]bool
	// range over functions (rangefunc.go): the slot of the statement
	// being checked and the label of a labeled range statement, the
	// defer context of the enclosing function's outermost
	// range-over-func loop, the function's top scope, synthetic type
	// identifiers of generated code, defer statements to check, and the
	// generated loop-body literals
	slot       *ast.Stmt
	rangeLabel string
	rfCount    int
	rfCtx      *rfDefers
	fnScope    *Scope
	synthTypes map[*ast.Ident]*Type
	rfMarks    map[*ast.BlockStmt]*rfMark
	rfBodies   map[*ast.FuncLit]bool

	// uscope, when set, resolves names in unify (the scope of the
	// generic declaration being unified, which may be another package)
	uscope *Scope

	// recursive closures (0032 decision 3): literals assigned to a var
	// declared without a value, and the assignments still to check for
	// a second assignment when the enclosing body is done
	selfLits map[*ast.FuncLit]*Var
	// arguments borrowed for a ...ref[I] parameter (0032 decision 5)
	borrowAny map[ast.Expr]bool
	// local type declarations per source name (0033 decision 1)
	localTypes map[string]int
	selfCheck  []selfAssign

	fset        *token.FileSet
	diags       *diag.List
	info        *Info
	pkg         *Scope
	scope       *Scope
	fn          *Func
	loopDepth   int
	switchDepth int
	ids         *int // shared by the packages of a program
	iotaStack   []int64
	// package-level constants not checked yet (pkgConsts, 0063
	// decision 1)
	pendingConsts map[string]*constSpec
	litCount      map[*Func]int
	deferLit      *ast.FuncLit // literal of the defer statement being checked
	inReturn      bool
	blankFirst    bool // the first destination of the assignment being checked is _

	// lifetimes (docs/design/0008-lifetimes.md)
	lifes         map[string]*Lifetime // lifetimes in scope
	implicitLifes bool                 // receiver type: undeclared lifetimes are introduced
	borrowStruct  *TypeName            // resolving the fields of this borrowing struct
	maybeField    ast.Expr             // the field type expression of a borrowing struct being resolved (maybe[T, a] is allowed only there)
	noNamedLifes  string               // non-empty: naming lifetimes is not allowed here (what)
	// nilableAt is the type expression of the receiver, parameter or
	// local variable being resolved: the only place a nil-able
	// reference ref[T, nil] may be written (0058 decision 1).
	nilableAt ast.Expr

	wgDecl bool // resolving the type of a local variable declaration (sync.WaitGroup allowed)

	// packages (docs/design/0013-packages.md)
	pkgObj   *Package
	pkgs     map[string]*Package // checked packages by path
	initSpec *globalSpec         // package-level var spec being checked
	missing  map[string]string   // unresolvable imports and why

	// labels (docs/design/0018-labels.md)
	fallOK     map[*ast.BranchStmt]bool // fallthrough statements checked by checkLabels
	loopDefers map[*ast.DeferStmt]bool  // defer statements in loops formed by goto

	// generics (docs/design/0023-generics.md)
	genericFuncs []*Func                // generic functions of the package
	genericTypes []*TypeName            // generic types of the package
	pending      []*Func                // instances whose bodies are not checked yet
	instDepth    int                    // nesting of instantiations
	inConstraint bool                   // resolving a constraint
	staticParam  string                 // the static parameter an argument is checked for (staticConv)
	inIfaceEmbed bool                   // resolving an interface's embedded element
	instName     string                 // name of the function instance being declared
	valueHint    *Type                  // the target type of the identifier/selector/index being checked (0029 inference)
	instMethod   bool                   // declaring a method of a type instance
	inTypeDecl   bool                   // unused (kept for state symmetry)
	typesDone    bool                   // step 5 (cycle and Drop validation) has run
	defErr       map[*ast.FuncDecl]bool // generic declarations with errors

	// f(g()) (docs/design/0024-go-compat-gaps.md)
	synth map[*ast.Ident]*Var // operands standing for the results of g()
	pre   map[ast.Expr]TV     // an argument already checked by expandArgs
}

// Check type-checks a single package main.
func Check(fset *token.FileSet, files []*ast.File, diags *diag.List) *Info {
	return CheckProgram(fset, []*PackageSrc{{Path: "main", Files: files, Main: true}}, diags)
}

func newInfo() *Info {
	return &Info{
		Types:        map[ast.Expr]TV{},
		Defs:         map[*ast.Ident]Object{},
		Uses:         map[*ast.Ident]Object{},
		Calls:        map[*ast.CallExpr]*CallInfo{},
		BorrowTemps:  map[*ast.UnaryExpr]*Type{},
		LitIndex:     map[*ast.CompositeLit][]int64{},
		ValueBorrows: map[*ast.UnaryExpr]bool{},
		MultiArgs:    map[*ast.CallExpr]*MultiArg{},
		Fields:       map[*ast.SelectorExpr]int{},
		Implicit:     map[ast.Node]*Var{},
		Asserts:      map[*ast.TypeAssertExpr]*AssertInfo{},
		Switches:     map[*ast.TypeSwitchStmt]*TypeSwitchInfo{},
		MethodVals:   map[*ast.SelectorExpr]*MethodVal{},
		MapIndex:     map[*ast.IndexExpr]*MapIndex{},
		Recvs:        map[*ast.UnaryExpr]*RecvInfo{},
		Lits:         map[*ast.FuncLit]*Func{},
		LoopDefers:   map[*ast.DeferStmt]bool{},
		FuncVals:     map[*ast.Ident]*Func{},
		SyncConvs:    map[ast.Expr]bool{},

		MaybeReslices: map[*ast.AssignStmt]bool{},
		Resizes:       map[*ast.SliceExpr]bool{},
		SpreadClones:  map[*ast.CallExpr]bool{},
	}
}

func (c *checker) errorf(pos token.Pos, cat, format string, args ...any) *diag.Diagnostic {
	return c.diags.Errorf(pos, cat, format, args...)
}

func (c *checker) unsupported(pos token.Pos, what string) {
	c.errorf(pos, diag.Unsupported, "%s is not supported by GBC (see docs/design/0001-ownership-model.md)", what)
}

func (c *checker) id() int { *c.ids++; return *c.ids }

func (c *checker) checkPackage(files []*ast.File) {
	var typeSpecs []*ast.TypeSpec
	var funcs []*ast.FuncDecl
	var consts, vars []*ast.GenDecl
	for _, f := range files {
		switch {
		case c.pkgObj.Main && f.Name.Name != "main":
			c.errorf(f.Name.Pos(), diag.Type, "the program's package must be package main (got package %s)", f.Name.Name)
		case !c.pkgObj.Main && f.Name.Name == "main":
			c.errorf(f.Name.Pos(), diag.Type, "import %q is a program (package main), not an importable package", c.pkgObj.Path)
		case f.Name.Name != c.pkgObj.Name:
			c.errorf(f.Name.Pos(), diag.Type, "found packages %s and %s in the same directory", c.pkgObj.Name, f.Name.Name)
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
			case "sync":
				name := "sync"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				if name == "_" || name == "." {
					c.unsupported(imp.Pos(), "blank or dot import")
					continue
				}
				c.pkg.Insert(name, &PkgName{Name: name, Path: "sync"})
			case "sync/atomic":
				name := "atomic"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				if name == "_" || name == "." {
					c.unsupported(imp.Pos(), "blank or dot import")
					continue
				}
				c.pkg.Insert(name, &PkgName{Name: name, Path: "sync/atomic"})
			case "iter":
				name := "iter"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				if name == "_" || name == "." {
					c.unsupported(imp.Pos(), "blank or dot import")
					continue
				}
				c.pkg.Insert(name, &PkgName{Name: name, Path: "iter"})
			case "unsafe":
				c.errorf(imp.Pos(), diag.Unsupported, "package unsafe is not supported: GBC has no unchecked pointer operations in safe code")
			case "C":
				c.errorf(imp.Pos(), diag.Unsupported, "cgo is not supported")
			default:
				c.importPackage(imp, path)
			}
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil && valueMarked(f, d.Recv) {
					if c.goValue == nil {
						c.goValue = map[*ast.FuncDecl]bool{}
					}
					c.goValue[d] = true
				}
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
					vars = append(vars, d)
				}
			default:
				c.errorf(d.Pos(), diag.Syntax, "unexpected declaration")
			}
		}
	}

	// 1. Declare type names.
	for _, ts := range typeSpecs {
		var lps []*Lifetime
		if hasTypeParams(ts.TypeParams) {
			c.genericTypeDecl(ts)
			continue
		}
		if ts.TypeParams != nil && len(ts.TypeParams.List) > 0 {
			var ok bool
			if lps, ok = c.lifetimeParams(ts.TypeParams, nil); !ok {
				continue
			}
		}
		if ts.Assign.IsValid() {
			if !c.pkgObj.Std || !c.stdAlias(ts) {
				c.unsupported(ts.Pos(), "type alias")
			}
			continue
		}
		tn := &TypeName{Name: ts.Name.Name, Pos: ts.Name.Pos(), Spec: ts, Methods: map[string]*Func{}, ID: c.id(), LifeParams: lps, Pkg: c.pkgObj}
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
	// 1b. Generic functions; methods of generic types.
	var plain []*ast.FuncDecl
	for _, fd := range funcs {
		if fd.Recv == nil && hasTypeParams(fd.Type.TypeParams) {
			c.genericFuncDecl(fd)
			continue
		}
		if tn, names := c.genericRecv(fd); tn != nil {
			if names != nil {
				if fd.Type.TypeParams != nil && len(fd.Type.TypeParams.List) > 0 {
					c.errorf(fd.Type.TypeParams.Pos(), diag.Type, "methods cannot have type parameters")
				} else {
					tn.Generic.Methods = append(tn.Generic.Methods, &genMethod{decl: fd, names: names})
				}
			}
			continue
		}
		plain = append(plain, fd)
	}
	funcs = plain
	// 2. Constants (may be used in array lengths), package-level variables.
	c.pkgConsts(consts)
	c.declareGlobals(vars)
	// 2b. Constraints of generic declarations.
	c.resolveAllBounds()
	// 3. Resolve underlying types.
	for _, tn := range c.info.TypeNames {
		c.resolveNamed(tn)
	}
	// 4. Function signatures and methods.
	var bodies []*Func
	for _, fd := range funcs {
		if f := c.funcDecl(fd); f != nil && !f.Extern {
			bodies = append(bodies, f)
		}
	}
	// 4b. Package-level variables: types and initializers.
	for _, gs := range c.pkgObj.specs {
		c.resolveSpec(gs)
	}
	// 5. Recursive-type and Drop validation.
	c.validateTypes(c.info.TypeNames)
	c.typesDone = true
	if f, ok := c.pkg.objs[ErrorsNewName].(*Func); ok {
		c.info.ErrorsNew = f
	}
	if f, ok := c.pkg.objs["__gbc_errorWrap"].(*Func); ok {
		c.info.ErrorWrap = f
	}
	if f, ok := c.pkg.objs["__gbc_errorCopy"].(*Func); ok {
		c.info.ErrorCopy = f
	}
	if f, ok := c.pkg.objs["__gbc_errorsIs"].(*Func); ok {
		c.info.ErrorsIs = f
	}
	if f, ok := c.pkg.objs["__gbc_errorsUnwrap"].(*Func); ok {
		c.info.ErrorsUnwrap = f
	}
	if f, ok := c.pkg.objs["__gbc_errorsAsWalk"].(*Func); ok {
		c.info.ErrorsAsWalk = f
	}
	if tn, ok := c.pkg.objs["__gbc_errorString"].(*TypeName); ok {
		c.info.ErrorString = tn
	}
	if tn, ok := c.pkg.objs["__gbc_syncMap"].(*TypeName); ok {
		c.info.SyncMap = tn
	}
	if tn, ok := c.pkg.objs["__gbc_wrapError"].(*TypeName); ok {
		c.info.WrapError = tn
	}
	if f, ok := c.pkg.objs["__gbc_fprint"].(*Func); ok {
		c.info.Fprint = f
	}
	for name := range fmtFuncs {
		if f, ok := c.pkg.objs["__gbc_fmtV_"+name].(*Func); ok {
			if c.info.FmtValues == nil {
				c.info.FmtValues = map[string]*Func{}
			}
			c.info.FmtValues[name] = f
		}
	}
	if f, ok := c.pkg.objs["__gbc_fprintMut"].(*Func); ok {
		c.info.FprintMut = f
	}
	if f, ok := c.pkg.objs[RuntimeErrorNewName].(*Func); ok {
		c.info.RuntimeErrorNew = f
	}
	if !c.pkgObj.Main {
		// no main function
	} else if o, ok := c.pkg.objs["main"].(*Func); !ok {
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
	// 6a. Registration functions of //gbc:registry globals (0059).
	c.checkRegistrations(funcs)
	// 6a'. Function pointers set by initializer functions (0013 M91).
	c.checkFnPtrBodies()
	// 6a''. Hooks behind a lock set by other packages (0072 7a).
	c.checkLockedFnUses(files)
	// 6b. Generic definitions (with archetypes) and instance bodies.
	c.archetypeChecks()
	c.drainPending()
	// 7. Initialization order.
	c.initOrder()
}

// validateTypes rejects recursive types and invalid Drop methods and
// receivers.
func (c *checker) validateTypes(tns []*TypeName) {
	for _, tn := range tns {
		c.checkCycle(tn, nil)
	}
	for _, tn := range tns {
		if tn.cyclic {
			// Recursive predicates (IsCopy, NeedsDrop, ...) must never see
			// a type that contains itself by value.
			tn.Underlying = TInvalid
		}
	}
	for _, tn := range tns {
		if d, ok := tn.Methods["Drop"]; ok {
			name := tn.Name
			if tn.Origin != nil {
				name = tn.Origin.Name
			}
			if tn.Underlying.Kind != Struct {
				c.errorf(d.Pos, diag.Unsupported, "Drop methods are only supported on struct types")
			}
			if d.RecvKind != RecvMut || len(d.Params) != 0 || len(d.Results) != 0 {
				c.errorf(d.Pos, diag.Type, "Drop method must have the signature func (x mut[%s]) Drop()", name)
			}
		}
	}
	for _, tn := range tns {
		// the Unwrap protocol of error types (docs/design/0028-error-wrapping.md)
		u, ok := tn.Methods["Unwrap"]
		if _, isErr := tn.Methods["Error"]; !ok || !isErr || tn.Pkg != nil && tn.Pkg.Hidden {
			continue
		}
		if u.RecvKind != RecvRef || len(u.Params) != 0 || len(u.Results) != 1 || u.Results[0].Kind != Ref || !IsErrorType(u.Results[0].Elem) {
			name := tn.Name
			if tn.Origin != nil {
				name = tn.Origin.Name
			}
			c.errorf(u.Pos, diag.Type, "Unwrap method of error type %s must have the signature func (e ref[%s]) Unwrap() ref[error] (errors.Is and errors.Unwrap use it)", name, name)
		}
	}
	for _, tn := range tns {
		if IsIface(tn.Underlying) && len(tn.Methods) > 0 {
			for _, m := range tn.Methods {
				c.errorf(m.Pos, diag.Type, "invalid receiver type %s (methods cannot be declared on interface types)", tn.Name)
			}
		}
	}
}

// constSpec is one constant specification with the values and type it
// declares (an implicit repetition takes the previous ones).
type constSpec struct {
	vs     *ast.ValueSpec
	values []ast.Expr
	typ    ast.Expr
	iota   int
	state  uint8 // 0 not checked, 1 being checked, 2 done
}

// constSpecs splits a const declaration into its specifications.
func constSpecs(d *ast.GenDecl) []*constSpec {
	var out []*constSpec
	var last *ast.ValueSpec
	for iota, s := range d.Specs {
		vs := s.(*ast.ValueSpec)
		values, typ := vs.Values, vs.Type
		if len(values) == 0 && last != nil {
			values, typ = last.Values, last.Type
		} else {
			last = vs
		}
		out = append(out, &constSpec{vs: vs, values: values, typ: typ, iota: iota})
	}
	return out
}

func (c *checker) constDecl(d *ast.GenDecl) {
	for _, cs := range constSpecs(d) {
		c.constSpec(cs)
	}
}

// pkgConsts checks the package-level constant declarations. Go declares
// them in dependency order (0063 decision 1): a constant naming one
// declared later checks that one first (ident, pendingConst).
func (c *checker) pkgConsts(decls []*ast.GenDecl) {
	var all []*constSpec
	c.pendingConsts = map[string]*constSpec{}
	for _, d := range decls {
		for _, cs := range constSpecs(d) {
			all = append(all, cs)
			for _, n := range cs.vs.Names {
				if n.Name != "_" && c.pendingConsts[n.Name] == nil {
					c.pendingConsts[n.Name] = cs
				}
			}
		}
	}
	for _, cs := range all {
		c.constSpec(cs)
	}
	c.pendingConsts = nil
}

// pendingConst checks the package-level constant spec declaring id
// when it has not been checked yet; a spec reached again while being
// checked is an initialization cycle.
func (c *checker) pendingConst(id *ast.Ident) {
	cs := c.pendingConsts[id.Name]
	switch cs.state {
	case 1:
		c.errorf(id.Pos(), diag.Type, "initialization cycle: constant %s refers to itself", id.Name)
		cs.state = 2 // reported once
	case 0:
		save, saveIota := c.scope, c.iotaStack
		c.scope, c.iotaStack = c.pkg, nil
		c.constSpec(cs)
		c.scope, c.iotaStack = save, saveIota
	}
}

func (c *checker) constSpec(cs *constSpec) {
	if cs.state != 0 {
		return
	}
	cs.state = 1
	defer func() { cs.state = 2 }()
	vs, values, typ := cs.vs, cs.values, cs.typ
	{
		var t *Type
		if typ != nil {
			t = c.typ(typ)
			c.resolveEarly(t)
		}
		for i, name := range vs.Names {
			if i >= len(values) {
				c.errorf(name.Pos(), diag.Type, "missing init expr for const declaration")
				break
			}
			tv := c.withIota(int64(cs.iota), func() TV { return c.expr(values[i], t) })
			if cs.state == 2 {
				return // a cycle, reported
			}
			if tv.Mode != Constant {
				if tv.Type.Kind != Invalid { // else already reported
					c.errorf(values[i].Pos(), diag.Type, "%s is not constant", exprStr(values[i]))
				}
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

// resolveEarly resolves the underlying type of a defined type used by a
// constant (a typed constant or a conversion in one): constants are
// checked before the other underlying types are resolved (array lengths
// may use them), so a constant of a defined type (type Mode uint32;
// const P Mode = 7; const Q = Mode(iota)) resolves its type on demand.
// A constant the type's definition needs is checked on demand too
// (pendingConst).
func (c *checker) resolveEarly(t *Type) {
	if t != nil && t.Kind == Named && t.Name.Spec != nil && !t.Name.resolved && t.Name.Generic == nil {
		c.resolveNamed(t.Name)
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
	if tn.Pkg != nil && tn.Pkg != c.pkgObj && tn.Pkg.Scope != nil {
		c.inPackage(tn.Pkg, func() { c.resolveNamed(tn) })
		return
	}
	saveScope := c.scope
	if tn.TScope != nil {
		c.scope = tn.TScope
	} else {
		c.scope = c.pkg
	}
	defer func() { c.scope = saveScope }()
	tn.resolved = true
	tn.Underlying = TInvalid
	saveLifes, saveBS, saveNo := c.lifes, c.borrowStruct, c.noNamedLifes
	c.lifes, c.borrowStruct, c.noNamedLifes = nil, nil, ""
	if tn.IsBorrowing() {
		if _, ok := tn.Spec.Type.(*ast.StructType); !ok {
			c.errorf(tn.Spec.Name.Pos(), diag.Unsupported, "lifetime parameters are only supported on struct types")
			c.lifes, c.borrowStruct, c.noNamedLifes = saveLifes, saveBS, saveNo
			return
		}
		c.lifes = map[string]*Lifetime{}
		for _, l := range tn.LifeParams {
			c.lifes[l.Name] = l
		}
		c.borrowStruct = tn
	}
	u := c.typ(tn.Spec.Type)
	c.lifes, c.borrowStruct, c.noNamedLifes = saveLifes, saveBS, saveNo
	if u.Kind == Named {
		c.resolveNamed(u.Name)
		u = Under(u)
	}
	tn.Underlying = u
	if IsRef(u) {
		c.noRefInside(u, tn.Spec.Type.Pos(), "a type definition")
	}
}

// lifetimeParams resolves a type-parameter list that may only declare
// lifetimes ([a, b lifetime]); names are added to into when non-nil.
func (c *checker) lifetimeParams(fl *ast.FieldList, into map[string]*Lifetime) ([]*Lifetime, bool) {
	var out []*Lifetime
	seen := map[string]bool{}
	for _, f := range fl.List {
		if id, ok := f.Type.(*ast.Ident); !ok || id.Name != "lifetime" {
			c.errorf(f.Type.Pos(), diag.Unsupported, "type parameters are not supported; only lifetime parameters ([a lifetime]) can be declared")
			return nil, false
		}
		for _, n := range f.Names {
			if seen[n.Name] {
				c.errorf(n.Pos(), diag.Type, "lifetime %s redeclared", n.Name)
				return nil, false
			}
			if n.Name == "sync" {
				c.errorf(n.Pos(), diag.Type, "sync cannot name a lifetime: ref[I, sync] marks a thread-safe borrowed interface (docs/design/0048-func-type-directives.md decision 5)")
				return nil, false
			}
			seen[n.Name] = true
			l := &Lifetime{Name: n.Name, Pos: n.Pos(), ID: c.id()}
			out = append(out, l)
			if into != nil {
				into[n.Name] = l
			}
		}
	}
	return out, true
}

// lifetime resolves a lifetime argument (ref[T, a], N[a]).
func (c *checker) lifetime(e ast.Expr) *Lifetime {
	id, ok := e.(*ast.Ident)
	if !ok {
		c.errorf(e.Pos(), diag.Type, "%s is not a lifetime name", exprStr(e))
		return nil
	}
	if c.noNamedLifes != "" {
		c.errorf(e.Pos(), diag.Unsupported, "lifetimes cannot be named in %s; elided lifetimes borrow from all reference arguments", c.noNamedLifes)
		return nil
	}
	if l := c.lifes[id.Name]; l != nil {
		return l
	}
	if c.implicitLifes {
		l := &Lifetime{Name: id.Name, Pos: id.Pos(), ID: c.id()}
		c.lifes[id.Name] = l
		return l
	}
	c.errorf(e.Pos(), diag.Type, "undefined lifetime %s (declare it as a type parameter: [%s lifetime])", id.Name, id.Name)
	return nil
}

// refType builds ref/mut/view/mutview[elem] (with an optional lifetime).
func (c *checker) refType(ctor string, elemX, lifeX, whole ast.Expr) *Type {
	elem := c.typ(elemX)
	if IsRef(elem) {
		c.errorf(elemX.Pos(), diag.Unsupported, "references to references are not supported")
		return TInvalid
	}
	var life *Lifetime
	if id, ok := lifeX.(*ast.Ident); ok && id.Name == "nil" {
		// ref[T, nil] / mut[T, nil]: a nil-able reference (0058 decision 1)
		if ctor != "ref" && ctor != "mut" {
			c.errorf(lifeX.Pos(), diag.Type, "%s[%s, nil]: only ref and mut references can be nil-able", ctor, elem)
			return TInvalid
		}
		if whole == nil || whole != c.nilableAt {
			c.errorf(lifeX.Pos(), diag.Type, "%s[%s, nil]: a nil-able reference can only be the type of a receiver, a parameter or a local variable", ctor, elem)
			return TInvalid
		}
		if u := Under(elem); u == nil || u.Kind != Struct {
			if elem.Kind != Invalid {
				c.errorf(elemX.Pos(), diag.Type, "%s[%s, nil]: a nil-able reference must refer to a struct type", ctor, elem)
			}
			return TInvalid
		}
		t := NewRef(elem)
		if ctor == "mut" {
			t = NewMutRef(elem)
		}
		t.Nilable = true
		return t
	}
	if id, ok := lifeX.(*ast.Ident); ok && id.Name == "sync" {
		// ref[I, sync]: a thread-safe borrowed interface (0048 decision 5)
		if ctor != "ref" || !IsIface(elem) {
			c.errorf(lifeX.Pos(), diag.Type, "%s[%s, sync]: only a shared borrow of an interface can be thread-safe (ref[I, sync])", ctor, elem)
			return TInvalid
		}
		t := NewRef(elem)
		t.SyncMark = true
		return t
	}
	if lifeX != nil {
		if life = c.lifetime(lifeX); life == nil {
			return TInvalid
		}
	}
	var t *Type
	switch ctor {
	case "ref":
		t = NewRef(elem)
	case "mut":
		t = NewMutRef(elem)
	case "view":
		t = NewView(elem)
	default:
		t = NewMutView(elem)
	}
	t.Life = life
	return t
}

// instance resolves N[a, ...] for a borrowing struct N.
func (c *checker) instance(e ast.Expr, x ast.Expr, args []ast.Expr) *Type {
	if sel, ok := x.(*ast.SelectorExpr); ok {
		if id, pk := c.userPkg(sel.X); pk != nil {
			tn, ok := c.pkgObject(sel, id, pk).(*TypeName)
			if ok && tn.Generic != nil {
				return c.genericTypeInstance(e, tn, args)
			}
			if ok && c.ifaceName(tn) {
				return c.ifaceInstance(e, tn, args)
			}
			if ok && tn.IsBorrowing() {
				// another package's borrowing struct (a field of type
				// bufio.Reader[a]: textproto.Reader, M75)
				return c.borrowingInstance(e, tn, args)
			}
		}
	}
	id, ok := x.(*ast.Ident)
	if !ok {
		c.unsupported(e.Pos(), "generic type instantiation")
		return TInvalid
	}
	tn, ok := c.scope.Lookup(id.Name).(*TypeName)
	if ok && tn.Generic != nil {
		c.info.Uses[id] = tn
		return c.genericTypeInstance(e, tn, args)
	}
	if ok && c.ifaceName(tn) {
		c.info.Uses[id] = tn
		return c.ifaceInstance(e, tn, args)
	}
	if !ok || !tn.IsBorrowing() {
		if ok {
			c.errorf(e.Pos(), diag.Type, "%s has no lifetime parameters", id.Name)
		} else {
			c.unsupported(e.Pos(), "generic type instantiation")
		}
		return TInvalid
	}
	c.info.Uses[id] = tn
	return c.borrowingInstance(e, tn, args)
}

// borrowingInstance resolves N[a, ...] for a borrowing struct N.
func (c *checker) borrowingInstance(e ast.Expr, tn *TypeName, args []ast.Expr) *Type {
	if len(args) != len(tn.LifeParams) {
		c.errorf(e.Pos(), diag.Type, "%s has %d lifetime parameter(s), got %d", tn.Name, len(tn.LifeParams), len(args))
		return TInvalid
	}
	var ls []*Lifetime
	for _, a := range args {
		l := c.lifetime(a)
		if l == nil {
			return TInvalid
		}
		ls = append(ls, l)
	}
	return tn.Instance(ls)
}

// ifaceName reports whether tn names an ordinary (non-constraint)
// interface type, resolving it on demand.
func (c *checker) ifaceName(tn *TypeName) bool {
	if tn.Generic != nil || tn.Origin != nil || tn.Alias != nil || tn.Archetype {
		return false
	}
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
	t := tn.Type()
	return tn.Underlying != nil && t != nil && IsIface(t) && !IsConstraintIface(t)
}

// ifaceInstance resolves I[a] or I[_] (elided): an owned interface value
// whose dynamic value may borrow for a
// (docs/design/0052-owning-struct-fields.md decision 6).
func (c *checker) ifaceInstance(e ast.Expr, tn *TypeName, args []ast.Expr) *Type {
	if len(args) != 1 {
		c.errorf(e.Pos(), diag.Type, "interface %s takes one lifetime: %s[a]", tn.Name, tn.Name)
		return TInvalid
	}
	if id, ok := args[0].(*ast.Ident); ok && id.Name == "_" {
		return IfaceLife(tn.Type(), nil)
	}
	l := c.lifetime(args[0])
	if l == nil {
		return TInvalid
	}
	return IfaceLife(tn.Type(), l)
}

// borrowField checks a field type of borrowing struct tn: references must
// name one of its lifetimes and point to data without references.
func (c *checker) borrowField(tn *TypeName, ft *Type, pos token.Pos) {
	if !Borrows(ft) || ft.Kind == Invalid {
		return
	}
	if ft.LifeIface {
		// I[a] (0052 decision 6): the field names the lifetime
		if ft.Life == nil {
			c.errorf(pos, diag.Type, "field of interface type %s must name one of %s's lifetimes (e.g. %s)", ft, tn.Name, IfaceLife(ft, tn.LifeParams[0]))
		}
		return
	}
	switch ft.Kind {
	case Ref, MutRef, View, MutView:
		if ft.Life == nil {
			c.errorf(pos, diag.Type, "reference field of %s must name one of its lifetimes (e.g. %s)", tn.Name, withLife(ft, tn.LifeParams[0]))
		} else if Borrows(ft.Elem) {
			c.errorf(pos, diag.Unsupported, "reference field cannot point to %s, which itself holds references", ft.Elem)
		}
	case Maybe, MutMaybe:
		// lifetime and element checked by maybeType
	case Box:
		// *S[a] (0052 decision 5): the boxed struct names the lifetimes
		if ft.Elem.Kind == Named && ft.Elem.LifeArgs == nil {
			c.errorf(pos, diag.Type, "field of borrowing type *%s must name its lifetimes (e.g. *%s[%s])", ft.Elem.Name.Name, ft.Elem.Name.Name, tn.LifeParams[0].Name)
		}
	case Fn:
		c.errorf(pos, diag.Unsupported, "func values cannot be stored in struct fields")
	case Named:
		if ft.LifeArgs == nil {
			c.errorf(pos, diag.Type, "field of borrowing type %s must name its lifetimes (e.g. %s[%s])", ft.Name.Name, ft.Name.Name, tn.LifeParams[0].Name)
		}
	case Array:
		// already reported when the array type was resolved
	default:
		c.noRefInside(ft, pos, "a nested struct of a field")
	}
}

func withLife(t *Type, l *Lifetime) string {
	u := *t
	u.Life = l
	return u.String()
}

// noRefInside rejects reference types nested inside aggregates.
func (c *checker) noRefInside(t *Type, pos token.Pos, where string) {
	if containsRef(t) {
		c.errorf(pos, diag.Unsupported, "reference types (ref/mut/view/mutview/func) and borrowing structs cannot be stored in %s; references may only be locals, parameters, results, or fields of structs with lifetime parameters", where)
	}
}

func containsRef(t *Type) bool {
	if t.LifeIface {
		return true // I[a] (0052 decision 6)
	}
	switch t.Kind {
	case Ref, MutRef, View, MutView, Fn, Guard, Maybe, MutMaybe:
		return true
	case Named:
		return t.Name.IsBorrowing()
	case Array, Slice, Box, Chan, Mutex, RWMutex, Once, Cell, Rc, Arc, Weak:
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
		if t, ok := c.synthTypes[e]; ok {
			return t // generated code (rangefunc.go)
		}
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
		if tn.Generic != nil {
			c.errorf(e.Pos(), diag.Type, "cannot use generic type %s without instantiation", tn.Name)
			return TInvalid
		}
		if tn == universeCloneable() && !c.inIfaceEmbed {
			c.errorf(e.Pos(), diag.Type, "cannot use cloneable here: it can only be embedded in an interface type (interface{ cloneable; ... })")
			return TInvalid
		}
		if !c.inConstraint && c.constraintName(tn) {
			c.errorf(e.Pos(), diag.Type, "cannot use %s as a type: it is a constraint (it has a type set, comparable or copyable), usable only in type parameter lists", tn.Name)
			return TInvalid
		}
		return tn.Type() // a borrowing struct without arguments: elided lifetimes
	case *ast.ParenExpr:
		return c.typ(e.X)
	case *ast.StarExpr:
		elem := c.typ(e.X)
		if elem.Kind == Fn {
			// *func(sync, ...): a thread-safe owning closure
			// (docs/design/0078-os-net-http-slog-coverage.md decision
			// 3 (C), amending 0048 decision 3e)
			return WithOwned(elem, true)
		}
		if IsIface(elem) {
			c.errorf(e.Pos(), diag.Unsupported, "pointer to interface type %s is not supported: an interface value already owns its dynamic value", elem)
			return TInvalid
		}
		if !boxOfBorrowing(elem) {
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
		if t, ok := c.iterType(e, e.X, []ast.Expr{e.Index}); ok {
			return t
		}
		if id, ok := e.X.(*ast.Ident); ok {
			if b, ok := c.scope.Lookup(id.Name).(*Builtin); ok && isMaybeCtor(b.Name) {
				c.errorf(e.Pos(), diag.Type, "%s takes an element type and a lifetime: %s[T, a]", b.Name, b.Name)
				return TInvalid
			}
			if b, ok := c.scope.Lookup(id.Name).(*Builtin); ok && isRefCtor(b.Name) {
				return c.refType(b.Name, e.Index, nil, e)
			}
			if b, ok := c.scope.Lookup(id.Name).(*Builtin); ok && isWrapCtor(b.Name) {
				return c.wrapType(b.Name, e.Index)
			}
		}
		return c.instance(e, e.X, []ast.Expr{e.Index})
	case *ast.StructType:
		st := &Type{Kind: Struct}
		seen := map[string]bool{}
		bs := c.borrowStruct
		c.borrowStruct = nil // nested struct types are not borrowing structs
		defer func() { c.borrowStruct = bs }()
		for _, f := range e.Fields.List {
			if bs != nil {
				c.maybeField = f.Type
			}
			ft := c.typ(f.Type)
			c.maybeField = nil
			if bs != nil {
				c.borrowField(bs, ft, f.Type.Pos())
			} else if containsRef(ft) {
				c.errorf(f.Type.Pos(), diag.Unsupported, "reference types (ref/mut/view/mutview/func) and borrowing structs cannot be stored in a struct field unless the struct declares lifetime parameters (type S[a lifetime] struct{ f ref[T, a] })")
			}
			tag := ""
			if f.Tag != nil {
				t, err := strconv.Unquote(f.Tag.Value)
				if err != nil {
					c.errorf(f.Tag.Pos(), diag.Type, "invalid struct tag %s", f.Tag.Value)
				}
				tag = t
			}
			if len(f.Names) == 0 {
				name := embeddedName(f.Type)
				if name == "" || !c.checkEmbedded(f, ft) {
					if name == "" {
						c.errorf(f.Type.Pos(), diag.Type, "invalid embedded field type %s", exprStr(f.Type))
					}
					continue
				}
				if seen[name] {
					c.errorf(f.Type.Pos(), diag.Type, "duplicate field %s", name)
				}
				seen[name] = true
				st.Fields = append(st.Fields, &Field{Name: name, Type: ft, Pos: f.Type.Pos(), Index: len(st.Fields), Embedded: true, Tag: tag})
				continue
			}
			for _, n := range f.Names {
				if seen[n.Name] && n.Name != "_" {
					c.errorf(n.Pos(), diag.Type, "duplicate field %s", n.Name)
				}
				seen[n.Name] = true
				st.Fields = append(st.Fields, &Field{Name: n.Name, Type: ft, Pos: n.Pos(), Index: len(st.Fields), Tag: tag})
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
		return c.chanType(e)
	case *ast.FuncType:
		if marked, params := splitMarker(e.Params, "static"); marked {
			// func(static, P...) R: a static function type, a code
			// pointer (docs/design/0081-image.md, "Amends 0013 and 0048")
			ft := c.funcType(&ast.FuncType{Func: e.Func, Params: params, Results: e.Results})
			if ft.Kind == Invalid {
				return ft
			}
			st := *ft
			st.Kind = StaticFn
			if Borrows(st.Elem) {
				c.errorf(e.Pos(), diag.Type, "a static function type cannot return a reference: %s", st.Elem)
				return TInvalid
			}
			return &st
		}
		if marked, params := splitMarker(e.Params, "sync"); marked {
			// func(sync, P...) R: a thread-safe function type (0048)
			ft := c.funcType(&ast.FuncType{Func: e.Func, Params: params, Results: e.Results})
			if ft.Kind == Invalid {
				return ft
			}
			ft.SyncMark = true
			return ft
		}
		return c.funcType(e)
	case *ast.InterfaceType:
		return c.interfaceType(e)
	case *ast.SelectorExpr:
		return c.qualifiedType(e)
	case *ast.Ellipsis:
		c.errorf(e.Pos(), diag.Type, "invalid use of ...")
	case *ast.IndexListExpr:
		if t, ok := c.iterType(e, e.X, e.Indices); ok {
			return t
		}
		if id, ok := e.X.(*ast.Ident); ok {
			if b, ok := c.scope.Lookup(id.Name).(*Builtin); ok && isMaybeCtor(b.Name) {
				return c.maybeType(e, b.Name, e.Indices)
			}
			if b, ok := c.scope.Lookup(id.Name).(*Builtin); ok && isRefCtor(b.Name) {
				if len(e.Indices) != 2 {
					c.errorf(e.Pos(), diag.Type, "%s takes a type and an optional lifetime: %s[T, a]", b.Name, b.Name)
					return TInvalid
				}
				return c.refType(b.Name, e.Indices[0], e.Indices[1], e)
			}
		}
		return c.instance(e, e.X, e.Indices)
	default:
		c.errorf(e.Pos(), diag.Type, "%s is not a type", exprStr(e))
	}
	return TInvalid
}

// valueMarked reports whether the receiver list recv of a method in file f
// holds the /*gbc:value*/ marker: the translator lowered a Go value
// receiver of a type that is not Copy to a ref receiver, and fmt calls
// the method's String or Error on values as Go does.
func valueMarked(f *ast.File, recv *ast.FieldList) bool {
	for _, cg := range f.Comments {
		if cg.Pos() > recv.End() {
			return false
		}
		if cg.Pos() < recv.Pos() {
			continue
		}
		for _, cm := range cg.List {
			if cm.Text == "/*gbc:value*/" {
				return true
			}
		}
	}
	return false
}

func (c *checker) funcDecl(fd *ast.FuncDecl) *Func {
	f := &Func{Name: fd.Name.Name, Decl: fd, Pos: fd.Name.Pos(), ID: c.id(), Lifes: map[string]*Lifetime{}, Pkg: c.pkgObj}
	instName := c.instName
	c.instName = ""
	if instName != "" {
		f.Name = instName
	}
	if fd.Type.TypeParams != nil && len(fd.Type.TypeParams.List) > 0 {
		if fd.Recv != nil {
			c.errorf(fd.Type.TypeParams.Pos(), diag.Type, "methods cannot have type parameters; lifetimes of the receiver type are introduced by the receiver (mut[T[a]])")
			return nil
		}
		if _, ok := c.lifetimeParams(fd.Type.TypeParams, f.Lifes); !ok {
			return nil
		}
	}
	saveLifes := c.lifes
	c.lifes = f.Lifes
	defer func() { c.lifes = saveLifes }()
	if fd.Body == nil {
		if !c.pkgObj.Std && !c.pkgObj.Hidden || fd.Recv != nil {
			c.errorf(fd.Pos(), diag.Unsupported, "function declarations without a body (external/assembly functions) are not supported")
			return nil
		}
		f.Extern = true // docs/design/0014-stdlib.md
	}
	if c.pkgObj.Std && fd.Doc != nil {
		for _, cm := range fd.Doc.List {
			switch cm.Text {
			case "//gbc:callsite":
				f.CallSite = true
				f.Site = &Var{Name: "callsite", Type: NewRef(TString), Pos: cm.Pos(), ID: c.id(), Param: true, Owner: f}
			case "//gbc:helper":
				f.Helper = true
			default:
				if rest, ok := strings.CutPrefix(cm.Text, "//gbc:static "); ok {
					if name, why, ok := strings.Cut(rest, ": "); ok {
						if f.Static == nil {
							f.Static = map[string]string{}
						}
						f.Static[name] = why
					}
				}
			}
		}
	}
	if fd.Recv != nil {
		if len(fd.Recv.List) != 1 {
			c.errorf(fd.Recv.Pos(), diag.Type, "method has multiple receivers")
			return nil
		}
		r := fd.Recv.List[0]
		c.implicitLifes = true
		c.nilableAt = r.Type
		rt := c.typ(r.Type)
		c.nilableAt = nil
		c.implicitLifes = false
		base := rt
		switch rt.Kind {
		case Ref:
			f.RecvKind, base = RecvRef, rt.Elem
			f.GoValue = c.goValue[fd]
		case MutRef:
			f.RecvKind, base = RecvMut, rt.Elem
		case Box:
			c.errorf(r.Type.Pos(), diag.Type, "pointer receiver *%s would take ownership of a box; use mut[%s] for a mutating method or ref[%s] for a read-only one", rt.Elem, rt.Elem, rt.Elem)
			return nil
		default:
			f.RecvKind = RecvValue
		}
		if base.Kind != Named || base.Name.Methods == nil || base.Name.Pkg != c.pkgObj {
			if base.Kind == Named && base.Name.Methods != nil {
				c.errorf(r.Type.Pos(), diag.Type, "cannot define new methods on non-local type %s", base)
			} else if base.Kind != Invalid {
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
	} else if instName == "" {
		if f.Name == "init" {
			f.Init = true
			if f.Lifes != nil && len(f.Lifes) > 0 || len(fd.Type.Params.List) > 0 || fd.Type.Results != nil && len(fd.Type.Results.List) > 0 {
				c.errorf(fd.Name.Pos(), diag.Type, "func init must have no arguments and no return values")
				return nil
			}
			c.pkgObj.Inits = append(c.pkgObj.Inits, f)
		} else if f.Name != "_" {
			if prev := c.pkg.Insert(f.Name, f); prev != nil {
				c.errorf(fd.Name.Pos(), diag.Type, "%s redeclared in this block", f.Name)
				return nil
			}
		}
	}
	c.info.Defs[fd.Name] = f
	for i, p := range fd.Type.Params.List {
		c.nilableAt = p.Type
		pt, vd := c.paramType(p, i == len(fd.Type.Params.List)-1)
		c.nilableAt = nil
		f.Variadic = f.Variadic || vd
		if len(p.Names) == 0 {
			f.Params = append(f.Params, &Var{Name: "_", Type: pt, Pos: p.Pos(), ID: c.id(), Param: true, Owner: f})
		}
		for _, n := range p.Names {
			v := &Var{Name: n.Name, Type: pt, Pos: n.Pos(), ID: c.id(), Param: true, Owner: f}
			f.Params = append(f.Params, v)
			c.info.Defs[n] = v
		}
	}
	c.results(f, fd.Type.Results)
	c.mutListResults(f.Variadic, f.Params, f.Results, fd.Name.Pos())
	if f.Extern {
		c.checkExtern(f)
	}
	c.info.Funcs = append(c.info.Funcs, f)
	return f
}

// checkExtern restricts extern signatures to types with a fixed C ABI:
// scalars, string and ref[string] (docs/design/0014-stdlib.md); for the
// runtime's timers (docs/design/0035-time-timers-context.md) also an
// owning *func() parameter (a gbc_fnval moved into the runtime) and a
// channel result (an owned gbc_chan handle).
func (c *checker) checkExtern(f *Func) {
	ok := func(t *Type, param bool) bool {
		switch {
		case t.Kind == String:
			return true
		case param && t.Kind == OwnFn && len(t.Params) == 0 && (t.Elem == nil || t.Elem == TVoid):
			return true
		case !param && t.Kind == Chan:
			return true
		case param && t.Kind == Ref && t.Elem.Kind == String:
			return true
		case param && t.Kind == Ref && IsIface(t.Elem) && len(Under(t.Elem).Methods) == 0: // ref[any]: a gbc_iface
			return true
		case param && t.Kind == MutRef && isEmptyIface(t.Elem): // mut[any]: a gbc_iface (0038 amendment A3)
			return true
		case param && isEmptyIface(t): // an owned any, consumed by the extern (A3: json sets an empty interface)
			return true
		case !param && isEmptyIface(t): // an owned any the extern made (reflect's New, Zero, MakeSlice, MakeMap: 0057 decision 7)
			return true
		case !param && (t.Kind == Ref || t.Kind == MutRef) && isEmptyIface(t.Elem):
			// a borrowed any derived from a borrowed-any parameter (reflect,
			// 0038 amendment A2/A3): its lifetime is the signature's, so the
			// checker treats it like any returned borrow; the C side must
			// return a place owned by that parameter's value
			return borrowedAnyParam(f, t.Kind)
		case param && t.Kind == Ref && t.Elem.Kind == Chan: // a pointer to the handle (os/signal: identity)
			return true
		case t.Kind == Slice && Identical(t.Elem, TUint8): // owned []byte
			return true
		case param && (t.Kind == View || t.Kind == MutView) && Identical(t.Elem, TUint8):
			return true
		}
		return IsBasic(t) && t.Kind != String
	}
	for _, p := range f.Params {
		if !ok(p.Type, true) {
			c.errorf(p.Pos, diag.Unsupported, "extern function %s: parameter type %s has no fixed C representation (allowed: scalars, string, ref[string], any, ref[any], mut[any], ref[chan T], []byte, view[byte], mutview[byte], *func())", f.Name, p.Type)
		}
	}
	if len(f.Results) > 1 || len(f.Results) == 1 && !ok(f.Results[0], false) {
		c.errorf(f.Pos, diag.Unsupported, "extern function %s: results are limited to one scalar, string, []byte, channel, any or borrowed any", f.Name)
	}
}

func isEmptyIface(t *Type) bool {
	return IsIface(t) && len(Under(t).Methods) == 0 && !Under(t).NeedCloneable
}

// borrowedAnyParam reports whether extern f has a borrowed any parameter
// a result of kind k (Ref or MutRef) can be derived from: a mut[any]
// for a mut result, a ref[any] or mut[any] for a ref result.
func borrowedAnyParam(f *Func, k Kind) bool {
	for _, p := range f.Params {
		if (p.Type.Kind == MutRef || p.Type.Kind == Ref && k == Ref) && isEmptyIface(p.Type.Elem) {
			return true
		}
	}
	return false
}

func (c *checker) funcBody(f *Func) {
	c.fn = f
	c.lifes = f.Lifes
	if f.TScope != nil {
		c.scope = NewScope(f.TScope)
	} else {
		c.scope = NewScope(c.pkg)
	}
	if f.Recv != nil && f.Recv.Name != "_" {
		c.scope.Insert(f.Recv.Name, f.Recv)
	}
	if f.Site != nil {
		c.scope.Insert(f.Site.Name, f.Site)
	}
	for _, p := range append(append([]*Var(nil), f.Params...), f.ResultVars...) {
		if p.Name != "_" {
			if prev := c.scope.Insert(p.Name, p); prev != nil {
				c.errorf(p.Pos, diag.Type, "duplicate argument %s", p.Name)
			}
		}
	}
	c.loopDepth = 0
	c.fnScope, c.rfCtx = c.scope, nil
	c.checkLabels(f.Body())
	c.blockStmts(f.Body().List)
	if len(f.Results) > 0 && !c.isTerminatingList(f.Body().List) {
		c.errorf(f.Body().Rbrace, diag.Type, "missing return")
	}
	c.checkSelfAssigns(f.Body())
	c.scope = c.pkg
	c.fn = nil
	c.lifes = nil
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
	case *ast.InterfaceType:
		var parts []string
		for _, f := range e.Methods.List {
			if len(f.Names) > 0 {
				parts = append(parts, f.Names[0].Name+"(...)")
			} else {
				parts = append(parts, exprStr(f.Type))
			}
		}
		if len(parts) == 0 {
			return "interface{}"
		}
		return "interface{ " + strings.Join(parts, "; ") + " }"
	}
	return "expression"
}

// ExprString renders an expression for diagnostics.
func ExprString(e ast.Expr) string { return exprStr(e) }

// boxOfBorrowing reports whether elem is a borrowing struct a box may
// hold (*S[a], 0052 decision 5): the box holds the struct's loans and is
// allowed wherever S[a] is; containers reject it as they reject S.
// Generic borrowing structs and their instances are not boxed yet.
func boxOfBorrowing(elem *Type) bool {
	return elem.Kind == Named && elem.Name.IsBorrowing() && elem.Name.Generic == nil && elem.Name.Origin == nil
}

// isMaybeCtor reports whether name is maybe or mutmaybe (0052 decision 4b).
func isMaybeCtor(name string) bool { return name == "maybe" || name == "mutmaybe" }

// maybeType resolves maybe[T, a] / mutmaybe[T, a] (0052 decision 4b): an
// owned []T or a borrowed view, only as the type of a field of a
// borrowing struct naming one of its lifetimes, with an element type that
// holds no references and has no destructor.
func (c *checker) maybeType(e ast.Expr, ctor string, args []ast.Expr) *Type {
	if c.maybeField != e {
		c.errorf(e.Pos(), diag.Unsupported, "%s[T, a] can only be the type of a field of a borrowing struct (type S[a lifetime] struct{ f %s[T, a] })", ctor, ctor)
		return TInvalid
	}
	c.maybeField = nil
	if len(args) != 2 {
		c.errorf(e.Pos(), diag.Type, "%s takes an element type and a lifetime: %s[T, a]", ctor, ctor)
		return TInvalid
	}
	elem := c.typ(args[0])
	if elem.Kind == Invalid {
		return TInvalid
	}
	if containsRef(elem) {
		c.errorf(args[0].Pos(), diag.Unsupported, "%s cannot hold %s, which holds references", ctor, elem)
		return TInvalid
	}
	if NeedsDrop(elem) {
		c.errorf(args[0].Pos(), diag.Unsupported, "%s[%s, ...]: the element type must not need destruction (an owned maybe frees its storage, not its elements)", ctor, elem)
		return TInvalid
	}
	life := c.lifetime(args[1])
	if life == nil {
		return TInvalid
	}
	return NewMaybe(elem, ctor == "mutmaybe", life)
}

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
	saveNo := c.noNamedLifes
	c.noNamedLifes = "function types"
	defer func() { c.noNamedLifes = saveNo }()
	variadic := false
	for j, p := range e.Params.List {
		t, vd := c.paramType(p, j == len(e.Params.List)-1)
		variadic = variadic || vd
		for i := 0; i < max(1, len(p.Names)); i++ {
			params = append(params, t)
		}
	}
	if e.Results != nil {
		for _, r := range e.Results.List {
			t := c.typ(r.Type)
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
	var vs []*Var
	for _, t := range params {
		vs = append(vs, &Var{Type: t})
	}
	c.mutListResults(variadic, vs, results, e.Pos())
	ft := NewFunc(params, (&Func{Results: results}).Result(), false)
	ft.Variadic = variadic
	return ft
}

// IsMutList reports whether t is the type of a ...mut[any] parameter: a
// mutable view of exclusive borrows (docs/design/0076-database-sql.md
// decision 1 (A)).
func IsMutList(t *Type) bool {
	return t != nil && t.Kind == MutView && t.Elem != nil && t.Elem.Kind == MutRef && !t.Elem.Raw && isEmptyIface(t.Elem.Elem)
}

// mutListResults rejects a reference result in a signature with a
// ...mut[any] parameter: the destinations are lent for the call only, so
// nothing borrowed from them may be returned (0076 decision 1 (A): the
// list and its elements are never returned).
func (c *checker) mutListResults(variadic bool, params []*Var, results []*Type, pos token.Pos) {
	if !variadic || len(params) == 0 || !IsMutList(params[len(params)-1].Type) {
		return
	}
	for _, r := range results {
		if r.Kind != Invalid && containsRef(r) {
			c.errorf(pos, diag.Lifetime, "a function with a ...mut[any] parameter cannot return a reference (%s): the destinations are lent for the call only", r)
			return
		}
	}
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
	lit := &Func{Name: fmt.Sprintf("%s.func%d", root.FullName(), c.litCount[root]), Lit: e, Parent: parent, Pos: e.Pos(), ID: c.id(), Owned: owned, Pkg: c.pkgObj,
		Deferred: c.deferLit == e, Archetype: root.Archetype, Self: c.selfLits[e]}
	if e.Type.TypeParams != nil && len(e.Type.TypeParams.List) > 0 {
		c.unsupported(e.Pos(), "generic function literal")
		return invalid
	}
	bad := false
	for i, p := range e.Type.Params.List {
		pt, vd := c.paramType(p, i == len(e.Type.Params.List)-1)
		lit.Variadic = lit.Variadic || vd
		if len(p.Names) == 0 {
			lit.Params = append(lit.Params, &Var{Name: "_", Type: pt, Pos: p.Pos(), ID: c.id(), Param: true, Owner: lit})
		}
		for _, n := range p.Names {
			v := &Var{Name: n.Name, Type: pt, Pos: n.Pos(), ID: c.id(), Param: true, Owner: lit}
			lit.Params = append(lit.Params, v)
			c.info.Defs[n] = v
		}
	}
	c.results(lit, e.Type.Results)
	c.mutListResults(lit.Variadic, lit.Params, lit.Results, e.Pos())
	// Check the body in its own function context.
	saveFn, saveScope, saveLoop, saveSwitch := c.fn, c.scope, c.loopDepth, c.switchDepth
	c.fn, c.scope, c.loopDepth, c.switchDepth = lit, NewScope(c.scope), 0, 0
	// the statement around the literal (return ..., _, ok := ...) says
	// nothing about the statements in its body
	saveRet, saveBlank := c.inReturn, c.blankFirst
	c.inReturn, c.blankFirst = false, false
	defer func() { c.inReturn, c.blankFirst = saveRet, saveBlank }()
	for _, p := range append(append([]*Var(nil), lit.Params...), lit.ResultVars...) {
		if p.Name != "_" {
			if prev := c.scope.Insert(p.Name, p); prev != nil {
				c.errorf(p.Pos, diag.Type, "duplicate argument %s", p.Name)
			}
		}
	}
	saveFnScope, saveRf := c.fnScope, c.rfCtx
	if !c.rfBodies[e] {
		// a range-over-func loop body stays part of its function
		// (deferred calls, 0034 decision 5)
		c.fnScope, c.rfCtx = c.scope, nil
	}
	c.checkLabels(e.Body)
	c.blockStmts(e.Body.List)
	c.fnScope, c.rfCtx = saveFnScope, saveRf
	if len(lit.Results) > 0 && !c.isTerminatingList(e.Body.List) {
		c.errorf(e.Body.Rbrace, diag.Type, "missing return")
	}
	c.fn, c.scope, c.loopDepth, c.switchDepth = saveFn, saveScope, saveLoop, saveSwitch
	// Captures: variables of enclosing functions used in the body
	// (including through nested literals), in order of first use. A
	// recursive closure's own variable is not a capture: it may only be
	// called, directly in the body.
	selfCalls := c.selfCallees(lit, e.Body)
	seen := map[*Var]bool{}
	ast.Inspect(e.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, ok := c.info.Uses[id].(*Var)
		if ok && v == lit.Self {
			if !selfCalls[id] {
				c.errorf(id.Pos(), diag.Unsupported, "a recursive closure can only call itself directly in its body (%s is used here as a value or in a nested function literal)", v.Name)
				bad = true
			}
			return true
		}
		if !ok || seen[v] || v.Owner == nil || !v.Owner.encloses(lit) {
			return true
		}
		seen[v] = true
		lit.Captures = append(lit.Captures, v)
		if owned && !Borrows(v.Type) && !Send(v.Type) {
			c.errorf(id.Pos(), diag.Send, "owning closure cannot capture %s (type %s): an owning closure may run on another goroutine, and %s", v.Name, v.Type, notSendWhy(v.Type))
		}
		if owned && Borrows(v.Type) {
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
	return TV{Mode: Value, Type: WithOwned(sig, owned)}
}

// results resolves a function's result list; named results become
// variables of the body (docs/design/0020-named-results.md).
func (c *checker) results(f *Func, fl *ast.FieldList) {
	if fl == nil {
		return
	}
	for _, r := range fl.List {
		rt := c.typ(r.Type)
		if len(r.Names) == 0 {
			f.Results = append(f.Results, rt)
			continue
		}
		for _, n := range r.Names {
			f.Results = append(f.Results, rt)
			v := &Var{Name: n.Name, Type: rt, Pos: n.Pos(), ID: c.id(), Owner: f, Result: true}
			f.ResultVars = append(f.ResultVars, v)
			c.info.Defs[n] = v
		}
	}
}

// selfAssign is the assignment of a recursive closure to its variable.
type selfAssign struct {
	v  *Var
	as *ast.AssignStmt
}

// noteSelfAssign marks lit as the recursive closure of v for
// v = func...{...} / v = &func...{...} when v is a local of the current
// function declared with var and no value (0032 decision 3).
func (c *checker) noteSelfAssign(s *ast.AssignStmt) {
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
		return
	}
	id, ok := unparen(s.Lhs[0]).(*ast.Ident)
	if !ok {
		return
	}
	v, ok := c.info.Uses[id].(*Var)
	if !ok || !v.NoValue || v.Owner != c.fn || !IsFunc(v.Type) {
		return
	}
	r := unparen(s.Rhs[0])
	if u, ok := r.(*ast.UnaryExpr); ok && u.Op == token.AND {
		r = unparen(u.X)
	}
	lit, ok := r.(*ast.FuncLit)
	if !ok {
		return
	}
	if c.selfLits == nil {
		c.selfLits = map[*ast.FuncLit]*Var{}
	}
	c.selfLits[lit] = v
	c.selfCheck = append(c.selfCheck, selfAssign{v: v, as: s})
}

// selfCallees returns the identifiers of lit's self-calls directly in its
// body (not in nested literals).
func (c *checker) selfCallees(lit *Func, body *ast.BlockStmt) map[*ast.Ident]bool {
	out := map[*ast.Ident]bool{}
	if lit.Self == nil {
		return out
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if ci := c.info.Calls[n]; ci != nil && ci.Kind == CallSelf {
				if id, ok := unparen(n.Fun).(*ast.Ident); ok {
					out[id] = true
				}
			}
		}
		return true
	})
	return out
}

// checkSelfAssigns rejects a second assignment to a recursive closure's
// variable: Go would call whatever the variable holds at the time.
func (c *checker) checkSelfAssigns(body *ast.BlockStmt) {
	if len(c.selfCheck) == 0 {
		return
	}
	pending := c.selfCheck
	c.selfCheck = nil
	for _, sa := range pending {
		ast.Inspect(body, func(n ast.Node) bool {
			var lhs []ast.Expr
			switch n := n.(type) {
			case *ast.AssignStmt:
				if n == sa.as {
					return true
				}
				lhs = n.Lhs
			case *ast.IncDecStmt:
				lhs = []ast.Expr{n.X}
			case *ast.RangeStmt:
				if n.Tok == token.ASSIGN {
					lhs = []ast.Expr{n.Key, n.Value}
				}
			}
			for _, l := range lhs {
				if id, ok := l.(*ast.Ident); ok && c.info.Uses[id] == sa.v {
					c.errorf(id.Pos(), diag.Type, "%s is assigned again: a recursive closure must be assigned once (Go would call whatever %s holds at the time)", sa.v.Name, sa.v.Name)
				}
			}
			return true
		})
	}
}

// localType declares a type in a function body (docs/design/0033-go-
// language-gaps.md decision 1). Its scope is Go's: from the name to the
// end of the block, so it may refer to itself and to earlier local types
// and the enclosing function's type parameters. It is an ordinary named
// type with a package-unique internal name; as in Go it has no methods.
func (c *checker) localType(ts *ast.TypeSpec) {
	if ts.TypeParams != nil && len(ts.TypeParams.List) > 0 {
		c.errorf(ts.TypeParams.Pos(), diag.Type, "generic type cannot be declared inside a function (declare it at package level)")
		return
	}
	if ts.Assign.IsValid() {
		c.unsupported(ts.Pos(), "type alias")
		return
	}
	if ts.Name.Name == "_" {
		return
	}
	if c.localTypes == nil {
		c.localTypes = map[string]int{}
	}
	src := ts.Name.Name
	name := src
	if n := c.localTypes[src]; n > 0 || c.pkg.Lookup(src) != nil {
		name = fmt.Sprintf("%s·%d", src, n+2)
	}
	c.localTypes[src]++
	tn := &TypeName{Name: name, Pos: ts.Name.Pos(), Spec: ts, Methods: map[string]*Func{}, ID: c.id(), Pkg: c.pkgObj, TScope: c.scope, Local: true}
	if c.fn != nil {
		tn.LocalTArgs = c.fn.TArgs
	}
	if prev := c.scope.Insert(src, tn); prev != nil {
		c.errorf(ts.Name.Pos(), diag.Type, "%s redeclared in this block", src)
		return
	}
	c.info.Defs[ts.Name] = tn
	c.info.TypeNames = append(c.info.TypeNames, tn)
	c.resolveNamed(tn)
	c.validateTypes([]*TypeName{tn})
}

// stdAlias declares a standard-library type alias (docs/design/0014-
// stdlib.md): `type FileMode = fs.FileMode` in os names the same type as
// in Go. Only an exported, non-generic type of an imported package may be
// aliased; user code has no type aliases.
func (c *checker) stdAlias(ts *ast.TypeSpec) bool {
	sel, ok := ts.Type.(*ast.SelectorExpr)
	if !ok || ts.TypeParams != nil {
		return false
	}
	_, pk := c.userPkg(sel.X)
	if pk == nil || pk.Pkg.Scope == nil || !IsExported(sel.Sel.Name) {
		return false
	}
	tn, ok := pk.Pkg.Scope.Lookup(sel.Sel.Name).(*TypeName)
	if !ok || tn.Generic != nil {
		return false
	}
	if prev := c.pkg.Insert(ts.Name.Name, tn); prev != nil {
		c.errorf(ts.Name.Pos(), diag.Type, "%s redeclared in this block", ts.Name.Name)
		return true
	}
	c.info.Defs[ts.Name] = tn
	return true
}
