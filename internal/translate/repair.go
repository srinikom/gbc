package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"
)

// repair applies the fixes that keep the program's meaning (exact
// clones; inexact ones with -clone) for the GBC diagnostics; it reports
// whether anything changed.
func (t *translator) repair(outs []*rendered, ds []gbcDiag) bool {
	changed := false
	// "cannot move out of" diagnostics of one place at one position are
	// one move: GBC reports a move of c[0] out of a reference that also
	// lends c[1] twice ("because it is borrowed", "which is behind a
	// reference"), and the second must not pick the next matching place
	// (the lent c[1]) once the first is cloned. Two places moved at one
	// position (pair := [2]V{vs[0], vs[1]}) take one round each.
	moveOuts := map[string]bool{}
	for _, d := range ds {
		if t.narrowFor(outs, d) {
			changed = true // a named lifetime on fewer parameters (0025)
			continue
		}
		if t.mutSubRepair(t.goPos(outs, d.file, d.off), d.msg) {
			changed = true // lo := mut(xs[a:b]), or split (splits.go)
			continue
		}
		if t.ownerSplitRepair(t.goPos(outs, d.file, d.off), d.msg) {
			changed = true // x = x[a:b] / x, y = f(x, y): owner and view (ownersplit.go)
			continue
		}
		if t.slogFormRepair(t.goPos(outs, d.file, d.off), d.msg) {
			changed = true // slog's borrowing handlers (slogforms.go)
			continue
		}
		if t.lockedHandlerRepair(t.goPos(outs, d.file, d.off), d.msg) {
			changed = true // http.LockedHandlerFunc (lockedhandlers.go)
			continue
		}
		if t.callbackRepair(t.goPos(outs, d.file, d.off), d.msg) {
			changed = true
			continue
		}
		if t.copyableRepair(t.goPos(outs, d.file, d.off), d.msg) {
			changed = true // any -> copyable (constraints.go)
			continue
		}
		if strings.HasPrefix(d.msg, "append(dst, ") && strings.Contains(d.msg, "copies the elements") {
			// append(dst, src...) of elements whose copy is exact:
			// append(dst, clone(src)...) (0066 decision 2)
			if a := t.spreadArgAt(t.goPos(outs, d.file, d.off)); a != nil && !t.clones[a] {
				if st, ok := t.typeOf(a).Underlying().(*types.Slice); ok && t.exactClone(st.Elem()) {
					t.clones[a] = true
					changed = true
				}
			}
			continue
		}
		var e ast.Expr
		capMove := false
		switch {
		case movedRe.MatchString(d.msg):
			name := movedRe.FindStringSubmatch(d.msg)[1]
			if len(d.notes) == 0 || t.moveSite(t.goPos(outs, d.notes[0].file, d.notes[0].off)) {
				continue // //gbc:move: the move stands, the use is an error
			}
			e = t.findPlace(t.goPos(outs, d.notes[0].file, d.notes[0].off), name)
			if e != nil && t.clones[e] && t.procAttrFile(e) {
				// Files: []*os.File{nil, w, w}: the note maps to the
				// first w, already duplicated; the move is a later one
				e = t.nextProcAttrFile(e)
			}
		case strings.HasPrefix(d.msg, "cannot move out of"):
			pos := t.goPos(outs, d.file, d.off)
			if t.moveSite(pos) {
				continue // //gbc:move: the move stands, moving out is an error
			}
			e = t.outermostPlaceAt(pos)
			palette := false
			if m := globalOutRe.FindStringSubmatch(d.msg); m != nil {
				// a palette global (0081 decision 5): the place named
				if g := t.matchPlace(pos, m[1]); g != nil && t.paletteGlobal(g) {
					e, palette = g, true
				}
			}
			if m := moveOutRe.FindStringSubmatch(d.msg); m != nil && m[1] != "temporary" && !palette {
				key := fmt.Sprintf("%d %s", pos, m[1])
				if moveOuts[key] {
					continue
				}
				moveOuts[key] = true
				if e == nil || !placeMatches(t.srcOf(e), m[1]) && !t.guardedPlace(e, m[1]) {
					e = t.matchPlace(pos, m[1])
				}
			}
		case strings.HasPrefix(d.msg, "cannot move captured variable"):
			// a value read out of a captured variable in a borrowing
			// closure (an rc field: for e := lst.head): the same exact
			// clone as outside a closure
			pos := t.goPos(outs, d.file, d.off)
			if t.moveSite(pos) {
				continue // //gbc:move: the move stands, moving out is an error
			}
			e = t.outermostPlaceAt(pos)
			if m := capMoveRe.FindStringSubmatch(d.msg); m != nil && (e == nil || !placeMatches(t.srcOf(e), m[1])) {
				// the diagnostic is at the statement (use(db)): the
				// variable it names
				e = t.matchPlace(pos, m[1])
			}
			capMove = true
		case strings.HasPrefix(d.msg, "cannot copy value of non-copyable type"):
			e = t.outermostPlaceAt(t.goPos(outs, d.file, d.off))
		case refAsValue(d.msg):
			// a borrowed result used where Go copies the value (the
			// T of x.(T) on context.Context.Value's ref[any]): copy it
			// when the copy is exact
			e = t.outermostPlaceAt(t.goPos(outs, d.file, d.off))
			if e == nil || t.clones[e] {
				continue
			}
			if ty := t.typeOf(e); isCopy(ty) || t.exactClone(ty) {
				t.clones[e] = true
				changed = true
			}
			continue
		case strings.Contains(d.msg, "an owned interface value cannot be made from a reference"):
			// reflect.ValueOf(x) unwrapped into a setter's owned any
			// (reflectmut.go): Go copies x into the Value; copy it when
			// the copy is exact
			e = t.outermostPlaceAt(t.goPos(outs, d.file, d.off))
			if e == nil || t.clones[e] || !t.reflOwnedArg(e) {
				continue
			}
			if ty := t.typeOf(e); isCopy(ty) || t.exactClone(ty) {
				t.clones[e] = true
				changed = true
			}
			continue
		case appendViewRe.MatchString(d.msg):
			// append to a local defined by a sub-slice (part :=
			// s[a:b]; part = append(part, v)): copied at its definition
			// where //gbc:clone (or -clone) allows it
			v := t.localNamed(t.goPos(outs, d.file, d.off), appendViewRe.FindStringSubmatch(d.msg)[1])
			if v == nil {
				continue
			}
			se := t.subSliceDefinition(v)
			if se == nil || t.clones[se] {
				continue
			}
			ok, warn := t.cloneOK(se.Pos())
			if !ok {
				continue
			}
			if warn {
				t.warnf(se.Pos(), "-clone: %s is copied here (Go shares the elements; the copies differ if either is modified afterwards)", t.srcOf(se))
			}
			t.clones[se] = true
			changed = true
			continue
		case viewRe.MatchString(d.msg):
			// a sub-slice used as an owned slice: "x = x[a:b]" re-slices
			// a slice it replaces, so a copy is exact
			se := t.sliceExprAt(t.goPos(outs, d.file, d.off))
			if se == nil {
				// a view (a local defined by a sub-slice, say) stored
				// into a //gbc:clone field: copied (clonefields.go)
				if e := t.cloneStoreAt(t.goPos(outs, d.file, d.off)); e != nil && !t.clones[e] {
					t.clones[e] = true
					t.storeClones[e] = true
					changed = true
				}
				continue
			}
			if t.clones[se] {
				continue
			}
			if t.truncRepair(se) {
				// s = s[:hi] / return s[:hi] of owning elements: a
				// truncation (sliceops.go, 0072 decision 12)
				changed = true
				continue
			}
			if st, ok := t.typeOf(se).Underlying().(*types.Slice); ok && t.selfReslice(se) && !t.exactClone(st.Elem()) {
				if tp, ok := st.Elem().(*types.TypeParam); ok && t.resizeForm(se) {
					// x = x[:hi] of a []T: an in-place resize of elements
					// that own nothing (0066 decision 1, 0072 decision
					// 8), so T is inferred copyable (T's clone is not
					// available in user code)
					if t.markCopyable(tp) {
						changed = true
					}
					continue
				}
			}
			if !t.selfReslice(se) {
				ok, warn := t.cloneOK(se.Pos())
				if !ok {
					continue
				}
				if warn {
					t.warnf(se.Pos(), "-clone: %s is copied here (Go shares the elements; the copies differ if either is modified afterwards)", t.srcOf(se))
				}
			}
			t.clones[se] = true
			changed = true
			continue
		default:
			continue
		}
		if id, ok := e.(*ast.Ident); ok && t.arcLocals[t.varOf(id)] {
			// &wg of a WaitGroup shared through an arc handle is the
			// handle (countingwg.go): clone it there
			if u, ok := t.parent[id].(*ast.UnaryExpr); ok && u.Op == token.AND {
				e = u
			}
		}
		if e == nil || t.clones[e] || t.takes[e] {
			continue
		}
		if takeable(e) && t.takeSite(e.Pos()) {
			t.takes[e] = true // //gbc:take (takesites.go)
			changed = true
			continue
		}
		if capMove && t.putBackCapture(e) {
			t.takes[e] = true // x = wrap(x) in a closure: taken and put back (puttake.go)
			changed = true
			continue
		}
		if t.deletedNext(e) {
			t.takes[e] = true // v := s[i]; s = append(s[:i], s[i+1:]...) (sliceops.go)
			changed = true
			continue
		}
		ty := t.typeOf(e)
		if id, ok := e.(*ast.Ident); ok && t.arcLocals[t.varOf(id)] {
			ty = types.NewPointer(ty) // the arc handle a goroutine literal captures
		}
		if tp, ok := ty.(*types.TypeParam); ok && t.markCopyable(tp) {
			changed = true // a moved or moved-out value of type T: any -> copyable
			continue
		}
		if isCopy(ty) {
			continue
		}
		if t.opts.RC && t.rcElem(ty) == nil && t.markRC(ty, e.Pos()) {
			changed = true
			continue
		}
		if g, name := t.goCapture(e); g != nil && timerChanOnly(t, g, name, ty) && t.timePkgName(g.Pos()) != "" {
			// a goroutine that only receives from a *time.Timer's or
			// *time.Ticker's C gets its own handle of the channel (0035)
			decl := name + " := struct{ C <-chan " + t.timePkgName(g.Pos()) + ".Time }{clone(" + name + ".C)}"
			dup := false
			for _, n := range t.goClones[g] {
				dup = dup || n == decl
			}
			if !dup {
				t.goClones[g] = append(t.goClones[g], decl)
				changed = true
			}
			continue
		}
		if !t.exactClone(ty) && !t.paletteGlobal(e) && !t.procAttrFile(e) {
			ok, warn := t.cloneOK(e.Pos())
			if !ok {
				continue
			}
			if warn {
				t.warnf(e.Pos(), "-clone: %s is copied here (Go shares it; the copies differ if either is modified afterwards)", t.srcOf(e))
			}
		}
		if g, name := t.goCapture(e); g != nil {
			dup := false
			for _, n := range t.goClones[g] {
				dup = dup || n == name
			}
			if !dup {
				t.goClones[g] = append(t.goClones[g], name)
				changed = true
			}
			continue
		}
		t.clones[e] = true
		changed = true
	}
	return changed
}

