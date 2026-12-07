package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// One-time initialization of package-level variables (docs/design/
// 0055-set-once-globals.md). A package-level sync.Once used only as
// o.Do(f) statements, and the package-level variables W that f writes,
// are rewritten in the Go source, before anything else is planned (with
// offsetfields.go's rewrite), into an initializer:
//
//	var o sync.Once              -> (removed)
//	var w T                      -> var w = f()
//	func f() { body }            -> func f() (w T) { body; return }
//	o.Do(f)                      -> (removed)
//
// when the rules of 0055 decision 2 hold: W is written only in f (rule
// W), f has no effects that running it during package initialization
// could change (rule P), and every read of W comes after o.Do returned
// (rule D). The rewritten program is ordinary Go with read-only globals:
// the rest of the translator and the GBC checkers see nothing new.
// Otherwise nothing is rewritten and the writes keep 0013's rejection,
// with the rule named (onceReasons, used by planGlobals).

type onceKind int

const (
	onceDo     onceKind = iota // var o sync.Once; o.Do(f)
	onceFunc                   // var o = sync.OnceFunc(f); o()
	onceValue                  // var o = sync.OnceValue(f); o()
	onceValues                 // var o = sync.OnceValues(f); a, b := o()
)

// onceCand is a package-level Once (or OnceFunc/OnceValue/OnceValues
// variable) considered for the rewrite.
type onceCand struct {
	kind  onceKind
	o     *types.Var
	spec  *ast.ValueSpec
	pkg   *types.Package
	sites []*ast.CallExpr // o.Do(f) or o()
	fn    *types.Func     // f, a package function
	fd    *ast.FuncDecl
	lit   *ast.FuncLit  // f, a function literal
	ws    []*types.Var  // the variables f writes, by position
	value *ast.CallExpr // sync.OnceFunc/OnceValue/OnceValues(f)
	badAt token.Pos     // where to report bad when no variable carries it
	bad   string        // why the variables cannot be proved
}

// onceScan holds what the rules look at: parents, uses, declarations
// and writes of the package-level variables of every local package.
type onceScan struct {
	t      *translator
	par    map[ast.Node]ast.Node
	uses   map[types.Object][]*ast.Ident
	decls  map[*types.Func]*ast.FuncDecl
	gvars  map[*types.Var]*ast.ValueSpec
	gdecl  map[*ast.ValueSpec]*ast.GenDecl
	writes map[*types.Var][]*ast.Ident
	addrs  map[*types.Var][]*ast.Ident
	// bodies of the once functions (their writes are initialization)
	onceBodies []*ast.BlockStmt
	dropped    []ast.Node             // declarations the rewrite removes
	pure       map[*types.Func]string // purity of package functions ("" pure; "?" in progress)
}

// effectFree are the packages a once function may call (0055 decision
// 2, rule P): functions without effects outside their arguments.
var effectFree = map[string]bool{
	"strings": true, "strconv": true, "bytes": true, "unicode": true,
	"unicode/utf8": true, "unicode/utf16": true, "math": true,
	"math/bits": true, "sort": true, "slices": true, "maps": true,
	"cmp": true, "errors": true, "encoding/binary": true,
	"encoding/hex": true, "encoding/base64": true, "regexp": true,
	"path": true, "html": true, "internal/byteorder": true,
}

// fmtEffectFree are fmt's functions without effects.
var fmtEffectFree = map[string]bool{"Sprint": true, "Sprintf": true, "Sprintln": true, "Errorf": true}

