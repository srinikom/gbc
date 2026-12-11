package types

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gbc/internal/diag"
	"gbc/internal/stdscope"
)

// Packages, package-level variables and initialization order
// (docs/design/0013-packages.md).

// Package is a package of the program.
type Package struct {
	Broken bool // an import that could not be resolved (already reported)
	Path   string
	Name   string
	Main   bool
	Hidden bool   // compiler-internal (the prelude): not importable
	Std    bool   // standard-library package (docs/design/0014-stdlib.md)
	Prefix string // C name prefix ("" for package main)
	Scope  *Scope
	// Imports are the program packages it imports, in the order of their
	// first import declaration (the compiler-provided packages, which
	// have no source, are not listed).
	Imports []*Package

	specs []*globalSpec // package-level var specs in declaration order
	// InitOrder lists the variable initializers in initialization order.
	InitOrder []*GlobalInit
	// Inits are the package's func init() in source order.
	Inits []*Func
	// VarInit is the synthetic function that runs InitOrder and Inits.
	VarInit *Func
}

// GlobalInit is one package-level var spec: Vars[i] is nil for _.
type GlobalInit struct {
	Spec *ast.ValueSpec
	Vars []*Var
}

// PackageSrc is the input for one package: its import path and files.
type PackageSrc struct {
	Path   string
	Files  []*ast.File
	Main   bool
	Hidden bool
	Std    bool // standard-library package (may declare externs)
	// Missing maps unresolvable import paths to the reason.
	Missing map[string]string
}

type globalSpec struct {
	spec  *ast.ValueSpec
	vars  []*Var
	state int // 0 unresolved, 1 resolving, 2 resolved
	refs  refSet
	pos   token.Pos
}

// refSet records the package-level variables and functions a function
// body or initializer names, in first-use order.
type refSet struct {
	list []Object
	seen map[Object]bool
}

func (r *refSet) add(o Object) {
	if r.seen == nil {
		r.seen = map[Object]bool{}
	}
	if !r.seen[o] {
		r.seen[o] = true
		r.list = append(r.list, o)
	}
}

func qualify(p *Package, name string) string {
	if p == nil || p.Main {
		return name
	}
	return p.Name + "." + name
}

// IsExported reports whether name is exported (starts with an upper-case
// letter).
func IsExported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

// builtinPackages are provided by the compiler itself.
var builtinPackages = map[string]string{"fmt": "fmt", "errors": "errors", "sync": "sync", "sync/atomic": "atomic", "iter": "iter"}

// IsBuiltinPackage reports whether path names a package the compiler
// provides without source, or rejects with a specific diagnostic.
func IsBuiltinPackage(path string) bool {
	switch path {
	case "unsafe", "C":
		return true
	}
	_, ok := builtinPackages[path]
	return ok
}

// CheckProgram type-checks the packages of a program, given in dependency
// order (every package after the packages it imports; main last).
func CheckProgram(fset *token.FileSet, srcs []*PackageSrc, diags *diag.List) *Info {
	info := newInfo()
	ids := 0
	pkgs := map[string]*Package{}
	defErr := map[*ast.FuncDecl]bool{}
	for _, src := range srcs {
		p := &Package{Path: src.Path, Main: src.Main, Hidden: src.Hidden, Std: src.Std || src.Hidden, Scope: NewScope(universe)}
		if !src.Main {
			p.Prefix = PkgPrefix(src.Path)
		}
		if len(src.Files) > 0 {
			p.Name = src.Files[0].Name.Name
		}
		c := &checker{fset: fset, diags: diags, info: info, pkg: p.Scope, pkgObj: p, ids: &ids, pkgs: pkgs, litCount: map[*Func]int{}, missing: src.Missing,
			fallOK: map[*ast.BranchStmt]bool{}, loopDefers: map[*ast.DeferStmt]bool{},
			defErr: defErr}
		c.scope = c.pkg
		c.checkPackage(src.Files)
		pkgs[src.Path] = p
		info.Packages = append(info.Packages, p)
	}
	return info
}

// importPackage handles one import of a file.
func (c *checker) importPackage(imp *ast.ImportSpec, path string) {
	p := c.pkgs[path]
	if p == nil || p.Hidden {
		if why := c.missing[path]; why != "" {
			c.errorf(imp.Path.Pos(), diag.Unsupported, "%s", why)
		} else {
			c.errorf(imp.Path.Pos(), diag.Unsupported, "cannot find package %q", path)
		}
		// uses of the package name report nothing more
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		c.pkg.Insert(name, &PkgName{Name: name, Path: path, Pkg: &Package{Path: path, Name: name, Broken: true, Scope: NewScope(nil)}})
		return
	}
	if p.Name == "main" {
		return // reported at its package clause
	}
	name := p.Name
	if imp.Name != nil {
		name = imp.Name.Name
	}
	if name == "_" && path == "embed" {
		return // Go's form for //go:embed into string and []byte (0036)
	}
	if name == "_" && path == "time/tzdata" {
		// Go's form for linking the zone database (0068 decision 4): the
		// package has no code; the driver sees it loaded
		return
	}
	if name == "_" {
		// linked and initialized for its side effects (a hash or codec
		// registering itself), no name bound (0066 decision 4)
		if !slices.Contains(c.pkgObj.Imports, p) {
			c.pkgObj.Imports = append(c.pkgObj.Imports, p)
		}
		return
	}
	if name == "." {
		c.unsupported(imp.Pos(), "dot import")
		return
	}
	if !slices.Contains(c.pkgObj.Imports, p) {
		c.pkgObj.Imports = append(c.pkgObj.Imports, p)
	}
	if prev := c.pkg.Insert(name, &PkgName{Name: name, Path: path, Pkg: p}); prev != nil {
		if pk, ok := prev.(*PkgName); !ok || pk.Path != path {
			c.errorf(imp.Pos(), diag.Type, "%s redeclared in this block", name)
		}
	}
}

