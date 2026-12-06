package borrow

import (
	"go/token"
	"strings"

	"gbc/internal/diag"
	"gbc/internal/ir"
	"gbc/internal/types"
)

// Registries (docs/design/0059-package-init-order.md decision 4), rules
// W and R, on the whole program (a program with main):
//
//   - W: a registration function (types.Func.Registers) is not reachable
//     after main starts: from main, from any go statement (goroutines
//     started during initialization run after main starts, 0059 decision
//     1), from any method, function literal or function used as a value
//     (each may be called through an interface, a function value, the
//     runtime or reflection), or from a Drop method;
//   - R: every read of a registry (a GlobalRef that is not a registration
//     function's own write access) is in a function not reachable from
//     package initialization: the packages' initialization functions,
//     following direct calls, calls through interfaces (every method of
//     that name), function values (every function used as a value and
//     every literal, once a dynamic call is reached), Drop, Error and
//     String methods always, every method once package reflect is
//     reached; go statements are not followed (held until main).
//
// Both sets over-approximate what can run, so a program they accept
// writes every registry before main starts and reads it only after (rule
// F, checked by the type checker, keeps every use during initialization
// free of borrows).

type regEdge struct {
	from *ir.Func // nil: a root
	why  string   // how from reaches the function ("calls", a root's description)
	pos  token.Pos
}

type regGraph struct {
	prog     *ir.Program
	bySrc    map[*types.Func]*ir.Func
	methods  map[string][]*ir.Func  // by method name, program order
	valued   []*ir.Func             // functions used as values and literals, program order
	valuedAt map[*ir.Func]token.Pos // where each is first used as a value
	all      []*ir.Func             // every method
}

func checkRegistries(prog *ir.Program, diags *diag.List) {
	if prog.Main == nil {
		return // a library: rules W and R need the whole program
	}
	var regFns []*ir.Func
	reads := false
	for _, fn := range prog.Funcs {
		if len(fn.Src.Registers) > 0 {
			regFns = append(regFns, fn)
		}
	}
	for _, fn := range prog.Funcs {
		eachRvalue(fn, func(rv ir.Rvalue, _ token.Pos) {
			if g, ok := rv.(*ir.GlobalRef); ok && g.Var.Registry {
				reads = true
			}
		})
	}
	if len(regFns) == 0 && !reads {
		return
	}
	g := newRegGraph(prog)
	// W: what may run after main starts
	after := g.reach(g.afterRoots(), false)
	for _, fn := range regFns {
		if e, ok := after[fn]; ok {
			for _, v := range fn.Src.Registers {
				pos := e.pos
				if !pos.IsValid() {
					pos = fn.Pos
				}
				diags.Errorf(pos, diag.Mutability, "registration function %s writes registry %s, but it may run after main starts: %s; call it only during package initialization (docs/design/0059-package-init-order.md)", funcDisplay(fn), v.Name, chain(after, fn))
			}
		}
	}
	// R: what may run during initialization
	var roots []regRoot
	for _, fn := range prog.Inits {
		roots = append(roots, regRoot{fn, "", token.NoPos})
	}
	during := g.reach(roots, true)
	for _, fn := range prog.Funcs {
		if _, ok := during[fn]; !ok {
			continue
		}
		reported := map[*types.Var]bool{}
		eachRvalue(fn, func(rv ir.Rvalue, pos token.Pos) {
			r, ok := rv.(*ir.GlobalRef)
			if !ok || !r.Var.Registry || r.Mut || reported[r.Var] {
				return
			}
			reported[r.Var] = true
			if !pos.IsValid() {
				pos = fn.Pos
			}
			diags.Errorf(pos, diag.Mutability, "registry %s is read by %s, which may run during package initialization (before every registration is done): %s; read it only after main starts (docs/design/0059-package-init-order.md)", r.Var.Name, funcDisplay(fn), chain(during, fn))
		})
	}
}

type regRoot struct {
	fn  *ir.Func
	why string
	pos token.Pos // where the root is (a go statement, a use as a value)
}

