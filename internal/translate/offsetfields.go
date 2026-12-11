package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Self-referential slice fields as offsets (docs/design/0052-owning-
// struct-fields.md decision 7, M68 T9). A slice field f of a struct S
// whose every store is a sub-slice of an array field g of the same
// struct value (s.f = s.g[lo:hi], s.f = s.f[lo:], s.f = nil, or unset)
// points into its own struct, which no lifetime can name. Such a field is
// rewritten, in the Go source and before anything else is planned, into
// two int fields f_lo and f_hi, offsets into g:
//
//	s.f = s.g[lo:hi]  ->  s.f_lo, s.f_hi = lo, lo+len(s.g[lo:hi])
//	s.f = s.f[i:]     ->  s.f_lo = s.f_hi - len(s.g[s.f_lo:s.f_hi][i:])
//	s.f = nil         ->  s.f_lo, s.f_hi = 0, 0
//	len(s.f)          ->  (s.f_hi - s.f_lo)
//	s.f (an index, a slice s.f[i:], a call argument, a range)
//	                  ->  s.g[s.f_lo:s.f_hi]
//
// The slice expressions keep Go's bounds checks (and their panics), and
// the rewritten program is ordinary Go without the self-reference: the
// rest of the translator and the GBC checkers see it as any other code,
// so the rule adds no ownership rule. Every shape whose behaviour could
// differ from Go's keeps the field a slice (and so its borrowing-struct
// diagnostics): an append, a header kept beyond the expression (x :=
// s.f, a result, a field of another value), a nil comparison, cap, a
// slice with a high bound (Go allows it up to the capacity), a store from
// another value's array, a copy of an S value (Go's copy keeps pointing
// into the original's array), S held by value in another type, or a
// value receiver.

// offsetCand is a slice field considered for the rewrite.
type offsetCand struct {
	obj   *types.TypeName // the struct
	f     *types.Var      // the slice field
	g     *types.Var      // the array field its stores slice
	field *ast.Field      // f's declaration
	file  int
	bad   bool
	store bool // a store from g was seen
	uses  []offsetUse
}

// offsetUse is one rewritten node: its source range is replaced by
// gen's text, which renders the node's parts with their own rewrites.
type offsetUse struct {
	node ast.Node
	gen  func(r *offsetRender) string
}

// offsetRegion is a replaced range of the original source: [lo, hi) of
// the input became [nlo, nhi) of the rewritten text.
type offsetRegion struct{ lo, hi, nlo, nhi int }

// offsetRewrite is the outcome of the rewrite: the rewritten sources and,
// per rewritten file, its regions (to map positions back).
type offsetRewrite struct {
	orig    map[string][]byte
	srcs    map[string][]byte // the rewritten files
	all     map[string][]byte // every source, rewritten where needed
	regions map[string][]offsetRegion
}

// planOffsetFields finds the fields to rewrite and renders the rewritten
// sources; nil when there are none. It runs right after type checking,
// before anything strips or prunes the syntax trees.
func (t *translator) planOffsetFields() *offsetRewrite {
	cands := map[*types.Var]*offsetCand{}
	var order []*offsetCand
	byStruct := map[*types.TypeName][]*offsetCand{}
	for fi, f := range t.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, sp := range gd.Specs {
				ts := sp.(*ast.TypeSpec)
				st, ok := ts.Type.(*ast.StructType)
				if !ok || ts.Assign.IsValid() || ts.TypeParams != nil {
					continue
				}
				obj, _ := t.info.Defs[ts.Name].(*types.TypeName)
				if obj == nil {
					continue
				}
				for _, fl := range st.Fields.List {
					if len(fl.Names) != 1 || fl.Tag != nil || fl.Names[0].IsExported() {
						continue
					}
					v, _ := t.info.Defs[fl.Names[0]].(*types.Var)
					if v == nil {
						continue
					}
					if _, ok := types.Unalias(v.Type()).(*types.Slice); !ok {
						continue
					}
					if offsetNameTaken(obj, v.Name()+"_lo") || offsetNameTaken(obj, v.Name()+"_hi") {
						continue
					}
					c := &offsetCand{obj: obj, f: v, field: fl, file: fi}
					cands[v] = c
					order = append(order, c)
					byStruct[obj] = append(byStruct[obj], c)
				}
			}
		}
	}
	if len(cands) == 0 {
		uses := map[int][]offsetUse{}
		t.planAliases(uses)
		t.planReturnSpills(uses)
		t.planIndexMaps(uses)
		// locals of shared types whose address is taken (sharedlocals.go)
		t.planSharedLocals(uses)
		t.planAssertTakes(uses)
		t.planOnce(uses)
		return t.renderRewrites(uses)
	}
	badStruct := func(obj *types.TypeName) {
		for _, c := range byStruct[obj] {
			c.bad = true
		}
	}
	// value receivers copy S
	for obj := range byStruct {
		n := obj.Type().(*types.Named)
		for i := 0; i < n.NumMethods(); i++ {
			if _, ptr := n.Method(i).Type().(*types.Signature).Recv().Type().(*types.Pointer); !ptr {
				badStruct(obj)
			}
		}
	}
	parent := map[ast.Node]ast.Node{}
	for _, f := range t.files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if len(stack) > 0 {
				parent[n] = stack[len(stack)-1]
			}
			stack = append(stack, n)
			return true
		})
	}
	// S held by value inside another type (an element, a field)
	seenTy := map[types.Type]bool{}
	checkTy := func(ty types.Type) {
		var walk func(ty types.Type, top bool)
		walk = func(ty types.Type, top bool) {
			if ty == nil || (!top && seenTy[ty]) {
				return
			}
			if !top {
				seenTy[ty] = true
			}
			switch u := types.Unalias(ty).(type) {
			case *types.Named:
				if !top && byStruct[u.Obj()] != nil {
					badStruct(u.Obj())
				}
				if !top {
					walk(u.Underlying(), true)
				}
			case *types.Struct:
				for i := 0; i < u.NumFields(); i++ {
					walk(u.Field(i).Type(), false)
				}
			case *types.Array:
				walk(u.Elem(), false)
			case *types.Slice:
				walk(u.Elem(), false)
			case *types.Map:
				walk(u.Key(), false)
				walk(u.Elem(), false)
			case *types.Chan:
				walk(u.Elem(), false)
			case *types.Tuple:
				for i := 0; i < u.Len(); i++ {
					walk(u.At(i).Type(), false)
				}
			}
		}
		walk(ty, true)
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if o := t.info.Defs[n]; o != nil {
					if tn, ok := o.(*types.TypeName); ok {
						if byStruct[tn] == nil {
							checkTy(tn.Type().Underlying())
						}
					} else {
						checkTy(o.Type())
					}
				}
			case ast.Expr:
				if tv, ok := t.info.Types[n]; ok {
					checkTy(tv.Type)
				}
			}
			return true
		})
	}
	up := func(n ast.Node) (ast.Node, ast.Node) {
		p := parent[n]
		for {
			pe, ok := p.(*ast.ParenExpr)
			if !ok {
				return n, p
			}
			n, p = pe, parent[pe]
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if nt, ok := types.Unalias(t.typeOf(n)).(*types.Named); ok && byStruct[nt.Obj()] != nil {
					for _, el := range n.Elts {
						kv, ok := el.(*ast.KeyValueExpr)
						if !ok {
							badStruct(nt.Obj()) // positional: every field listed
							break
						}
						if id, ok := kv.Key.(*ast.Ident); ok {
							if v, ok := t.info.Uses[id].(*types.Var); ok && cands[v] != nil {
								cands[v].bad = true // a literal setting f
							}
						}
					}
				}
			case *ast.SelectorExpr:
				sel := t.info.Selections[n]
				if sel == nil || sel.Kind() != types.FieldVal {
					return true
				}
				v, _ := sel.Obj().(*types.Var)
				c := cands[v]
				if c == nil {
					return true
				}
				if len(sel.Index()) != 1 || !t.offsetStable(n.X) {
					c.bad = true
					return true
				}
				t.offsetClassify(c, n, up)
			}
			if e, ok := n.(ast.Expr); ok {
				t.offsetCopy(e, byStruct, parent, up)
			}
			return true
		})
	}
	uses := map[int][]offsetUse{}
	for _, c := range order {
		if c.bad || c.g == nil || !c.store {
			continue
		}
		name := c.f.Name()
		uses[c.file] = append(uses[c.file], offsetUse{node: c.field, gen: func(r *offsetRender) string {
			// the declaration: f []T -> f_lo, f_hi int (comments kept)
			return name + "_lo, " + name + "_hi int"
		}})
		for _, u := range c.uses {
			fi := t.fileIndex(u.node.Pos())
			uses[fi] = append(uses[fi], u)
		}
	}
	// type aliases (aliases.go)
	t.planAliases(uses)
	// multi-value returns of other types (returnspill.go)
	t.planReturnSpills(uses)
	// maps of pointers into one slice as maps of indexes (indexmaps.go)
	t.planIndexMaps(uses)
	// locals of shared types whose address is taken (sharedlocals.go)
	t.planSharedLocals(uses)
	// type assertions moving out of call results (asserttake.go)
	t.planAssertTakes(uses)
	// one-time initialization of package-level variables (oncevars.go)
	t.planOnce(uses)
	return t.renderRewrites(uses)
}