// pkgObject resolves pkg.Name for a package of the program.
func (c *checker) pkgObject(sel *ast.SelectorExpr, id *ast.Ident, pk *PkgName) Object {
	c.info.Uses[id] = pk
	o := pk.Pkg.Scope.objs[sel.Sel.Name]
	if pk.Pkg.Broken {
		return nil
	}
	if o == nil {
		if why := stdscope.Member(pk.Pkg.Path, id.Name, sel.Sel.Name); pk.Pkg.Std && why != "" {
			c.errorf(sel.Sel.Pos(), diag.Unsupported, "%s", why) // 0064
			return nil
		}
		if pk.Pkg.Std && IsExported(sel.Sel.Name) {
			c.errorf(sel.Sel.Pos(), diag.Unsupported, "%s.%s is not provided by GBC's package %s (docs/design/0014-stdlib.md)", id.Name, sel.Sel.Name, pk.Pkg.Path)
			return nil
		}
		c.errorf(sel.Sel.Pos(), diag.Type, "undefined: %s.%s", id.Name, sel.Sel.Name)
		return nil
	}
	// a selector without a position was synthesized by the compiler
	// (//go:embed calls embed.newFS: internal/frontend/embed.go)
	if !IsExported(sel.Sel.Name) && sel.Sel.Pos().IsValid() {
		c.errorf(sel.Sel.Pos(), diag.Type, "name %s not exported by package %s", sel.Sel.Name, pk.Pkg.Name)
		return nil
	}
	if _, ok := o.(*PkgName); ok {
		c.errorf(sel.Sel.Pos(), diag.Type, "undefined: %s.%s", id.Name, sel.Sel.Name)
		return nil
	}
	c.info.Uses[sel.Sel] = o
	return o
}

// userPkg returns the package name e refers to when e is the identifier
// of an import of a package of the program.
func (c *checker) userPkg(e ast.Expr) (*ast.Ident, *PkgName) {
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil, nil
	}
	pk, ok := c.scope.Lookup(id.Name).(*PkgName)
	if !ok || pk.Pkg == nil {
		return nil, nil
	}
	return id, pk
}

// foreign reports whether a member named name of a type declared in
// package p is inaccessible from the package being checked.
func (c *checker) foreign(p *Package, name string) bool {
	return p != nil && p != c.pkgObj && !IsExported(name) && !p.Hidden
}

// noteRef records a use of a package-level variable or function for the
// initialization order.
func (c *checker) noteRef(o Object) {
	switch {
	case c.initSpec != nil:
		c.initSpec.refs.add(o)
	case c.fn != nil:
		f := c.fn
		for f.Parent != nil {
			f = f.Parent
		}
		f.refs.add(o)
	}
}

// declareGlobals declares the variables of the package's var
// declarations (types are resolved later, see resolveSpec).
func (c *checker) declareGlobals(decls []*ast.GenDecl) {
	for _, d := range decls {
		for _, s := range d.Specs {
			vs := s.(*ast.ValueSpec)
			gs := &globalSpec{spec: vs, pos: vs.Pos()}
			registry := registryDirective(vs.Doc) || registryDirective(vs.Comment) || len(d.Specs) == 1 && registryDirective(d.Doc)
			for _, n := range vs.Names {
				if n.Name == "_" {
					gs.vars = append(gs.vars, nil)
					continue
				}
				v := &Var{Name: n.Name, Type: TInvalid, Pos: n.Pos(), ID: c.id(), Global: true, Pkg: c.pkgObj, spec: gs, Registry: registry}
				gs.vars = append(gs.vars, v)
				c.info.Defs[n] = v
				if n.Name == "init" || n.Name == "main" && c.pkgObj.Main {
					c.errorf(n.Pos(), diag.Type, "cannot declare %s - must be func", n.Name)
					continue
				}
				if prev := c.pkg.Insert(n.Name, v); prev != nil {
					c.errorf(n.Pos(), diag.Type, "%s redeclared in this block", n.Name)
				}
			}
			c.pkgObj.specs = append(c.pkgObj.specs, gs)
		}
	}
	c.pkgObj.VarInit = &Func{Name: "__gbc_init", Pos: token.NoPos, ID: c.id(), Pkg: c.pkgObj, Init: true, Lifes: map[string]*Lifetime{}}
}