func newRegGraph(prog *ir.Program) *regGraph {
	g := &regGraph{prog: prog, bySrc: map[*types.Func]*ir.Func{}, methods: map[string][]*ir.Func{}, valuedAt: map[*ir.Func]token.Pos{}}
	for _, fn := range prog.Funcs {
		g.bySrc[fn.Src] = fn
	}
	valued := map[*ir.Func]bool{}
	for _, fn := range prog.Funcs {
		if fn.Src.Lit != nil {
			valued[fn] = true
		}
		if fn.Src.Recv != nil || fn.Src.RecvBase != nil {
			g.methods[fn.Src.Name] = append(g.methods[fn.Src.Name], fn)
			g.all = append(g.all, fn)
		}
		eachRvalue(fn, func(rv ir.Rvalue, pos token.Pos) {
			var t *ir.Func
			switch r := rv.(type) {
			case *ir.FuncValue:
				t = g.bySrc[r.Func]
			case *ir.MakeClosure:
				t = r.Fn
			}
			if t != nil && !valued[t] {
				valued[t] = true
				g.valuedAt[t] = pos
			}
		})
	}
	for _, fn := range prog.Funcs {
		if valued[fn] {
			g.valued = append(g.valued, fn)
		}
	}
	return g
}

// afterRoots: what may run once main has started.
func (g *regGraph) afterRoots() []regRoot {
	roots := []regRoot{{g.prog.Main, "", token.NoPos}}
	for _, fn := range g.prog.Funcs {
		for _, b := range fn.Blocks {
			for _, s := range b.Stmts {
				if st, ok := s.(*ir.Go); ok && st.Func != nil {
					if t := g.bySrc[st.Func]; t != nil {
						roots = append(roots, regRoot{t, "a goroutine started in " + funcDisplay(fn) + " runs " + funcDisplay(t), st.P})
					}
				}
			}
		}
	}
	for _, fn := range g.valued {
		if fn.Src.Lit == nil {
			roots = append(roots, regRoot{fn, funcDisplay(fn) + " is used as a value", g.valuedAt[fn]})
		}
	}
	for _, fn := range g.prog.Funcs {
		src := fn.Src
		switch {
		case src.Lit != nil:
			roots = append(roots, regRoot{fn, funcDisplay(fn) + " may be called after main starts", g.valuedAt[fn]})
		case src.Recv != nil || src.RecvBase != nil:
			roots = append(roots, regRoot{fn, "method " + funcDisplay(fn) + " may be called through an interface", token.NoPos})
		case src.Decl == nil && !src.Init:
			roots = append(roots, regRoot{fn, funcDisplay(fn) + " is generated", token.NoPos})
		}
	}
	return roots
}

// reach returns the functions reachable from roots, each with the edge
// it was first reached by. init: the initialization phase (go statements
// are not followed: their goroutines are held until main starts).
func (g *regGraph) reach(roots []regRoot, init bool) map[*ir.Func]regEdge {
	seen := map[*ir.Func]regEdge{}
	var work []*ir.Func
	add := func(fn *ir.Func, e regEdge) {
		if fn == nil {
			return
		}
		if _, ok := seen[fn]; ok {
			return
		}
		seen[fn] = e
		work = append(work, fn)
	}
	dynamic, everyMethod := false, false
	names := map[string]bool{}
	addName := func(from *ir.Func, name string, pos token.Pos) {
		if names[name] {
			return
		}
		names[name] = true
		for _, m := range g.methods[name] {
			add(m, regEdge{from, "calls method " + name + " through an interface, which may be " + funcDisplay(m), pos})
		}
	}
	if init {
		// called by the runtime: destructors, panic messages
		for _, name := range []string{"Drop", "Error", "String"} {
			for _, m := range g.methods[name] {
				roots = append(roots, regRoot{m, funcDisplay(m) + " may be called by the runtime", token.NoPos})
			}
			names[name] = true
		}
	} else {
		for _, m := range g.methods["Drop"] {
			roots = append(roots, regRoot{m, funcDisplay(m) + " may run when a value is destroyed", token.NoPos})
		}
	}
	// one root at a time, so the first ones (main, the packages'
	// initialization) give the chains reported
	for len(roots) > 0 || len(work) > 0 {
		if len(work) == 0 {
			add(roots[0].fn, regEdge{nil, roots[0].why, roots[0].pos})
			roots = roots[1:]
			continue
		}
		fn := work[0]
		work = work[1:]
		if fn.Src.Pkg != nil && fn.Src.Pkg.Path == "reflect" && !everyMethod {
			everyMethod = true
			for _, m := range g.all {
				add(m, regEdge{fn, "uses reflection, which may call " + funcDisplay(m), fn.Pos})
			}
		}
		goDynamic := func(pos token.Pos) {
			if dynamic {
				return
			}
			dynamic = true
			for _, t := range g.valued {
				add(t, regEdge{fn, "calls a function value, which may be " + funcDisplay(t), pos})
			}
		}
		call := func(f *types.Func, pos token.Pos) {
			if t := g.bySrc[f]; t != nil && len(t.Blocks) > 0 {
				add(t, regEdge{fn, "calls", pos})
				return
			}
			// no body here: an interface method of a type parameter, a
			// function of the C runtime (which may call the function
			// values it is given), a package of reflection
			if f.Recv != nil || f.RecvBase != nil {
				addName(fn, f.Name, pos)
			}
			if f.Pkg != nil && f.Pkg.Path == "reflect" && !everyMethod {
				everyMethod = true
				for _, m := range g.all {
					add(m, regEdge{fn, "uses reflection, which may call " + funcDisplay(m), pos})
				}
			}
			// a function of the C runtime calls only the function
			// values and the methods of the interface values it is
			// given; anything else unknown may call any function value
			if !f.Extern || takesFunc(f) {
				goDynamic(pos)
			}
			if f.Extern {
				for _, p := range f.Params {
					t := p.Type
					for t != nil && (t.Kind == types.Ref || t.Kind == types.MutRef) {
						t = t.Elem
					}
					if u := types.Under(t); u != nil && u.Kind == types.Iface {
						for _, m := range u.Methods {
							addName(fn, m.Name, pos)
						}
					}
				}
			}
		}
		for _, b := range fn.Blocks {
			for _, s := range b.Stmts {
				if st, ok := s.(*ir.Go); ok && !init {
					if st.Func != nil {
						call(st.Func, st.P)
					} else {
						goDynamic(st.P)
					}
				}
			}
		}
		eachRvalue(fn, func(rv ir.Rvalue, pos token.Pos) {
			switch r := rv.(type) {
			case *ir.Call:
				call(r.Func, pos)
			case *ir.CallIface:
				if it := types.Under(r.Iface); it != nil && r.Index >= 0 && r.Index < len(it.Methods) {
					addName(fn, it.Methods[r.Index].Name, pos)
				} else {
					for _, m := range g.all {
						add(m, regEdge{fn, "calls a method through an interface, which may be " + funcDisplay(m), pos})
					}
				}
			case *ir.CallValue:
				goDynamic(pos)
			case *ir.Builtin:
				if ir.GenericCalls(r.Name) {
					goDynamic(pos)
				}
			case *ir.Fmt:
				for _, name := range []string{"Error", "String", "Format", "GoString"} {
					addName(fn, name, pos)
				}
			}
		})
	}
	return seen
}