// planOnce finds the Once shapes of the local packages; with uses
// non-nil it adds the rewrites of the provable ones to it (by file), and
// it records the reasons of the others in t.onceReasons.
func (t *translator) planOnce(uses map[int][]offsetUse) {
	t.onceReasons = map[*types.Var]string{}
	s := &onceScan{t: t, par: map[ast.Node]ast.Node{}, uses: map[types.Object][]*ast.Ident{},
		decls: map[*types.Func]*ast.FuncDecl{}, gvars: map[*types.Var]*ast.ValueSpec{},
		gdecl: map[*ast.ValueSpec]*ast.GenDecl{}, writes: map[*types.Var][]*ast.Ident{},
		addrs: map[*types.Var][]*ast.Ident{}, pure: map[*types.Func]string{}}
	for _, f := range t.files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if len(stack) > 0 {
				s.par[n] = stack[len(stack)-1]
			}
			stack = append(stack, n)
			switch n := n.(type) {
			case *ast.Ident:
				if o := t.info.Uses[n]; o != nil {
					s.uses[o] = append(s.uses[o], n)
				}
			case *ast.FuncDecl:
				if fn, ok := t.info.Defs[n.Name].(*types.Func); ok {
					s.decls[fn] = n
				}
			case *ast.GenDecl:
				if n.Tok == token.VAR && len(stack) == 2 {
					for _, sp := range n.Specs {
						vs := sp.(*ast.ValueSpec)
						s.gdecl[vs] = n
						for _, nm := range vs.Names {
							if v, ok := t.info.Defs[nm].(*types.Var); ok {
								s.gvars[v] = vs
							}
						}
					}
				}
			}
			return true
		})
	}
	var cands []*onceCand
	var gvs []*types.Var
	for v := range s.gvars {
		gvs = append(gvs, v)
	}
	sort.Slice(gvs, func(i, j int) bool { return gvs[i].Pos() < gvs[j].Pos() })
	for _, v := range gvs {
		for _, id := range s.uses[v] {
			if s.isAddr(id) {
				s.addrs[v] = append(s.addrs[v], id)
				s.writes[v] = append(s.writes[v], id)
			} else if s.isWrite(id) {
				s.writes[v] = append(s.writes[v], id)
			}
		}
		c := s.candidate(v)
		if c == nil {
			c = s.candidateFunc(v)
		}
		if c != nil {
			cands = append(cands, c)
			if c.lit != nil {
				s.onceBodies = append(s.onceBodies, c.lit.Body)
			} else if c.fd != nil {
				s.onceBodies = append(s.onceBodies, c.fd.Body)
			}
		}
	}
	// the variables each once function writes; a variable written by two
	owner := map[*types.Var]*onceCand{}
	for _, c := range cands {
		body := c.body()
		if body == nil {
			continue
		}
		for _, v := range gvs {
			if s.gvars[v] == nil || v.Pkg() != c.pkg {
				continue
			}
			for _, id := range s.writes[v] {
				if body.Pos() <= id.Pos() && id.Pos() < body.End() {
					if owner[v] != nil && owner[v] != c {
						owner[v].bad = "it is written by the functions of two Once values (" + owner[v].o.Name() + " and " + c.o.Name() + ")"
						c.bad = owner[v].bad
					}
					owner[v] = c
					c.ws = append(c.ws, v)
					break
				}
			}
		}
	}
	for _, c := range cands {
		if c.bad == "" {
			c.bad = s.check(c)
		}
	}
	// a variable read by a rejected once function's reads stays as it is;
	// rewrite the rest
	t.onceErrs = nil
	for _, c := range cands {
		if (c.kind == onceValue || c.kind == onceValues) && len(c.ws) > 0 {
			c.setBad("the function given to " + c.doName() + " writes package-level variable " + c.ws[0].Name())
		}
		if c.bad == "" && len(c.ws) == 0 && (c.kind == onceDo || c.kind == onceFunc) {
			// the function writes nothing: it runs for its effects, which
			// the rewrite would drop; GBC rejects the Once
			continue
		}
		if c.bad != "" && (len(c.ws) == 0 || c.kind == onceValue || c.kind == onceValues) {
			at := c.badAt
			if !at.IsValid() && c.value != nil {
				at = c.value.Pos()
			}
			if !at.IsValid() && len(c.sites) > 0 {
				at = c.sites[0].Pos()
			}
			if !at.IsValid() {
				at = c.spec.Pos()
			}
			t.onceErrs = append(t.onceErrs, Diag{Pos: t.fset.Position(at), Msg: "cannot translate: the one-time initialization by " + c.doName() + " cannot be proved: " + c.bad + " (docs/design/0055-set-once-globals.md)"})
			continue
		}
		if c.bad != "" {
			for _, v := range c.ws {
				if t.onceReasons[v] == "" {
					t.onceReasons[v] = c.bad
				}
			}
			continue
		}
		if uses != nil {
			s.rewrite(c, uses)
		}
	}
	if uses != nil && len(s.dropped) > 0 {
		s.dropImports(uses)
	}
	if uses != nil {
		s.planInitHelpers(uses) // inithelpers.go
	}
}

// dropImports removes the imports of sync no longer used once the
// rewritten Once declarations are gone.
func (s *onceScan) dropImports(uses map[int][]offsetUse) {
	for fi, f := range s.t.files {
		for _, gd := range f.Decls {
			d, ok := gd.(*ast.GenDecl)
			if !ok || d.Tok != token.IMPORT {
				continue
			}
			for _, sp := range d.Specs {
				is := sp.(*ast.ImportSpec)
				if is.Path.Value != `"sync"` {
					continue
				}
				pn := s.t.info.PkgNameOf(is)
				if pn == nil {
					continue
				}
				used := false
				for _, id := range s.uses[pn] {
					gone := false
					for _, n := range s.dropped {
						if n.Pos() <= id.Pos() && id.Pos() < n.End() {
							gone = true
						}
					}
					if !gone {
						used = true
					}
				}
				if used || len(s.uses[pn]) == 0 {
					continue
				}
				var n ast.Node = is
				if !d.Lparen.IsValid() {
					n = d
				}
				uses[fi] = append(uses[fi], offsetUse{node: n, gen: func(*offsetRender) string { return "" }})
			}
		}
	}
}