// findPlace finds the first expression at or after pos (within the
// statement containing pos) whose source text is name.
func (t *translator) findPlace(pos token.Pos, name string) ast.Expr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var best ast.Expr
	limit := token.NoPos
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if s, ok := n.(ast.Stmt); ok && s.Pos() <= pos && pos < s.End() {
			if _, blk := s.(*ast.BlockStmt); !blk {
				limit = s.End()
			}
		}
		return true
	})
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok || e.Pos() < pos || (limit.IsValid() && e.End() > limit) {
			return n != nil
		}
		switch e.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
		default:
			return true
		}
		if t.srcOf(e) != name && strings.ReplaceAll(t.srcOf(e), " ", "") != name {
			return true
		}
		if id, ok := e.(*ast.Ident); ok {
			v, isVar := t.info.Uses[id].(*types.Var)
			if !isVar || v.IsField() {
				// a field name (the key of S{ch: ch}) is not the
				// moved variable (M71)
				return true
			}
		}
		if best == nil || e.Pos() < best.Pos() || e.Pos() == best.Pos() && e.End() > best.End() {
			best = e
		}
		return true
	})
	return best
}

// outermostPlaceAt returns the largest place expression starting at pos.
func (t *translator) outermostPlaceAt(pos token.Pos) ast.Expr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var best ast.Expr
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok || e.Pos() != pos {
			return n != nil
		}
		if id, ok := e.(*ast.Ident); ok {
			if _, isType := t.info.Uses[id].(*types.TypeName); isType {
				// the type of a composite literal (T{f: g} with g
				// moved out of, M75): not a place
				return true
			}
		}
		switch e.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
			if best == nil || e.End() > best.End() {
				best = e
			}
		}
		return true
	})
	return best
}