// renderRewrites renders the rewritten sources of the files with uses;
// nil when there are none.
func (t *translator) renderRewrites(uses map[int][]offsetUse) *offsetRewrite {
	var rw *offsetRewrite
	for fi := range t.files {
		us := uses[fi]
		if len(us) == 0 {
			continue
		}
		if rw == nil {
			rw = &offsetRewrite{orig: map[string][]byte{}, srcs: map[string][]byte{}, regions: map[string][]offsetRegion{}}
		}
		r := &offsetRender{t: t, src: t.srcs[fi], base: t.fset.File(t.files[fi].Pos()).Base()}
		r.uses = us
		sort.SliceStable(r.uses, func(i, j int) bool {
			a, b := r.uses[i].node, r.uses[j].node
			if a.Pos() != b.Pos() {
				return a.Pos() < b.Pos()
			}
			return a.End() > b.End() // outer first
		})
		var out strings.Builder
		var regs []offsetRegion
		last := 0
		for _, i := range r.maximal(0, len(r.src)) {
			u := r.uses[i]
			lo, hi := r.off(u.node.Pos()), r.off(u.node.End())
			out.Write(r.src[last:lo])
			nlo := out.Len()
			out.WriteString(u.gen(r))
			regs = append(regs, offsetRegion{lo: lo, hi: hi, nlo: nlo, nhi: out.Len()})
			last = hi
		}
		out.Write(r.src[last:])
		name := t.names[fi]
		rw.orig[name] = t.srcs[fi]
		rw.srcs[name] = []byte(out.String())
		rw.regions[name] = regs
	}
	return rw
}