func (c *onceCand) body() *ast.BlockStmt {
	switch {
	case c.lit != nil:
		return c.lit.Body
	case c.fd != nil:
		return c.fd.Body
	}
	return nil
}

func (c *onceCand) doName() string {
	switch c.kind {
	case onceDo:
		return c.o.Name() + ".Do"
	case onceFunc:
		return "sync.OnceFunc"
	case onceValue:
		return "sync.OnceValue"
	}
	return "sync.OnceValues"
}

// candidateFunc reports a package-level variable holding the result of
// sync.OnceFunc, OnceValue or OnceValues (0055 decision 3), or nil.
func (s *onceScan) candidateFunc(v *types.Var) *onceCand {
	spec := s.gvars[v]
	if spec == nil || len(spec.Values) == 0 {
		return nil
	}
	idx := -1
	for i, nm := range spec.Names {
		if s.t.info.Defs[nm] == v {
			idx = i
		}
	}
	if idx < 0 || idx >= len(spec.Values) {
		return nil
	}
	call, ok := unparen(spec.Values[idx]).(*ast.CallExpr)
	if !ok {
		return nil
	}
	fn := s.t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sync" {
		return nil
	}
	c := &onceCand{o: v, spec: spec, pkg: v.Pkg(), value: call}
	switch fn.Name() {
	case "OnceFunc":
		c.kind = onceFunc
	case "OnceValue":
		c.kind = onceValue
	case "OnceValues":
		c.kind = onceValues
	default:
		return nil
	}
	switch {
	case len(spec.Names) != 1:
		c.bad = "declare " + v.Name() + " on its own"
	case v.Exported():
		c.bad = v.Name() + " is exported"
	}
	if sig, ok := v.Type().Underlying().(*types.Signature); ok {
		for i := 0; i < sig.Results().Len(); i++ {
			if rt := sig.Results().At(i).Type(); types.IsInterface(rt) {
				// a package-level interface value must come from a
				// concrete value (0013)
				c.setBad("its result of interface type " + types.TypeString(rt, nil) + " cannot be held by a package-level variable")
			}
		}
	}
	for _, id := range s.uses[v] {
		call, ok := s.par[id].(*ast.CallExpr)
		if !ok || call.Fun != ast.Expr(id) || len(call.Args) != 0 {
			if c.bad == "" {
				c.badAt = id.Pos()
			}
			c.setBad(v.Name() + " is used other than in calls " + v.Name() + "()")
			continue
		}
		if _, stmt := s.par[call].(*ast.ExprStmt); c.kind == onceFunc && !stmt {
			c.setBad(v.Name() + " is used other than in " + v.Name() + "() statements")
		}
		c.sites = append(c.sites, call)
	}
	if len(call.Args) != 1 {
		return nil
	}
	switch a := unparen(call.Args[0]).(type) {
	case *ast.FuncLit:
		c.lit = a
		if lv := s.capture(a); lv != "" {
			c.setBad("the function literal given to " + c.doName() + " uses local variable " + lv)
		}
	case *ast.Ident:
		f, _ := s.t.info.Uses[a].(*types.Func)
		fd := s.decls[f]
		if f == nil || fd == nil || fd.Recv != nil || fd.Type.TypeParams != nil || f.Pkg() != v.Pkg() {
			c.setBad("a function value is given to " + c.doName() + " (only a package function or a function literal is followed)")
			break
		}
		c.fn, c.fd = f, fd
		for _, u := range s.uses[f] {
			if u != a {
				c.setBad(f.Name() + " is also used outside " + c.doName())
			}
		}
	default:
		c.setBad("a function value is given to " + c.doName() + " (only a package function or a function literal is followed)")
	}
	if len(c.sites) == 0 {
		c.sites = nil
	}
	return c
}