// resolveSpec checks the type and initializer of a package-level var spec
// (once, on first use or in declaration order).
func (c *checker) resolveSpec(gs *globalSpec) {
	if gs.state != 0 {
		return
	}
	gs.state = 1
	saved := *c
	c.fn = c.pkgObj.VarInit
	c.scope = c.pkg
	c.initSpec = gs
	c.loopDepth, c.switchDepth, c.iotaStack, c.deferLit, c.inReturn, c.blankFirst = 0, 0, nil, nil, false, false
	c.lifes, c.implicitLifes, c.borrowStruct, c.noNamedLifes, c.wgDecl = nil, false, nil, "a package-level variable", false
	if vs := gs.spec; len(vs.Values) == 1 && len(vs.Names) > 1 {
		if _, ok := Unparen(vs.Values[0]).(*ast.CallExpr); !ok {
			c.unsupported(vs.Values[0].Pos(), "a comma-ok form in a package-level variable declaration")
			*c = saved
			gs.state = 2
			return
		}
	}
	c.varSpecWith(gs.spec, func(i int, n *ast.Ident, t *Type) {
		if v := gs.vars[i]; v != nil {
			v.Type = t
		}
	})
	*c = saved
	gs.state = 2
	c.checkGlobalSpec(gs)
}

// checkGlobalSpec applies the type rules for package-level variables.
func (c *checker) checkGlobalSpec(gs *globalSpec) {
	for i, v := range gs.vars {
		if v == nil || v.Type.Kind == Invalid {
			continue
		}
		t := v.Type
		if v.Registry {
			c.checkRegistryType(v)
		}
		if c.pkgObj.Std && findKind(t, map[*TypeName]bool{}, Fn, OwnFn) != nil && fnOutsideLocks(t, map[*TypeName]bool{}) == nil {
			// function values only behind a lock, in the standard
			// library (flag.Usage, the command line's FlagSet.Usage;
			// docs/design/0072-translator-corpus-gaps-4.md decision 7a):
			// every access is exclusive, so they are checked as the
			// other locked globals below; an exported mutex of them
			// is a hook other packages set (lockedFnGlobal)
			if !c.lockedFnGlobal(gs, i, v, false) {
				continue
			}
		} else if !c.pkgObj.Std && lockedFnType(t) {
			// a user package's function hook behind its own lock
			// (docs/design/0074-globals-written-after-start.md
			// decision 4, function-typed hooks such as google/uuid's
			// timeNow): every use, in its own package too, is one of
			// checkLockedFnUses's forms, so it only ever holds plain
			// code pointers (the human's 2026-12-06 rule; a closure
			// with captures stays rejected)
			if !c.lockedFnGlobal(gs, i, v, true) {
				continue
			}
		} else if findKind(t, map[*TypeName]bool{}, Fn, OwnFn) != nil {
			// function values: accepted when each one the initializer
			// stores is a plain code pointer (a named function or a
			// capture-free literal; the human's decision, 2026-12-06,
			// 0013 M91 amendment); the global is read-only, so no other
			// value is ever stored
			var val ast.Expr
			if len(gs.spec.Values) == len(gs.vars) {
				val = gs.spec.Values[i]
			} else if len(gs.spec.Values) == 1 {
				val = gs.spec.Values[0] // var a, b = f()
			}
			if f := c.initFunc(val); f != nil {
				// an initializer function (a Go init made the
				// initializer, 0055): its body is checked once
				// bodies are typed (checkFnPtrBodies)
				c.fnPtrPending = append(c.fnPtrPending, fnPtrCheck{v: v, f: f})
				continue
			}
			if val == nil && !fnZero(t, map[*TypeName]bool{}) {
				val = nil // a map, slice or pointer: its zero value holds no function
			} else if val == nil {
				c.errorf(v.Pos, diag.Unsupported, "package-level variable %s has a function type (%s): it has no initializer, so its value would be a nil function; a package-level function value must be a named function or a function literal that captures nothing (calling a closure with captures needs exclusive access, which package-level variables never allow)", v.Name, t)
				continue
			}
			if why := c.fnPtrInit(val); why != "" {
				c.errorf(v.Pos, diag.Unsupported, "package-level variable %s has a function type (%s): %s; a package-level function value must be a named function or a function literal that captures nothing (calling a closure with captures needs exclusive access, which package-level variables never allow)", v.Name, t, why)
				continue
			}
			if fnBorrowsBesides(t, map[*TypeName]bool{}) {
				c.errorf(v.Pos, diag.Lifetime, "package-level variable %s cannot hold a borrow (type %s): globals cannot borrow other values", v.Name, t)
				continue
			}
			v.FnPtr = true
			continue
		}
		switch {
		case Borrows(t):
			c.errorf(v.Pos, diag.Lifetime, "package-level variable %s cannot hold a borrow (type %s): globals cannot borrow other values", v.Name, t)
		case !Sync(t):
			c.errorf(v.Pos, diag.Send, "package-level variable %s has type %s, which goroutines cannot share: %s", v.Name, t, notSyncWhy(t))
		case t.Kind == WaitGroup:
		case len(gs.spec.Values) == 0 && !Zeroable(t):
			c.errorf(v.Pos, diag.Type, "package-level variable %s of type %s needs an initializer (the type has no zero value)", v.Name, t)
		default:
			c.checkGlobalIface(gs, i, v)
		}
	}
}