// offsetNameTaken reports whether S already has a field or method name.
func offsetNameTaken(obj *types.TypeName, name string) bool {
	o, _, _ := types.LookupFieldOrMethod(types.NewPointer(obj.Type()), true, obj.Pkg(), name)
	return o != nil
}

// offsetStable reports whether e names the same struct value each time
// it is evaluated, without effects: a variable, a field of one, a
// dereference.
func (t *translator) offsetStable(e ast.Expr) bool {
	switch x := unparen(e).(type) {
	case *ast.Ident:
		_, ok := t.info.Uses[x].(*types.Var)
		return ok
	case *ast.SelectorExpr:
		if sel := t.info.Selections[x]; sel != nil {
			return sel.Kind() == types.FieldVal && t.offsetStable(x.X)
		}
		_, ok := t.info.Uses[x.Sel].(*types.Var) // pkg.V
		return ok
	case *ast.StarExpr:
		return t.offsetStable(x.X)
	}
	return false
}

// offsetSame reports whether stable expressions a and b name the same
// value.
func (t *translator) offsetSame(a, b ast.Expr) bool {
	a, b = unparen(a), unparen(b)
	switch x := a.(type) {
	case *ast.Ident:
		y, ok := b.(*ast.Ident)
		return ok && t.info.Uses[x] != nil && t.info.Uses[x] == t.info.Uses[y]
	case *ast.SelectorExpr:
		y, ok := b.(*ast.SelectorExpr)
		if !ok || t.info.Uses[x.Sel] == nil || t.info.Uses[x.Sel] != t.info.Uses[y.Sel] {
			return false
		}
		if t.info.Selections[x] == nil {
			return t.info.Selections[y] == nil
		}
		return t.info.Selections[y] != nil && t.offsetSame(x.X, y.X)
	case *ast.StarExpr:
		y, ok := b.(*ast.StarExpr)
		return ok && t.offsetSame(x.X, y.X)
	}
	return false
}