// (a named slice type too: *h = (*h)[:n] of a type IntHeap []int, M70)
var viewRe = regexp.MustCompile(`^cannot use .* \(type (mut)?view\[.*\]\) as type (\[\]|[A-Za-z_][\w.]*( |$))`)

// appendViewRe: GBC's error for append to a view variable.
var appendViewRe = regexp.MustCompile(`^cannot append to a view: (\w+) borrows`)

// sliceExprAt returns the slice expression starting at pos.
func (t *translator) sliceExprAt(pos token.Pos) *ast.SliceExpr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var best *ast.SliceExpr
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if se, ok := n.(*ast.SliceExpr); ok && se.Pos() == pos && (best == nil || se.End() > best.End()) {
			best = se
		}
		return n == nil || n.Pos() <= pos && pos < n.End()
	})
	return best
}

// selfReslice reports "x = x[a:b]" (the old slice is replaced, so no
// alias of it survives the assignment).
func (t *translator) selfReslice(se *ast.SliceExpr) bool {
	as, ok := t.parent[se].(*ast.AssignStmt)
	if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 || as.Rhs[0] != ast.Expr(se) {
		return false
	}
	return t.srcOf(unparen(as.Lhs[0])) == t.srcOf(unparen(se.X))
}

// timerChanOnly reports whether ty is *time.Timer or *time.Ticker and
// goroutine literal g uses the captured variable name only as name.C.
func timerChanOnly(t *translator, g *ast.GoStmt, name string, ty types.Type) bool {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "time" || (n.Obj().Name() != "Timer" && n.Obj().Name() != "Ticker") {
		return false
	}
	only := true
	ast.Inspect(g.Call.Fun, func(x ast.Node) bool {
		id, ok := x.(*ast.Ident)
		if !ok || id.Name != name {
			return true
		}
		if se, ok := t.parent[ast.Node(id)].(*ast.SelectorExpr); !ok || se.X != ast.Expr(id) || se.Sel.Name != "C" {
			only = false
		}
		return true
	})
	return only
}