// candidate reports a package-level sync.Once, or nil.
func (s *onceScan) candidate(v *types.Var) *onceCand {
	named, ok := types.Unalias(v.Type()).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "sync" || named.Obj().Name() != "Once" {
		return nil
	}
	c := &onceCand{kind: onceDo, o: v, spec: s.gvars[v], pkg: v.Pkg()}
	switch {
	case len(c.spec.Names) != 1 || len(c.spec.Values) != 0:
		c.bad = "declare " + v.Name() + " on its own, without a value"
	case v.Exported():
		c.bad = v.Name() + " is exported"
	}
	var lits []*ast.FuncLit
	for _, id := range s.uses[v] {
		sel, ok := s.par[id].(*ast.SelectorExpr)
		var call *ast.CallExpr
		if ok && sel.X == id && sel.Sel.Name == "Do" {
			call, _ = s.par[sel].(*ast.CallExpr)
		}
		if call == nil || call.Fun != sel || len(call.Args) != 1 {
			c.setBad(v.Name() + " is used other than in " + v.Name() + ".Do(f) statements")
			continue
		}
		if _, ok := s.par[call].(*ast.ExprStmt); !ok {
			c.setBad(v.Name() + " is used other than in " + v.Name() + ".Do(f) statements")
		}
		c.sites = append(c.sites, call)
		switch a := unparen(call.Args[0]).(type) {
		case *ast.FuncLit:
			lits = append(lits, a)
			c.lit = a
		case *ast.Ident:
			fn, _ := s.t.info.Uses[a].(*types.Func)
			fd := s.decls[fn]
			if fn == nil || fd == nil || fd.Recv != nil || fd.Type.TypeParams != nil || fn.Pkg() != v.Pkg() {
				c.setBad("a function value is given to " + c.doName() + " (only a package function or a function literal is followed)")
				continue
			}
			if c.fn != nil && c.fn != fn {
				c.setBad(c.doName() + " is called with different functions")
			}
			c.fn, c.fd = fn, fd
		default:
			c.setBad("a function value is given to " + c.doName() + " (only a package function or a function literal is followed)")
		}
	}
	switch {
	case len(lits) > 0 && (len(lits) > 1 || c.fn != nil):
		c.setBad(c.doName() + " is called with different functions")
	case c.fn != nil:
		for _, id := range s.uses[c.fn] {
			if !s.isDoArg(id, c) {
				c.setBad(c.fn.Name() + " is also used outside " + c.doName())
			}
		}
	case c.lit != nil:
		if lv := s.capture(c.lit); lv != "" {
			c.setBad("the function literal given to " + c.doName() + " uses local variable " + lv)
		}
	}
	if len(c.sites) == 0 {
		return nil
	}
	return c
}

func (c *onceCand) setBad(why string) {
	if c.bad == "" {
		c.bad = why
	}
}

// isDoArg reports whether id is the argument of one of c's sites.
func (s *onceScan) isDoArg(id *ast.Ident, c *onceCand) bool {
	for _, call := range c.sites {
		if len(call.Args) == 1 && unparen(call.Args[0]) == ast.Expr(id) {
			return true
		}
	}
	return false
}

// capture returns the name of a local variable of an enclosing function
// that lit uses, or "".
func (s *onceScan) capture(lit *ast.FuncLit) string {
	found := ""
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || found != "" {
			return found == ""
		}
		v, ok := s.t.info.Uses[id].(*types.Var)
		if !ok || v.IsField() || s.gvars[v] != nil || v.Pkg() == nil {
			return true
		}
		if v.Parent() != nil && v.Parent() == v.Pkg().Scope() {
			return true
		}
		if v.Pos() < lit.Pos() || v.Pos() >= lit.End() {
			found = v.Name()
		}
		return true
	})
	return found
}

// root climbs from the identifier of a place to the outermost expression
// the place is part of (fields, elements, dereferences, parentheses).
func (s *onceScan) root(id *ast.Ident) ast.Node {
	var n ast.Node = id
	for {
		switch p := s.par[n].(type) {
		case *ast.ParenExpr:
			n = p
		case *ast.SelectorExpr:
			if p.X != n {
				return n
			}
			if sel := s.t.info.Selections[p]; sel == nil || sel.Kind() != types.FieldVal {
				return n
			}
			n = p
		case *ast.IndexExpr:
			if p.X != n {
				return n
			}
			n = p
		case *ast.StarExpr:
			n = p
		default:
			return n
		}
	}
}

// isWrite reports whether the use id of a variable writes it (or the
// data it reaches through fields and elements).
func (s *onceScan) isWrite(id *ast.Ident) bool {
	n := s.root(id)
	switch p := s.par[n].(type) {
	case *ast.AssignStmt:
		for _, l := range p.Lhs {
			if l == n {
				return true
			}
		}
	case *ast.IncDecStmt:
		return p.X == n
	case *ast.RangeStmt:
		return p.Key == n || p.Value == n
	case *ast.SliceExpr:
		if p.X == n {
			_, arr := s.t.info.TypeOf(p.X).Underlying().(*types.Array)
			return arr
		}
	case *ast.SelectorExpr:
		// a pointer-receiver method called on the variable
		if p.X != n {
			return false
		}
		if sel := s.t.info.Selections[p]; sel != nil && sel.Kind() == types.MethodVal {
			sig := sel.Obj().Type().(*types.Signature)
			if sig.Recv() != nil && isPointer(sig.Recv().Type()) && !isPointer(s.t.info.TypeOf(p.X)) {
				return true
			}
		}
	}
	return false
}