// checkGlobalIface requires the initializer of an interface-typed global
// to show that the dynamic value is Sync.
func (c *checker) checkGlobalIface(gs *globalSpec, i int, v *Var) {
	t := v.Type
	if !IsIface(t) {
		// owned interface values nested in a global's type (mutex[I],
		// []I, map[K]I, structs of them) are accepted in every package,
		// as in the standard library (os/signal's registry of chan<-
		// os.Signal): since M39 every owned interface value's dynamic
		// value is Send and Sync (0039), checked where it is created;
		// a borrowed interface is a borrow, rejected above (docs/design/
		// 0074-globals-written-after-start.md decision 3 (B), the human
		// 2026-12-09)
		return
	}
	if len(gs.spec.Values) != len(gs.vars) {
		if len(gs.spec.Values) == 0 {
			return // nil
		}
		c.errorf(v.Pos, diag.Send, "package-level variable %s of interface type %s must be initialized from a concrete value (or errors.New/fmt.Errorf), so that it is known to be safe to share between goroutines", v.Name, t)
		return
	}
	e := Unparen(gs.spec.Values[i])
	x := c.info.Types[e]
	switch {
	case x.Type == TUNil:
		return
	case !IsIface(x.Type):
		if !Sync(x.Type) {
			c.errorf(e.Pos(), diag.Send, "package-level variable %s holds a %s, which goroutines cannot share: %s", v.Name, x.Type, notSyncWhy(x.Type))
		}
		return
	}
	if IsErrorType(t) {
		// a re-export of a sentinel, of this package or an imported one
		// (os.ErrNotExist = fs.ErrNotExist; since M61 user packages too,
		// 0043 decision 8): a copy with its identity. The source's spec
		// is resolved on its first use, before this check.
		var id *ast.Ident
		switch x := e.(type) {
		case *ast.Ident:
			id = x
		case *ast.SelectorExpr:
			id = x.Sel
		}
		if sv, ok := c.info.Uses[id].(*Var); ok && id != nil && sv.Sentinel {
			v.Sentinel = true
			return
		}
	}
	if call, ok := e.(*ast.CallExpr); ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				if pk, ok := c.info.Uses[id].(*PkgName); ok && pk.Pkg == nil && (pk.Path == "errors" && sel.Sel.Name == "New" || pk.Path == "fmt" && sel.Sel.Name == "Errorf") {
					v.Sentinel = IsErrorType(t)
					if ci := c.info.Calls[call]; ci != nil && ci.Kind == CallFmt && ci.Wrap >= 0 && !c.sentinelOperand(call.Args[ci.Wrap+1]) {
						c.errorf(call.Args[ci.Wrap+1].Pos(), diag.Send, "package-level variable %s can wrap with %%w only errors.New/fmt.Errorf values or package-level errors, so that it is known to be safe to share between goroutines", v.Name)
					}
					return
				}
				if pk, ok := c.info.Uses[id].(*PkgName); ok && pk.Pkg != nil && pk.Pkg.Std && pk.Path == "crypto/rand" && sel.Sel.Name == "NewReader" {
					// a fresh reader equivalent to rand.Reader (an empty
					// struct; docs/design/0074-globals-written-after-
					// start.md decision 5): what Go's var r = rand.Reader
					// becomes
					return
				}
				if pk, ok := c.info.Uses[id].(*PkgName); ok && pk.Pkg != nil && pk.Pkg.Std && pk.Path == "image/color" && sel.Sel.Name == "ModelFunc" {
					// a model of a static function value (Copy, Send
					// and Sync; docs/design/0081-image.md, "Amends
					// 0013 and 0048"): var Gray4Model =
					// color.ModelFunc(gray4)
					return
				}
			}
		}
	}
	c.errorf(e.Pos(), diag.Send, "package-level variable %s of interface type %s must be initialized from a concrete value (or errors.New/fmt.Errorf), so that it is known to be safe to share between goroutines", v.Name, t)
}

// concreteLit reports whether e is a slice, array or map literal whose
// elements (and keys) are, recursively, such literals or values of
// non-interface Sync types: 0081 decision 3 applies the rule for an
// interface global ("initialized from a concrete value") to each element
// (var Plan9 = []color.Color{color.RGBA{...}, ...}).
func (c *checker) concreteLit(e ast.Expr) bool {
	cl, ok := Unparen(e).(*ast.CompositeLit)
	if !ok {
		return false
	}
	t := c.info.Types[cl].Type
	if t == nil {
		return false
	}
	switch Under(t).Kind {
	case Slice, Array, Map:
	default:
		return false
	}
	elem := func(x ast.Expr) bool {
		x = Unparen(x)
		xt := c.info.Types[x].Type
		if _, ok := x.(*ast.CompositeLit); ok && xt != nil {
			switch Under(xt).Kind {
			case Slice, Array, Map:
				return c.concreteLit(x) // [][]color.Color{{...}}
			}
		}
		return xt != nil && xt != TUNil && !IsIface(xt) && Sync(xt) && findKind(xt, map[*TypeName]bool{}, Iface) == nil
	}
	for _, el := range cl.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if Under(t).Kind == Map && !elem(kv.Key) {
				return false
			}
			el = kv.Value
		}
		if !elem(el) {
			return false
		}
	}
	return true
}