// timePkgName is the name the file containing pos imports "time" as
// ("" if it does not import it).
func (t *translator) timePkgName(pos token.Pos) string {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return ""
	}
	for _, im := range t.files[fi].Imports {
		if im.Path.Value != `"time"` {
			continue
		}
		if im.Name != nil {
			if im.Name.Name == "_" || im.Name.Name == "." {
				return ""
			}
			return im.Name.Name
		}
		return "time"
	}
	return ""
}

var refAsValueRe = regexp.MustCompile(`^cannot use \S+ \(type ref\[(.+)\]\) as type (.+?) in `)

// refAsValue reports "cannot use x (type ref[T]) as type T in ...".
func refAsValue(msg string) bool {
	m := refAsValueRe.FindStringSubmatch(msg)
	return m != nil && m[1] == m[2]
}

// goCapture reports whether e is a variable captured by a goroutine
// literal (go func() { ... e ... }()) from an enclosing scope; the
// goroutine is then given its own clone: { e := clone(e); go ... }.
func (t *translator) goCapture(e ast.Expr) (*ast.GoStmt, string) {
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil, ""
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil {
		return nil, ""
	}
	for n := t.parent[ast.Node(id)]; n != nil; n = t.parent[n] {
		if fl, ok := n.(*ast.FuncLit); ok {
			if call, ok := t.parent[fl].(*ast.CallExpr); ok && call.Fun == ast.Expr(fl) {
				// not one rewritten to wg.Go(func() {...}) (patterns.go):
				// that closure borrows its captures until wg.Wait, so a
				// copy declared before it would not live long enough;
				// a use moving a capture is copied there instead
				if g, ok := t.parent[call].(*ast.GoStmt); ok && !(fl.Pos() <= v.Pos() && v.Pos() < fl.End()) && !t.isWGGo(call) {
					return g, id.Name
				}
			}
		}
		if _, ok := n.(*ast.FuncDecl); ok {
			break
		}
	}
	return nil, ""
}