// offsetCopy marks the struct bad when e is a copy of an existing S
// value: Go's copy of f keeps pointing into the original's array, an
// offset would follow the copy's.
func (t *translator) offsetCopy(e ast.Expr, byStruct map[*types.TypeName][]*offsetCand, parent map[ast.Node]ast.Node, up func(ast.Node) (ast.Node, ast.Node)) {
	tv, ok := t.info.Types[e]
	if !ok || !tv.IsValue() {
		return
	}
	nt, ok := types.Unalias(tv.Type).(*types.Named)
	if !ok || byStruct[nt.Obj()] == nil {
		return
	}
	switch x := e.(type) {
	case *ast.CompositeLit, *ast.ParenExpr:
		return // a new value; a parenthesized one is judged outside
	case *ast.CallExpr:
		if !t.info.Types[x.Fun].IsType() {
			return // a result: made by the callee
		}
	case *ast.Ident:
		if p, ok := parent[x].(*ast.SelectorExpr); ok && p.Sel == x {
			return // judged as the selector
		}
	}
	n, p := up(e)
	switch p := p.(type) {
	case *ast.SelectorExpr:
		if p.X == n {
			if sel := t.info.Selections[p]; sel != nil && sel.Kind() == types.FieldVal {
				return // s.x
			}
			if sel := t.info.Selections[p]; sel != nil && sel.Kind() == types.MethodVal {
				if _, ptr := sel.Obj().Type().(*types.Signature).Recv().Type().(*types.Pointer); ptr {
					return // s.M() with a pointer receiver: &s
				}
			}
		}
	case *ast.UnaryExpr:
		if p.Op == token.AND {
			return // &s
		}
	case *ast.AssignStmt:
		for _, l := range p.Lhs {
			if l == n {
				return // *p = S{...}: the right side is judged itself
			}
		}
	}
	for _, c := range byStruct[nt.Obj()] {
		c.bad = true
	}
}

// offsetClassify records the rewrite of one use s.f of candidate c, or
// marks c bad.
func (t *translator) offsetClassify(c *offsetCand, sel *ast.SelectorExpr, up func(ast.Node) (ast.Node, ast.Node)) {
	n, p := up(sel)
	x := sel.X
	name := c.f.Name()
	view := func(r *offsetRender) string {
		xs := r.node(x)
		return xs + "." + c.g.Name() + "[" + xs + "." + name + "_lo:" + xs + "." + name + "_hi]"
	}
	viewUse := offsetUse{node: sel, gen: view}
	switch p := p.(type) {
	case *ast.AssignStmt:
		if p.Tok != token.ASSIGN || len(p.Lhs) != 1 || len(p.Rhs) != 1 || p.Lhs[0] != n {
			c.bad = true
			return
		}
		t.offsetStore(c, p, sel)
		return
	case *ast.CallExpr:
		if p.Fun == n {
			c.bad = true
			return
		}
		if id, ok := unparen(p.Fun).(*ast.Ident); ok {
			if b, ok := t.info.Uses[id].(*types.Builtin); ok {
				switch b.Name() {
				case "len":
					c.uses = append(c.uses, offsetUse{node: p, gen: func(r *offsetRender) string {
						xs := r.node(x)
						return "(" + xs + "." + name + "_hi - " + xs + "." + name + "_lo)"
					}})
					return
				case "copy":
				case "append":
					if p.Args[0] == n || !p.Ellipsis.IsValid() {
						c.bad = true
						return
					}
				default:
					c.bad = true // cap, clear, ...
					return
				}
			}
		}
		c.uses = append(c.uses, viewUse)
		return
	case *ast.IndexExpr:
		if p.X == n {
			c.uses = append(c.uses, viewUse)
			return
		}
	case *ast.SliceExpr:
		if p.X == n && !p.Slice3 && p.High == nil {
			c.uses = append(c.uses, viewUse)
			return
		}
	case *ast.RangeStmt:
		if p.X == n {
			c.uses = append(c.uses, viewUse)
			return
		}
	}
	c.bad = true
}