// takesFunc reports whether a parameter of f holds a function value
// (directly or behind a reference).
func takesFunc(f *types.Func) bool {
	for _, p := range f.Params {
		t := p.Type
		for t != nil && (t.Kind == types.Ref || t.Kind == types.MutRef) {
			t = t.Elem
		}
		if t == nil || t.Kind == types.Fn || t.Kind == types.OwnFn {
			return true
		}
	}
	return false
}

// eachRvalue calls f with every rvalue of fn's statements and the
// statement's position.
func eachRvalue(fn *ir.Func, f func(ir.Rvalue, token.Pos)) {
	for _, b := range fn.Blocks {
		for i, s := range b.Stmts {
			pos := s.Pos()
			// a temporary referring to a global has no position: the
			// statement using it has
			for j := i + 1; !pos.IsValid() && j < len(b.Stmts); j++ {
				pos = b.Stmts[j].Pos()
			}
			switch s := s.(type) {
			case *ir.Assign:
				f(s.Src, pos)
			case *ir.Eval:
				f(s.Src, pos)
			}
		}
	}
}

// chain describes how fn is reached: "main calls load, load calls
// register".
func chain(seen map[*ir.Func]regEdge, fn *ir.Func) string {
	var steps []string
	for i := 0; i < 32; i++ {
		e := seen[fn]
		if e.from != nil && e.from.Src.Init && e.from.Src.Name != "init" && fn.Src.Init {
			// the package's initialization calls its init functions
			e = regEdge{}
		}
		if e.from == nil {
			if e.why != "" {
				steps = append(steps, e.why)
			} else if len(steps) == 0 {
				steps = append(steps, funcDisplay(fn))
			}
			break
		}
		if e.why == "calls" {
			steps = append(steps, funcDisplay(e.from)+" calls "+funcDisplay(fn))
		} else {
			steps = append(steps, funcDisplay(e.from)+" "+e.why)
		}
		fn = e.from
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}
	return strings.Join(steps, ", ")
}

// funcDisplay names a function for diagnostics.
func funcDisplay(fn *ir.Func) string {
	src := fn.Src
	if src.Lit != nil {
		root := src
		for root.Parent != nil {
			root = root.Parent
		}
		return "a function literal in " + root.FullName()
	}
	if src.Init {
		pkg := src.Pkg.Path
		if src.Pkg.Main {
			pkg = "main"
		}
		if src.Name == "init" {
			return "an init function of package " + pkg
		}
		return "the initialization of package " + pkg
	}
	return src.FullName()
}