var derefRe = regexp.MustCompile(`\(\*(\w+)\)`)

var capMoveRe = regexp.MustCompile(`^cannot move captured variable (\S+) out of`)

var globalOutRe = regexp.MustCompile(`^cannot move out of package-level variable (\S+?) `)

var moveOutRe = regexp.MustCompile(`^cannot move out of (?:element |map entry |field )?(\S+?)(?:,| of | because|;|:|$)`)

// placeMatches compares a source expression with a place name from a GBC
// diagnostic, where "_" stands for any index.
func placeMatches(src, name string) bool {
	src = strings.ReplaceAll(src, " ", "")
	name = derefRe.ReplaceAllString(name, "$1") // (*x): a borrowed variable in the output
	pat := regexp.QuoteMeta(name)
	pat = strings.ReplaceAll(pat, `\[_\]`, `\[.+?\]`)
	if ok, _ := regexp.MatchString("^"+pat+"$", src); ok {
		return true
	}
	// promoted fields: the output names l.Item.Name for the Go l.Name
	sp, np := strings.Split(src, "."), strings.Split(name, ".")
	if len(sp) < 2 || len(np) <= len(sp) || sp[0] != np[0] || sp[len(sp)-1] != np[len(np)-1] {
		return false
	}
	j := 0
	for _, p := range np {
		if j < len(sp) && p == sp[j] {
			j++
		}
	}
	return j == len(sp)
}

// matchPlace finds a place expression matching name in the statement
// containing pos.
func (t *translator) matchPlace(pos token.Pos, name string) ast.Expr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var stmt ast.Node
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if n == nil || !(n.Pos() <= pos && pos < n.End()) {
			return false
		}
		if s, ok := n.(ast.Stmt); ok {
			if _, blk := s.(*ast.BlockStmt); !blk {
				stmt = s
			}
		}
		return true
	})
	if stmt == nil {
		return nil
	}
	// a place not cloned yet first: the statement may move two
	// (pair := [2]V{vs[0], vs[1]}, both reported at the literal; 0066
	// decision 8)
	var best, fresh ast.Expr
	ast.Inspect(stmt, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
			ex := e.(ast.Expr)
			if placeMatches(t.srcOf(ex), name) || t.guardedPlace(ex, name) {
				if best == nil || ex.Pos() >= pos && best.Pos() < pos {
					best = ex
				}
				if !t.clones[ex] && (fresh == nil || ex.Pos() >= pos && fresh.Pos() < pos) {
					fresh = ex
				}
			}
		}
		return true
	})
	if fresh != nil {
		return fresh
	}
	return best
}