// isAddr reports whether the use id takes the address of the variable or
// of a part of it.
func (s *onceScan) isAddr(id *ast.Ident) bool {
	u, ok := s.par[s.root(id)].(*ast.UnaryExpr)
	return ok && u.Op == token.AND
}

// inside reports whether n is in body, not in a function literal inside
// it.
func (s *onceScan) inside(n ast.Node, body *ast.BlockStmt) bool {
	if n.Pos() < body.Pos() || n.Pos() >= body.End() {
		return false
	}
	for p := s.par[n]; p != nil && p != ast.Node(body); p = s.par[p] {
		if _, ok := p.(*ast.FuncLit); ok {
			return false
		}
	}
	return true
}

// enclosing returns the top-level function declaration n is in.
func (s *onceScan) enclosing(n ast.Node) *ast.FuncDecl {
	for p := s.par[n]; p != nil; p = s.par[p] {
		if fd, ok := p.(*ast.FuncDecl); ok {
			return fd
		}
	}
	return nil
}

func (s *onceScan) at(p token.Pos) string {
	return s.t.origAt(p)
}

// check applies rules W, P and D (0055 decision 2) to c; it returns the
// reason the variables cannot be proved, or "".
func (s *onceScan) check(c *onceCand) string {
	body := c.body()
	if body == nil {
		return "no function is given to " + c.doName()
	}
	if c.kind == onceValue || c.kind == onceValues {
		if why := s.effects(body, map[*types.Var]bool{}, c); why != "" {
			return "the function given to " + c.doName() + " " + why
		}
		return ""
	}
	if len(c.ws) == 0 {
		return ""
	}
	// rule W
	fileOf := s.t.fileIndex(body.Pos())
	top := map[string]bool{}
	for _, st := range body.List {
		switch st := st.(type) {
		case *ast.AssignStmt:
			if st.Tok == token.DEFINE {
				for _, l := range st.Lhs {
					if id, ok := l.(*ast.Ident); ok {
						top[id.Name] = true
					}
				}
			}
		case *ast.DeclStmt:
			if gd, ok := st.Decl.(*ast.GenDecl); ok {
				for _, sp := range gd.Specs {
					switch sp := sp.(type) {
					case *ast.ValueSpec:
						for _, nm := range sp.Names {
							top[nm.Name] = true
						}
					case *ast.TypeSpec:
						top[sp.Name.Name] = true
					}
				}
			}
		}
	}
	for _, w := range c.ws {
		spec := s.gvars[w]
		switch {
		case w.Exported():
			return "it is exported"
		case len(spec.Names) != 1 || spec.Type == nil || len(spec.Values) != 0:
			return "declare " + w.Name() + " on its own with its type and no initial value"
		case len(s.addrs[w]) > 0:
			return "its address is taken (at " + s.at(s.addrs[w][0].Pos()) + ")"
		case top[w.Name()]:
			return "the function given to " + c.doName() + " declares another " + w.Name()
		}
		if s.t.fileIndex(spec.Pos()) != fileOf {
			qualified := false
			ast.Inspect(spec.Type, func(n ast.Node) bool {
				if _, ok := n.(*ast.SelectorExpr); ok {
					qualified = true
				}
				return !qualified
			})
			if qualified {
				return "declare " + w.Name() + " in the file of the function given to " + c.doName()
			}
		}
		for _, id := range s.writes[w] {
			if !s.inside(id, body) {
				return "it is also written outside the function given to " + c.doName() + " (at " + s.at(id.Pos()) + ")"
			}
		}
	}
	// rule P
	in := map[*types.Var]bool{}
	for _, w := range c.ws {
		in[w] = true
	}
	if why := s.effects(body, in, c); why != "" {
		return "the function given to " + c.doName() + " " + why
	}
	// rule D
	after := s.afterSet(c)
	for _, w := range c.ws {
		for _, id := range s.uses[w] {
			if id.Pos() >= body.Pos() && id.Pos() < body.End() {
				continue // the once function's own reads: its named results
			}
			if !s.dominated(id, c) && !after[s.enclosing(id)] {
				site := c.doName()
				if c.kind == onceFunc {
					site = c.o.Name() + "()"
				}
				return "the read at " + s.at(id.Pos()) + " is not after " + site
			}
		}
	}
	return ""
}