// offsetStore classifies the store as = sel (s.f = rhs).
func (t *translator) offsetStore(c *offsetCand, as *ast.AssignStmt, sel *ast.SelectorExpr) {
	x := sel.X
	name := c.f.Name()
	rhs := unparen(as.Rhs[0])
	if id, ok := rhs.(*ast.Ident); ok {
		if _, isNil := t.info.Uses[id].(*types.Nil); isNil {
			c.uses = append(c.uses, offsetUse{node: as, gen: func(r *offsetRender) string {
				xs := r.node(x)
				return xs + "." + name + "_lo, " + xs + "." + name + "_hi = 0, 0"
			}})
			return
		}
	}
	se, ok := rhs.(*ast.SliceExpr)
	if !ok || se.Slice3 {
		c.bad = true
		return
	}
	base, ok := unparen(se.X).(*ast.SelectorExpr)
	if !ok || !t.offsetSame(base.X, x) {
		c.bad = true
		return
	}
	bsel := t.info.Selections[base]
	if bsel == nil || bsel.Kind() != types.FieldVal || len(bsel.Index()) != 1 {
		c.bad = true
		return
	}
	fv, _ := bsel.Obj().(*types.Var)
	if fv == c.f {
		// s.f = s.f[lo:]: the low offset moves, Go's check on the view
		if se.High != nil {
			c.bad = true
			return
		}
		c.uses = append(c.uses, offsetUse{node: as, gen: func(r *offsetRender) string {
			xs := r.node(x)
			lo := "0"
			if se.Low != nil {
				lo = r.node(se.Low)
			}
			return xs + "." + name + "_lo = " + xs + "." + name + "_hi - len(" + xs + "." + c.g.Name() + "[" + xs + "." + name + "_lo:" + xs + "." + name + "_hi][" + lo + ":])"
		}})
		return
	}
	if _, isArr := fv.Type().Underlying().(*types.Array); !isArr {
		c.bad = true
		return
	}
	if !t.fieldOf(c.obj, fv) || (c.g != nil && c.g != fv) {
		c.bad = true
		return
	}
	if se.Low != nil && !t.offsetPure(se.Low) {
		c.bad = true
		return
	}
	c.g, c.store = fv, true
	c.uses = append(c.uses, offsetUse{node: as, gen: func(r *offsetRender) string {
		xs := r.node(x)
		s := r.node(se)
		if se.Low == nil {
			return xs + "." + name + "_lo, " + xs + "." + name + "_hi = 0, len(" + s + ")"
		}
		lo := r.node(se.Low)
		switch unparen(se.Low).(type) {
		case *ast.Ident, *ast.BasicLit, *ast.SelectorExpr:
		default:
			lo = "(" + lo + ")"
		}
		return xs + "." + name + "_lo, " + xs + "." + name + "_hi = " + lo + ", " + lo + "+len(" + s + ")"
	}})
}

// fieldOf reports whether v is a field of struct obj.
func (t *translator) fieldOf(obj *types.TypeName, v *types.Var) bool {
	st := obj.Type().Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i) == v {
			return true
		}
	}
	return false
}