// guardedPlace reports whether Go place e (x.f, f guarded by a mutex)
// is GBC's place name, which names the field through the lock guard
// the mutex rewrite introduced (_g.f, mutex.go): //gbc:clone and
// //gbc:take apply to it (0063 decision 4).
func (t *translator) guardedPlace(e ast.Expr, name string) bool {
	if ix, ok := e.(*ast.IndexExpr); ok && strings.HasSuffix(name, "]") {
		// an element of a guarded slice (p.free[n-1], GBC's _g.free[_];
		// M80 T4)
		if i := strings.LastIndex(name, "["); i > 0 {
			return t.guardedPlace(ix.X, name[:i])
		}
	}
	if id, ok := e.(*ast.Ident); ok {
		// a guarded package-level variable: _g.v, or *_g when the
		// mutex guards only it (mutex.go)
		v, _ := t.info.Uses[id].(*types.Var)
		p := t.guardedBy[v]
		if v == nil || p == nil || p.kind == muField {
			return false
		}
		if p.tname == "" {
			return strings.HasPrefix(name, "*") && !strings.ContainsAny(name[1:], ".[")
		}
		i := strings.LastIndex(name, ".")
		return i > 0 && name[i+1:] == id.Name && !strings.ContainsAny(name[:i], ".[")
	}
	se, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fv, _ := t.info.Uses[se.Sel].(*types.Var)
	if fv != nil && t.guardedBy[fv] != nil {
		i := strings.LastIndex(name, ".")
		return i > 0 && name[i+1:] == se.Sel.Name
	}
	// a field nested in a guarded field (r.s.rerr with r.s guarded,
	// GBC's _g.s.rerr; 0066 decision 8): the paths below the root agree
	for x := ast.Expr(se); ; {
		if id, ok := unparen(x).(*ast.Ident); ok {
			// a field of a guarded package-level variable (res.name with
			// res guarded: GBC's _g.res.name, or (*_g).name when the
			// mutex guards only res)
			v, _ := t.info.Uses[id].(*types.Var)
			p := t.guardedBy[v]
			if v == nil || p == nil || p.kind == muField {
				return false
			}
			src := t.srcOf(e)
			i, j := strings.Index(src, "."), strings.Index(name, ".")
			if i < 0 || j < 0 {
				return false
			}
			if p.tname != "" {
				return name[j+1:] == src && !strings.ContainsAny(name[:j], "[(*")
			}
			return src[i:] == name[j:] && strings.Contains(name[:j], "_g")
		}
		xs, ok := unparen(x).(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if v, _ := t.info.Uses[xs.Sel].(*types.Var); v != nil && t.guardedBy[v] != nil {
			break
		}
		x = xs.X
	}
	src := t.srcOf(e)
	i, j := strings.Index(src, "."), strings.Index(name, ".")
	return i > 0 && j > 0 && src[i:] == name[j:]
}

// spreadArgAt returns the spread argument src of append(dst, src...)
// starting at pos, or nil.
func (t *translator) spreadArgAt(pos token.Pos) ast.Expr {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var arg ast.Expr
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && c.Ellipsis.IsValid() && len(c.Args) == 2 && c.Args[1].Pos() == pos {
			if id, ok := unparen(c.Fun).(*ast.Ident); ok && id.Name == "append" {
				arg = c.Args[1]
			}
		}
		return n == nil || n.Pos() <= pos && pos < n.End()
	})
	return arg
}

// resizeForm: x[:hi] or x[0:hi] (0066 decision 1's in-place resize).
func (t *translator) resizeForm(se *ast.SliceExpr) bool {
	if se.Slice3 || se.High == nil {
		return false
	}
	if se.Low != nil {
		tv, ok := t.info.Types[se.Low]
		return ok && tv.Value != nil && tv.Value.String() == "0"
	}
	return true
}