// effects returns why running body during package initialization could
// differ from running it at its first Do (rule P), or "".
func (s *onceScan) effects(body ast.Node, ws map[*types.Var]bool, c *onceCand) string {
	why := ""
	fail := func(w string) {
		if why == "" {
			why = w
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if why != "" {
			return false
		}
		switch n := n.(type) {
		case *ast.GoStmt:
			fail("starts a goroutine")
		case *ast.SelectStmt, *ast.SendStmt:
			fail("communicates on a channel")
		case *ast.UnaryExpr:
			if n.Op == token.ARROW {
				fail("communicates on a channel")
			}
		case *ast.RangeStmt:
			if _, ok := s.t.info.TypeOf(n.X).Underlying().(*types.Chan); ok {
				fail("communicates on a channel")
			}
		case *ast.Ident:
			v, ok := s.t.info.Uses[n].(*types.Var)
			if !ok || v.IsField() || ws[v] {
				return true
			}
			if s.gvars[v] != nil {
				if s.mutable(v) {
					fail("reads package-level variable " + v.Name() + ", which the program writes")
				}
				return true
			}
			if v.Pkg() != nil && v.Parent() == v.Pkg().Scope() && !effectFree[v.Pkg().Path()] {
				fail("reads " + v.Pkg().Name() + "." + v.Name() + ", which may change")
			}
		case *ast.CallExpr:
			fail(s.callEffect(n, ws, c))
		}
		return true
	})
	return why
}

// mutable reports whether a package-level variable is written outside
// init functions and once functions.
func (s *onceScan) mutable(v *types.Var) bool {
	for _, id := range s.writes[v] {
		fd := s.enclosing(id)
		if fd != nil && fd.Name.Name == "init" && fd.Recv == nil {
			continue
		}
		in := false
		for _, b := range s.onceBodies {
			if s.inside(id, b) {
				in = true
			}
		}
		if !in {
			return true
		}
	}
	return false
}

// callEffect classifies a call in a once function (rule P).
func (s *onceScan) callEffect(call *ast.CallExpr, ws map[*types.Var]bool, c *onceCand) string {
	fun := unparen(call.Fun)
	if tv, ok := s.t.info.Types[fun]; ok && tv.IsType() {
		return "" // a conversion
	}
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	var fn *types.Func
	switch f := fun.(type) {
	case *ast.FuncLit:
		return "" // its body is part of the once function
	case *ast.Ident:
		switch o := s.t.info.Uses[f].(type) {
		case *types.Builtin:
			switch o.Name() {
			case "print", "println":
				return "calls " + o.Name()
			case "close":
				return "communicates on a channel"
			}
			return ""
		case *types.Func:
			fn = o
		default:
			return "calls a function value (" + f.Name + ")"
		}
	case *ast.SelectorExpr:
		if sel := s.t.info.Selections[f]; sel != nil {
			if sel.Kind() != types.MethodVal {
				return "calls a function value (" + f.Sel.Name + ")"
			}
			if types.IsInterface(sel.Recv()) {
				return "calls a method through an interface (" + f.Sel.Name + ")"
			}
			fn, _ = sel.Obj().(*types.Func)
		} else {
			fn, _ = s.t.info.Uses[f.Sel].(*types.Func)
		}
	}
	if fn == nil {
		return "calls a function value"
	}
	fn = fn.Origin()
	if s.decls[fn] != nil {
		// a package function: the same rules, and it must not see W
		// before its initializer has run
		return s.funcEffect(fn, ws, c)
	}
	if fn.Pkg() == nil {
		return "calls " + fn.Name() + " through an interface"
	}
	path := fn.Pkg().Path()
	if !effectFree[path] && !(path == "fmt" && fmtEffectFree[fn.Name()]) {
		return "calls " + fn.Pkg().Name() + "." + fn.Name() + ", which may have effects"
	}
	// the library calls back into what it is given: function values,
	// interface values and the methods of the values (fmt's String)
	callee := fn.Pkg().Name() + "." + fn.Name()
	for _, a := range call.Args {
		if why := s.argEffect(a, callee, ws, c); why != "" {
			return why
		}
	}
	return ""
}