// sentinelOperand reports whether e, the %w operand of a package-level
// fmt.Errorf, is an errors.New/fmt.Errorf call or a package-level
// variable: values whose copies keep their identity and that goroutines
// may share (docs/design/0028-error-wrapping.md).
func (c *checker) sentinelOperand(e ast.Expr) bool {
	e = Unparen(e)
	switch e := e.(type) {
	case *ast.Ident:
		v, ok := c.info.Uses[e].(*Var)
		return ok && v.Global
	case *ast.SelectorExpr:
		if v, ok := c.info.Uses[e.Sel].(*Var); ok {
			return v.Global
		}
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				if pk, ok := c.info.Uses[id].(*PkgName); ok && pk.Pkg == nil && (pk.Path == "errors" && sel.Sel.Name == "New" || pk.Path == "fmt" && sel.Sel.Name == "Errorf") {
					ci := c.info.Calls[e]
					return ci == nil || ci.Kind != CallFmt || ci.Wrap < 0 || c.sentinelOperand(e.Args[ci.Wrap+1])
				}
			}
		}
	}
	return false
}

// initOrder computes the package's variable initialization order and
// reports initialization cycles (Go's rules).
func (c *checker) initOrder() {
	p := c.pkgObj
	specOf := func(o Object) *globalSpec {
		if v, ok := o.(*Var); ok && v.Global && v.Pkg == p {
			return v.spec
		}
		return nil
	}
	refsOf := func(o Object) []Object {
		switch o := o.(type) {
		case *globalSpec:
			return o.refs.list
		case *Var:
			if gs := specOf(o); gs != nil {
				return []Object{gs}
			}
		case *Func:
			return o.refs.list
		}
		return nil
	}
	name := func(o Object) string {
		switch o := o.(type) {
		case *globalSpec:
			for _, v := range o.vars {
				if v != nil {
					return v.Name
				}
			}
			return "_"
		case *Var:
			return o.Name
		case *Func:
			return o.FullName()
		}
		return "?"
	}
	// deps[s]: the specs s depends on (transitively, through functions).
	deps := map[*globalSpec]map[*globalSpec]bool{}
	cyclic := false
	inCycle := map[*globalSpec]bool{}
	for _, s := range p.specs {
		if inCycle[s] {
			continue
		}
		found := false
		set := map[*globalSpec]bool{}
		parent := map[Object]Object{}
		visited := map[Object]bool{s: true}
		queue := []Object{s}
		for len(queue) > 0 && !found {
			o := queue[0]
			queue = queue[1:]
			for _, r := range refsOf(o) {
				if r == Object(s) || specOf(r) == s {
					// cycle: s ... o -> r(s)
					var path []string
					for x := o; x != nil; x = parent[x] {
						path = append([]string{name(x)}, path...)
						if gs := specOf(x); gs != nil {
							inCycle[gs] = true
						}
						if gs, ok := x.(*globalSpec); ok {
							inCycle[gs] = true
						}
						if x == Object(s) {
							break
						}
					}
					path = append(path, name(r))
					var parts []string
					for i := 0; i+1 < len(path); i++ {
						if path[i] == path[i+1] {
							continue
						}
						parts = append(parts, path[i]+" refers to "+path[i+1])
					}
					if len(parts) == 0 {
						parts = []string{name(s) + " refers to itself"}
					}
					c.errorf(s.pos, diag.Type, "initialization cycle: %s", strings.Join(parts, ", "))
					cyclic, found = true, true
					break
				}
				if visited[r] {
					continue
				}
				visited[r] = true
				parent[r] = o
				if gs := specOf(r); gs != nil {
					set[gs] = true
				}
				queue = append(queue, r)
			}
		}
		deps[s] = set
	}
	if cyclic {
		return
	}
	done := map[*globalSpec]bool{}
	for len(done) < len(p.specs) {
		for _, s := range p.specs {
			if done[s] {
				continue
			}
			ready := true
			for d := range deps[s] {
				if !done[d] {
					ready = false
					break
				}
			}
			if ready {
				done[s] = true
				p.InitOrder = append(p.InitOrder, &GlobalInit{Spec: s.spec, Vars: s.vars})
				break
			}
		}
	}
}

func (*globalSpec) objName() string { return "" }