// paletteGlobal reports whether e names a package-level variable of
// image/color or image/color/palette (the predefined models and colors,
// Plan9, WebSafe): moving one is a copy (docs/design/0081-image.md
// decisions 3 and 5: the models are empty structs; NewPaletted owns its
// palette, and the read-only global is cloned where Go shares it).
func (t *translator) paletteGlobal(e ast.Expr) bool {
	var id *ast.Ident
	x := unparen(e)
	if c, ok := x.(*ast.CallExpr); ok && len(c.Args) == 1 && t.info.Types[c.Fun].IsType() {
		x = unparen(c.Args[0]) // color.Palette(palette.Plan9)
	}
	switch x := x.(type) {
	case *ast.SelectorExpr:
		id = x.Sel
	case *ast.Ident:
		id = x
	default:
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v != nil && v.Pkg() != nil && t.local(v.Pkg()) && v.Parent() == v.Pkg().Scope() && t.modelFuncGlobal(v) {
		return true // a model of a static function value (M82 T4): a copy is exact
	}
	if t.stdFileGlobal(e) {
		// the standard files: GBC never closes them, so another handle
		// is exact (os.CopyStdFile; docs/design/0078-os-net-http-slog-
		// coverage.md decision 6: slog.NewTextHandler(os.Stdout, nil)
		// owns its writer)
		return true
	}
	return v != nil && v.Pkg() != nil && (v.Pkg().Path() == "image/color/palette" || v.Pkg().Path() == "image/color") && v.Parent() == v.Pkg().Scope()
}

// procAttrFile reports whether e is a *os.File element of the Files of
// an os.ProcAttr literal (&os.ProcAttr{Files: []*os.File{nil, w, w}}):
// StartProcess only gives the child the descriptor, so a file the
// program uses again is given as a duplicate, os.DupFile(&*w) (M99 T13,
// docs/design/0078-os-net-http-slog-coverage.md decision 15).
func (t *translator) procAttrFile(e ast.Expr) bool {
	if !isNamedPtr(t.typeOf(e), "os", "File") {
		return false
	}
	cl, ok := t.parent[e].(*ast.CompositeLit)
	if !ok {
		return false
	}
	kv, ok := t.parent[cl].(*ast.KeyValueExpr)
	if !ok || kv.Value != cl {
		return false
	}
	if k, ok := kv.Key.(*ast.Ident); !ok || k.Name != "Files" {
		return false
	}
	pl, ok := t.parent[kv].(*ast.CompositeLit)
	if !ok {
		return false
	}
	n, ok := t.typeOf(pl).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "os" && n.Obj().Name() == "ProcAttr"
}

// nextProcAttrFile returns the next element of e's Files literal that
// has e's text and is not duplicated yet, or e.
func (t *translator) nextProcAttrFile(e ast.Expr) ast.Expr {
	cl := t.parent[e].(*ast.CompositeLit)
	seen := false
	for _, x := range cl.Elts {
		if x == e {
			seen = true
		} else if seen && !t.clones[x] && t.srcOf(x) == t.srcOf(e) {
			return x
		}
	}
	return e
}

// isNamedPtr reports whether ty is *pkg.name.
func isNamedPtr(ty types.Type, pkg, name string) bool {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == pkg && n.Obj().Name() == name
}

// stdFileGlobal reports whether e names os.Stdin, os.Stdout or
// os.Stderr.
func (t *translator) stdFileGlobal(e ast.Expr) bool {
	se, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	v, _ := t.info.Uses[se.Sel].(*types.Var)
	return v != nil && v.Pkg() != nil && v.Pkg().Path() == "os" && v.Parent() == v.Pkg().Scope() && (v.Name() == "Stdin" || v.Name() == "Stdout" || v.Name() == "Stderr")
}

// modelFuncGlobal reports whether the package-level variable v of the
// program is initialized by color.ModelFunc(f): its value is a model
// holding a static function value, which GBC copies exactly
// (docs/design/0081-image.md, "Amends 0013 and 0048").
func (t *translator) modelFuncGlobal(v *types.Var) bool {
	for _, f := range t.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, sp := range gd.Specs {
				vs, ok := sp.(*ast.ValueSpec)
				if !ok || len(vs.Values) != len(vs.Names) {
					continue
				}
				for i, n := range vs.Names {
					if t.info.Defs[n] != v {
						continue
					}
					call, ok := unparen(vs.Values[i]).(*ast.CallExpr)
					if !ok {
						return false
					}
					fn := t.calleeFunc(call)
					return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "image/color" && fn.Name() == "ModelFunc"
				}
			}
		}
	}
	return false
}