// argEffect classifies an argument given to a library function (rule
// P): a function literal or a package function without effects, or a
// value whose methods have none.
func (s *onceScan) argEffect(a ast.Expr, callee string, ws map[*types.Var]bool, c *onceCand) string {
	at := s.t.info.TypeOf(a)
	if at == nil {
		return ""
	}
	if _, ok := at.Underlying().(*types.Signature); ok {
		switch f := unparen(a).(type) {
		case *ast.FuncLit:
			return "" // part of the once function
		case *ast.Ident, *ast.SelectorExpr:
			var id *ast.Ident
			if sel, ok := f.(*ast.SelectorExpr); ok {
				if s.t.info.Selections[sel] != nil {
					return "passes a function value to " + callee
				}
				id = sel.Sel
			} else {
				id = f.(*ast.Ident)
			}
			fn, ok := s.t.info.Uses[id].(*types.Func)
			if !ok {
				return "passes a function value to " + callee
			}
			return s.funcEffect(fn.Origin(), ws, c)
		}
		return "passes a function value to " + callee
	}
	if types.IsInterface(at) {
		return "passes an interface value to " + callee + " (its methods may have effects)"
	}
	for _, t := range []types.Type{at, types.NewPointer(at)} {
		ms := types.NewMethodSet(t)
		for i := 0; i < ms.Len(); i++ {
			fn, _ := ms.At(i).Obj().(*types.Func)
			if fn == nil {
				continue
			}
			if why := s.funcEffect(fn.Origin(), ws, c); why != "" {
				return "passes a " + types.TypeString(at, nil) + " to " + callee + ", whose method " + fn.Name() + " " + why
			}
		}
		if _, isPtr := at.(*types.Pointer); isPtr {
			break
		}
	}
	return ""
}

// funcEffect classifies a function a library function may call.
func (s *onceScan) funcEffect(fn *types.Func, ws map[*types.Var]bool, c *onceCand) string {
	if fd := s.decls[fn]; fd != nil {
		if fd.Body == nil {
			return "calls " + fn.Name() + ", which has no body"
		}
		for _, id := range s.usesIn(fd.Body) {
			if v, ok := s.t.info.Uses[id].(*types.Var); ok && ws[v] {
				return "calls " + fn.Name() + ", which reads " + v.Name()
			}
		}
		if r, ok := s.pure[fn]; ok {
			if r == "?" {
				return ""
			}
			return r
		}
		s.pure[fn] = "?"
		r := s.effects(fd.Body, ws, c)
		s.pure[fn] = r
		return r
	}
	if fn.Pkg() == nil || !effectFree[fn.Pkg().Path()] && !(fn.Pkg().Path() == "fmt" && fmtEffectFree[fn.Name()]) {
		name := fn.Name()
		if fn.Pkg() != nil {
			name = fn.Pkg().Name() + "." + name
		}
		return "calls " + name + ", which may have effects"
	}
	return ""
}

// usesIn returns the identifiers in n that use an object.
func (s *onceScan) usesIn(n ast.Node) []*ast.Ident {
	var out []*ast.Ident
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok && s.t.info.Uses[id] != nil {
			out = append(out, id)
		}
		return true
	})
	return out
}

// isSite reports whether st is one of c's site statements.
func (s *onceScan) isSite(st ast.Stmt, c *onceCand) bool {
	es, ok := st.(*ast.ExprStmt)
	if !ok {
		return false
	}
	for _, call := range c.sites {
		if es.X == ast.Expr(call) {
			return true
		}
	}
	return false
}

// dominated reports whether n runs only after one of c's sites: a site
// statement precedes, in a block enclosing n, the statement containing
// n (rule D). Function literals created after a site count; a function
// with goto statements has no dominated node.
func (s *onceScan) dominated(n ast.Node, c *onceCand) bool {
	fd := s.enclosing(n)
	if fd == nil || hasGoto(fd) {
		return false
	}
	cur := n
	for p := s.par[n]; p != nil; cur, p = p, s.par[p] {
		var list []ast.Stmt
		switch b := p.(type) {
		case *ast.BlockStmt:
			list = b.List
		case *ast.CaseClause:
			list = b.Body
		case *ast.CommClause:
			list = b.Body
		case *ast.FuncDecl:
			return false
		}
		for _, st := range list {
			if ast.Node(st) == cur {
				break
			}
			if s.isSite(st, c) {
				return true
			}
		}
	}
	return false
}

func hasGoto(fd *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fd, func(n ast.Node) bool {
		if b, ok := n.(*ast.BranchStmt); ok && b.Tok == token.GOTO {
			found = true
		}
		return !found
	})
	return found
}

// afterSet returns the functions that run only after one of c's sites
// returned: unexported package-level functions of c's package, without
// receivers or type parameters, used only by direct calls, each of which
// is dominated by a site or in such a function (a greatest fixed point).
func (s *onceScan) afterSet(c *onceCand) map[*ast.FuncDecl]bool {
	set := map[*ast.FuncDecl]bool{}
	var fns []*types.Func
	for fn, fd := range s.decls {
		if fn.Pkg() != c.pkg || fd.Recv != nil || fd.Type.TypeParams != nil || fn.Exported() || fd.Name.Name == "main" || fd.Name.Name == "init" || fd.Body == nil {
			continue
		}
		fns = append(fns, fn)
		set[fd] = true
	}
	sort.Slice(fns, func(i, j int) bool { return fns[i].Pos() < fns[j].Pos() })
	for changed := true; changed; {
		changed = false
		for _, fn := range fns {
			fd := s.decls[fn]
			if !set[fd] {
				continue
			}
			ok := len(s.uses[fn]) > 0
			for _, id := range s.uses[fn] {
				call, isCall := s.par[id].(*ast.CallExpr)
				if !isCall || call.Fun != ast.Expr(id) {
					ok = false
					break
				}
				if !s.dominated(call, c) && !set[s.enclosing(call)] {
					ok = false
					break
				}
			}
			if !ok {
				delete(set, fd)
				changed = true
			}
		}
	}
	return set
}