// offsetPure reports whether e can be evaluated twice: no calls but
// len, cap and conversions, no receives, no indexing.
func (t *translator) offsetPure(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BasicLit:
		return true
	case *ast.Ident:
		return true
	case *ast.ParenExpr:
		return t.offsetPure(x.X)
	case *ast.SelectorExpr:
		if sel := t.info.Selections[x]; sel != nil {
			return sel.Kind() == types.FieldVal && t.offsetPure(x.X)
		}
		return true // pkg.Name
	case *ast.UnaryExpr:
		return x.Op != token.ARROW && x.Op != token.AND && t.offsetPure(x.X)
	case *ast.BinaryExpr:
		return t.offsetPure(x.X) && t.offsetPure(x.Y)
	case *ast.CallExpr:
		if len(x.Args) != 1 {
			return false
		}
		if t.info.Types[x.Fun].IsType() {
			return t.offsetPure(x.Args[0])
		}
		if id, ok := unparen(x.Fun).(*ast.Ident); ok {
			if b, ok := t.info.Uses[id].(*types.Builtin); ok && (b.Name() == "len" || b.Name() == "cap") {
				return t.offsetPure(x.Args[0])
			}
		}
	}
	return false
}

// offsetRender renders a file's text with the rewrites applied.
type offsetRender struct {
	t    *translator
	src  []byte
	base int
	uses []offsetUse // by position, outer first
}

func (r *offsetRender) off(p token.Pos) int { return int(p) - r.base }

// maximal returns the indices of the uses inside [lo, hi) not inside
// another such use, in order.
func (r *offsetRender) maximal(lo, hi int) []int {
	var out []int
	end := lo
	for i, u := range r.uses {
		ulo, uhi := r.off(u.node.Pos()), r.off(u.node.End())
		if ulo < end || ulo < lo || uhi > hi {
			continue
		}
		out = append(out, i)
		end = uhi
	}
	return out
}

// text renders the source between two positions.
func (r *offsetRender) text(from, to token.Pos) string {
	lo, hi := r.off(from), r.off(to)
	var b strings.Builder
	last := lo
	for _, i := range r.maximal(lo, hi) {
		u := r.uses[i]
		b.Write(r.src[last:r.off(u.node.Pos())])
		b.WriteString(u.gen(r))
		last = r.off(u.node.End())
	}
	b.Write(r.src[last:hi])
	return b.String()
}

// node renders the source of n (a part of a rewritten node).
func (r *offsetRender) node(n ast.Node) string { return r.text(n.Pos(), n.End()) }

// mapOffset maps an offset of the rewritten source to the original's:
// inside a region, its start (inserted text).
func mapOffset(regs []offsetRegion, off int) (int, bool) {
	delta := 0
	for _, g := range regs {
		if off < g.nlo {
			break
		}
		if off < g.nhi {
			return g.lo, true
		}
		delta = g.hi - g.nhi
	}
	return off + delta, false
}

// remap maps the result's positions and lowered files back to the
// original sources.
func (rw *offsetRewrite) remap(res *Result) {
	if res == nil {
		return
	}
	pos := func(ds []Diag) {
		for i := range ds {
			p := &ds[i].Pos
			regs, ok := rw.regions[p.Filename]
			if !ok || !p.IsValid() {
				continue
			}
			o, _ := mapOffset(regs, p.Offset)
			p.Offset = o
			p.Line, p.Column = lineCol(rw.orig[p.Filename], o)
		}
	}
	pos(res.Errors)
	pos(res.Warnings)
	pos(res.Divergences)
	for _, l := range res.Lowered {
		regs, ok := rw.regions[l.GoFile]
		if !ok {
			continue
		}
		var segs []seg
		for _, s := range l.r.segs {
			if s.inserted {
				s.in, _ = mapOffset(regs, s.in)
				segs = append(segs, s)
				continue
			}
			// split copied text at the regions
			out, in, n := s.out, s.in, s.n
			for n > 0 {
				k := n
				o, inside := mapOffset(regs, in)
				for _, g := range regs {
					if in < g.nlo && in+k > g.nlo {
						k = g.nlo - in
					}
					if in >= g.nlo && in < g.nhi && in+k > g.nhi {
						k = g.nhi - in
					}
				}
				segs = append(segs, seg{out: out, in: o, n: k, inserted: inside})
				out, in, n = out+k, in+k, n-k
			}
		}
		l.r.segs = segs
		l.goSrc = rw.orig[l.GoFile]
	}
}