// fnPtrInit explains why initializer e of a package-level variable of
// function type may store a function value with an environment, or
// returns "" when every function value it stores is a named function or
// a function literal that captures nothing (composite literals are
// looked into; nil and a missing initializer store none).
func (c *checker) fnPtrInit(e ast.Expr) string {
	const nilFn = "its value would be a nil function"
	if e == nil {
		return ""
	}
	switch x := unparen(e).(type) {
	case *ast.Ident:
		if x.Name == "nil" && c.info.Uses[x] == nil || isNilConst(c.info.Uses[x]) {
			return nilFn
		}
		if _, ok := c.info.Uses[x].(*Func); ok {
			return ""
		}
	case *ast.SelectorExpr:
		if _, ok := c.info.Uses[x.Sel].(*Func); ok && c.info.MethodVals[x] == nil {
			return "" // pkg.F
		}
	case *ast.FuncLit:
		if c.captures(x) {
			return "the function literal captures variables"
		}
		return ""
	case *ast.CompositeLit:
		if why := c.fnLitComplete(x); why != "" {
			return why
		}
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			if t := c.info.Types[el].Type; t != nil && findKind(t, map[*TypeName]bool{}, Fn, OwnFn) == nil {
				continue
			}
			if why := c.fnPtrInit(el); why != "" {
				return why
			}
		}
		return ""
	case *ast.CallExpr:
		// a conversion F(f) to a function type
		if tv, ok := c.info.Types[x.Fun]; ok && tv.Mode == TypeExpr && len(x.Args) == 1 {
			return c.fnPtrInit(x.Args[0])
		}
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			if _, ok := unparen(x.X).(*ast.FuncLit); ok {
				return c.fnPtrInit(x.X) // &func(...) {...}: an owning closure literal
			}
		}
	}
	return "its initializer is not a named function or a capture-free function literal"
}

// captures reports whether function literal lit names a local variable
// declared outside it.
func (c *checker) captures(lit *ast.FuncLit) bool {
	found := false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || found {
			return !found
		}
		v, ok := c.info.Uses[id].(*Var)
		if ok && !v.Global && (v.Pos < lit.Pos() || v.Pos >= lit.End()) {
			found = true
		}
		return true
	})
	return found
}

// fnBorrowsBesides reports whether t holds a borrow other than its
// function values.
func fnBorrowsBesides(t *Type, seen map[*TypeName]bool) bool {
	switch t.Kind {
	case Fn, OwnFn:
		return false
	case Named:
		if seen[t.Name] {
			return false
		}
		seen[t.Name] = true
		return fnBorrowsBesides(t.Name.Underlying, seen)
	case Array, Slice, Box:
		return fnBorrowsBesides(t.Elem, seen)
	case Map:
		return fnBorrowsBesides(t.Key, seen) || fnBorrowsBesides(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if fnBorrowsBesides(f.Type, seen) {
				return true
			}
		}
		return false
	}
	return Borrows(t) || !Sync(t)
}

func isNilConst(o Object) bool {
	k, ok := o.(*Const)
	return ok && k.Name == "nil"
}

// fnLitComplete explains why composite literal x would leave a function
// value nil: a struct literal omitting a field that holds functions, or
// an array literal with fewer elements than its length.
func (c *checker) fnLitComplete(x *ast.CompositeLit) string {
	t := c.info.Types[x].Type
	for t != nil && t.Kind == Named {
		t = t.Name.Underlying
	}
	if t == nil {
		return ""
	}
	switch t.Kind {
	case Struct:
		given := map[string]bool{}
		for i, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok {
					given[id.Name] = true
				}
			} else if i < len(t.Fields) {
				given[t.Fields[i].Name] = true
			}
		}
		for _, f := range t.Fields {
			if !given[f.Name] && findKind(f.Type, map[*TypeName]bool{}, Fn, OwnFn) != nil {
				return "the literal leaves field " + f.Name + " a nil function"
			}
		}
	case Array:
		if findKind(t.Elem, map[*TypeName]bool{}, Fn, OwnFn) != nil && int64(len(x.Elts)) < t.Len {
			return "the array literal leaves elements as nil functions"
		}
	}
	return ""
}

// fnPtrCheck is a function-typed package-level variable initialized by a
// call of a package function, checked after bodies (checkFnPtrBodies).
type fnPtrCheck struct {
	v *Var
	f *Func
}

// initFunc returns the package function e calls without arguments
// (var w = initW(), var a, b = initAB()).
func (c *checker) initFunc(e ast.Expr) *Func {
	call, ok := unparen0(e).(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return nil
	}
	id, ok := unparen0(call.Fun).(*ast.Ident)
	if !ok {
		return nil
	}
	f, _ := c.info.Uses[id].(*Func)
	if f == nil || f.Decl == nil || f.Decl.Body == nil || f.Recv != nil || len(f.Params) != 0 || f.Decl.Type.TypeParams != nil {
		return nil
	}
	return f
}

func unparen0(e ast.Expr) ast.Expr {
	if e == nil {
		return nil
	}
	return unparen(e)
}

// fnZero reports whether the zero value of t holds a function value (a
// function type, or a struct or array of one): a nil function. Maps,
// slices and pointers hold none.
func fnZero(t *Type, seen map[*TypeName]bool) bool {
	switch t.Kind {
	case Fn, OwnFn:
		return true
	case Named:
		if seen[t.Name] {
			return false
		}
		seen[t.Name] = true
		return fnZero(t.Name.Underlying, seen)
	case Array:
		return t.Len > 0 && fnZero(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if fnZero(f.Type, seen) {
				return true
			}
		}
	}
	return false
}