// rewrite adds the edits of an accepted candidate (0055 decision 2).
func (s *onceScan) rewrite(c *onceCand, uses map[int][]offsetUse) {
	t := s.t
	add := func(n ast.Node, gen func(r *offsetRender) string) {
		fi := t.fileIndex(n.Pos())
		uses[fi] = append(uses[fi], offsetUse{node: n, gen: gen})
	}
	empty := func(*offsetRender) string { return "" }
	// remove a spec, or its declaration when it is alone
	drop := func(spec *ast.ValueSpec) {
		s.dropped = append(s.dropped, spec)
		if gd := s.gdecl[spec]; gd != nil && !gd.Lparen.IsValid() {
			add(gd, empty)
			return
		}
		add(spec, empty)
	}
	if c.kind == onceValue || c.kind == onceValues {
		s.rewriteValue(c, add)
		return
	}
	drop(c.spec)
	for _, call := range c.sites {
		st := s.par[call].(*ast.ExprStmt)
		if _, ok := s.par[st].(*ast.LabeledStmt); ok {
			add(st, func(*offsetRender) string { return "{}" })
		} else {
			add(st, empty)
		}
	}
	if len(c.ws) == 0 {
		return
	}
	var names, results []string
	for _, w := range c.ws {
		names = append(names, w.Name())
		results = append(results, w.Name()+" "+t.srcOf(s.gvars[w].Type))
	}
	var fname string
	if c.fd != nil {
		fname = c.fd.Name.Name
	} else {
		fname = s.freshName("_once" + upperFirst(c.ws[0].Name()))
	}
	header := "func " + fname + "() (" + strings.Join(results, ", ") + ")"
	first := s.gvars[c.ws[0]]
	add(first, func(*offsetRender) string { return strings.Join(names, ", ") + " = " + fname + "()" })
	for _, w := range c.ws[1:] {
		drop(s.gvars[w])
	}
	body := c.body()
	ret := t.beforeRbrace(body) + "\treturn\n"
	add(posNode(body.Rbrace), func(*offsetRender) string { return ret })
	if c.fd != nil {
		add(c.fd.Type, func(*offsetRender) string { return header })
		return
	}
	var after token.Pos
	if encl := s.enclosing(c.lit); encl != nil {
		after = encl.End()
	} else {
		after = s.gdecl[c.spec].End() // sync.OnceFunc(func() { ... })
	}
	lit := c.lit
	add(posNode(after), func(r *offsetRender) string {
		return "\n\n" + header + " " + r.node(lit.Body)
	})
}

// rewriteValue rewrites var g = sync.OnceValue(f) into var g = f() and
// every call g() into g (OnceValues: g_0, g_1 = f() and g_0, g_1).
func (s *onceScan) rewriteValue(c *onceCand, add func(ast.Node, func(*offsetRender) string)) {
	names := []string{c.o.Name()}
	if c.kind == onceValues {
		names = []string{s.freshName(c.o.Name() + "_0"), s.freshName(c.o.Name() + "_1")}
	}
	list := strings.Join(names, ", ")
	fname := ""
	if c.fd != nil {
		fname = c.fd.Name.Name
	} else {
		fname = s.freshName("_once" + upperFirst(c.o.Name()))
		lit := c.lit
		add(posNode(s.gdecl[c.spec].End()), func(r *offsetRender) string {
			return "\n\nfunc " + fname + strings.TrimPrefix(s.t.srcOf(lit.Type), "func") + " " + r.node(lit.Body)
		})
	}
	s.dropped = append(s.dropped, c.value)
	spec := c.spec
	add(spec, func(*offsetRender) string { return list + " = " + fname + "()" })
	for _, call := range c.sites {
		add(call, func(*offsetRender) string { return list })
	}
}

// freshName returns a package-level name not declared in any local
// package and not handed out before.
func (s *onceScan) freshName(base string) string {
	if s.t.onceNames == nil {
		s.t.onceNames = map[string]bool{}
	}
	taken := func(n string) bool {
		if s.t.onceNames[n] {
			return true
		}
		for _, p := range s.t.pkgs {
			if p.Scope().Lookup(n) != nil {
				return true
			}
		}
		return false
	}
	name := base
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	s.t.onceNames[name] = true
	return name
}