// checkFnPtrBodies decides the function-typed package-level variables
// initialized by a package function: accepted when that function can
// only produce named functions and capture-free literals (0013 M91
// amendment).
func (c *checker) checkFnPtrBodies() {
	for _, p := range c.fnPtrPending {
		if why := c.fnPtrBody(p.f); why != "" {
			c.errorf(p.v.Pos, diag.Unsupported, "package-level variable %s has a function type (%s): its initializer %s %s; a package-level function value must be a named function or a function literal that captures nothing (calling a closure with captures needs exclusive access, which package-level variables never allow)", p.v.Name, p.v.Type, p.f.Name, why)
			continue
		}
		if fnBorrowsBesides(p.v.Type, map[*TypeName]bool{}) {
			c.errorf(p.v.Pos, diag.Lifetime, "package-level variable %s cannot hold a borrow (type %s): globals cannot borrow other values", p.v.Name, p.v.Type)
			continue
		}
		p.v.FnPtr = true
	}
	c.fnPtrPending = nil
}

// fnPtrBody explains how the body of initializer function f may produce
// a function value with an environment, or returns "": every function
// literal in it captures nothing, it takes no method values, and it
// calls nothing (but builtins and conversions) that takes or returns
// function values, receives them from a channel, asserts them out of an
// interface or reads them from another package-level variable that is
// not a function pointer.
func (c *checker) fnPtrBody(f *Func) string {
	holds := func(t *Type) bool { return t != nil && findKind(t, map[*TypeName]bool{}, Fn, OwnFn) != nil }
	why := ""
	at := func(n ast.Node, s string) {
		if why == "" {
			why = s + " (line " + strconv.Itoa(c.fset.Position(n.Pos()).Line) + ")"
		}
	}
	ast.Inspect(f.Decl.Body, func(n ast.Node) bool {
		if why != "" {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			if c.captures(x) {
				at(x, "has a function literal that captures variables")
			}
			return false
		case *ast.SelectorExpr:
			if c.info.MethodVals[x] != nil {
				at(x, "takes a method value")
			}
		case *ast.Ident:
			if v, ok := c.info.Uses[x].(*Var); ok && v.Global && !v.FnPtr && holds(v.Type) {
				at(x, "reads package-level variable "+v.Name)
			}
		case *ast.UnaryExpr:
			if x.Op == token.ARROW && holds(c.info.Types[x].Type) {
				at(x, "receives function values from a channel")
			}
		case *ast.TypeAssertExpr:
			if holds(c.info.Types[x].Type) {
				at(x, "asserts a function value out of an interface")
			}
		case *ast.CallExpr:
			if tv, ok := c.info.Types[x.Fun]; ok && tv.Mode == TypeExpr {
				return true // a conversion
			}
			if id, ok := unparen(x.Fun).(*ast.Ident); ok {
				if _, ok := c.info.Uses[id].(*Builtin); ok {
					return true
				}
			}
			if holds(c.info.Types[x].Type) {
				at(x, "calls a function returning function values")
				return false
			}
			args := x.Args
			if sel, ok := unparen(x.Fun).(*ast.SelectorExpr); ok {
				if _, isPkg := c.info.Uses[identOf(sel.X)].(*PkgName); !isPkg {
					args = append([]ast.Expr{sel.X}, args...) // the receiver
				}
			}
			for _, a := range args {
				if holds(c.info.Types[a].Type) {
					at(a, "passes function values to a call")
					return false
				}
			}
		}
		return true
	})
	return why
}

func identOf(e ast.Expr) *ast.Ident {
	id, _ := unparen(e).(*ast.Ident)
	return id
}

// lockedFnType: t is mutex[F], F a function type.
func lockedFnType(t *Type) bool {
	u := Under(t)
	return u != nil && u.Kind == Mutex && u.Elem != nil && (u.Elem.Kind == Fn || u.Elem.Kind == OwnFn)
}

// fnOutsideLocks finds a function type in t that is not behind a
// mutex[T] or rwmutex[T].
func fnOutsideLocks(t *Type, seen map[*TypeName]bool) *Type {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case Fn, OwnFn:
		return t
	case Mutex, RWMutex:
		return nil
	case Named:
		if seen[t.Name] {
			return nil
		}
		seen[t.Name] = true
		return fnOutsideLocks(t.Name.Underlying, seen)
	case Map:
		if r := fnOutsideLocks(t.Key, seen); r != nil {
			return r
		}
		return fnOutsideLocks(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if r := fnOutsideLocks(f.Type, seen); r != nil {
				return r
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if r := fnOutsideLocks(e, seen); r != nil {
				return r
			}
		}
	default:
		return fnOutsideLocks(t.Elem, seen)
	}
	return nil
}

// lockedFnGlobal checks an exported standard-library global mutex[F], F
// a function type (flag.Usage, docs/design/0072-translator-corpus-
// gaps-4.md decision 7a): its initializer is mutex(f) with f a named
// function or a function literal that captures nothing, and other
// packages use it only in the forms checkLockedFnUses allows, so it
// only ever holds plain code pointers (the human's 2026-12-06 rule for
// function values in globals, 0013 M91 amendment). It reports whether
// the global's other checks still apply.
//
// user: a global mutex[F] of a user package (lockedFnType; 0074
// decision 4), exported or not, whose uses in every package, its own
// included, are checked.
func (c *checker) lockedFnGlobal(gs *globalSpec, i int, v *Var, user bool) bool {
	if !user && !IsExported(v.Name) {
		return true
	}
	u := Under(v.Type)
	if u == nil || u.Kind != Mutex || u.Elem == nil || (u.Elem.Kind != Fn && u.Elem.Kind != OwnFn) {
		c.errorf(v.Pos, diag.Unsupported, "package-level variable %s has a function type behind a lock (%s): an exported one must be a mutex of a function type", v.Name, v.Type)
		return false
	}
	var val ast.Expr
	if len(gs.spec.Values) == len(gs.vars) {
		val = gs.spec.Values[i]
	}
	call, ok := unparen0(val).(*ast.CallExpr)
	why := "it has no initializer"
	if ok && len(call.Args) == 1 {
		if id, ok := unparen(call.Fun).(*ast.Ident); ok && id.Name == "mutex" {
			why = c.fnPtrInit(call.Args[0])
		}
	} else if val != nil {
		why = "its initializer is not mutex(f)"
	}
	if why != "" {
		c.errorf(v.Pos, diag.Unsupported, "package-level variable %s holds a function behind a lock (%s): %s; it must start as mutex(f) with f a named function or a function literal that captures nothing", v.Name, v.Type, why)
		return false
	}
	v.LockedFn = true
	return true
}

// checkLockedFnUses checks the uses of LockedFn globals of other
// packages: only *G.Lock() = f (f a named function or a function
// literal that captures nothing), (*G.Lock())(...) and *G.Lock() == nil
// (or !=), so every value the global holds is a plain code pointer and
// no guard outlives its statement.
func (c *checker) checkLockedFnUses(files []*ast.File) {
	for _, f := range files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			v, ok := c.info.Uses[id].(*Var)
			if !ok || !v.LockedFn || v.Pkg == c.pkgObj && c.pkgObj.Std {
				return true
			}
			if why := c.lockedFnUse(stack); why != "" {
				name := v.Name
				if v.Pkg != nil && v.Pkg != c.pkgObj {
					name = v.Pkg.Path + "." + name
				}
				doc := "docs/design/0072-translator-corpus-gaps-4.md decision 7a"
				if v.Pkg != nil && !v.Pkg.Std {
					doc = "docs/design/0074-globals-written-after-start.md decision 4"
				}
				c.errorf(id.Pos(), diag.Unsupported, "%s is a function value behind its own lock (%s): %s; it can only be assigned a named function or a function literal that captures nothing (*G.Lock() = f), called ((*G.Lock())(...)) or compared with nil", name, doc, why)
			}
			return true
		})
	}
}

// lockedFnUse explains why the use of a LockedFn global at the top of
// stack (its identifier) is not one of the allowed forms, or returns "".
func (c *checker) lockedFnUse(stack []ast.Node) string {
	const bad = "this use is not one of its forms"
	k := len(stack) - 1
	up := func() ast.Node {
		for k--; k >= 0; k-- {
			if _, ok := stack[k].(*ast.ParenExpr); !ok {
				return stack[k]
			}
		}
		return nil
	}
	cur := stack[k]
	p := up()
	if sel, ok := p.(*ast.SelectorExpr); ok && sel.Sel == cur {
		cur, p = sel, up() // pkg.G
	}
	sel, ok := p.(*ast.SelectorExpr)
	if !ok || sel.X != cur && unparen(sel.X) != cur || sel.Sel.Name != "Lock" {
		return bad
	}
	call, ok := up().(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return bad
	}
	star, ok := up().(*ast.StarExpr)
	if !ok {
		return bad
	}
	switch x := up().(type) {
	case *ast.AssignStmt:
		if x.Tok != token.ASSIGN || len(x.Lhs) != 1 || len(x.Rhs) != 1 || unparen(x.Lhs[0]) != ast.Expr(star) {
			return bad
		}
		if why := c.fnPtrInit(x.Rhs[0]); why != "" {
			return "the value assigned is not a plain code pointer: " + why
		}
		return ""
	case *ast.CallExpr:
		if unparen(x.Fun) == ast.Expr(star) {
			return ""
		}
	case *ast.BinaryExpr:
		if x.Op == token.EQL || x.Op == token.NEQ {
			other := x.Y
			if unparen(x.Y) == ast.Expr(star) {
				other = x.X
			}
			if id, ok := unparen(other).(*ast.Ident); ok && (id.Name == "nil" && c.info.Uses[id] == nil || isNilConst(c.info.Uses[id])) {
				return ""
			}
		}
	}
	return bad
}
