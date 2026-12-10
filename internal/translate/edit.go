package translate

import (
	"sort"
	"strings"
)

// Source edits (docs/design/0016-translator.md). The translator never
// reprints the Go AST: it records insertions and replacements at byte
// offsets of the original file, so comments and layout survive, and every
// byte of the output maps back to an offset of the input (for reporting
// GBC diagnostics at Go positions).

type editKind int

const (
	insPrefix editKind = iota // text before a node (wrapping opens)
	insSuffix                 // text after a node (wrapping closes)
	replace                   // replace [off, end)
	hoist                     // move [off, end) into a temporary declared at stmt
)

type edit struct {
	kind     editKind
	off, end int
	text     string
	key      int       // ordering among edits at the same offset
	stmt     int       // hoist: offset of the statement the temporary precedes
	skey     int       // hoist: key of the declaration at stmt (0: before the statement)
	decl     string    // hoist: the declared names when not text ("t, ok" for errors.As)
	seq      int       // insertion order (stable tiebreak)
	pre      *rendered // prerendered insertion (hoisted declarations)
	// copy: an insertion of src[clo:chi) rendered with the edits inside
	// it, between text and post
	copy     bool
	clo, chi int
	post     string
	// owns: the copy renders the hoisted declarations and copies anchored
	// inside [clo, chi) (0043 decision 1); they leave the top level
	owns  bool
	ownAt int // owns: the anchor key at clo whose declarations it renders (0: none)
	// moved: a deletion of text an owning copy renders elsewhere; copies
	// ignore it
	moved bool
	// order: a hoist for the order of calls (callorder.go), dropped
	// when a larger replacement or a non-owning copy takes its text
	order bool
}

// Wrapping levels: at one node, higher levels wrap lower ones.
const (
	lvDeref = iota + 1
	lvAdapt
	lvClone
)

type editor struct {
	src   []byte
	edits []edit
	seq   int
}

func (e *editor) add(x edit) {
	e.seq++
	x.seq = e.seq
	e.edits = append(e.edits, x)
}

// wrap surrounds src[off:end) with pre and post.
func (e *editor) wrap(off, end int, pre, post string, level int) {
	k := (end-off)*8 + level
	if pre != "" {
		e.add(edit{kind: insPrefix, off: off, end: off, text: pre, key: k})
	}
	if post != "" {
		e.add(edit{kind: insSuffix, off: end, end: end, text: post, key: k})
	}
}

// insertStmt inserts text before the statement starting at off (outside
// every wrapping that starts there).
func (e *editor) insertStmt(off int, text string) {
	e.add(edit{kind: insPrefix, off: off, end: off, text: text, key: 1 << 40})
}

func (e *editor) replace(off, end int, text string) {
	e.add(edit{kind: replace, off: off, end: end, text: text, key: (end-off)*8 + lvAdapt - 1})
}

// insertCopy inserts pre + (src[lo:hi) with its edits) + post before the
// statement at off, like insertStmt.
func (e *editor) insertCopy(off int, pre string, lo, hi int, post string) {
	e.add(edit{kind: insPrefix, off: off, end: off, text: pre, key: 1 << 40, copy: true, clo: lo, chi: hi, post: post})
}

// insertKey inserts text at off with an explicit ordering key.
func (e *editor) insertKey(off, key int, text string) {
	e.add(edit{kind: insPrefix, off: off, end: off, text: text, key: key})
}

// suffixKey inserts closing text at off with an explicit ordering key
// (lower keys close first).
func (e *editor) suffixKey(off, key int, text string) {
	e.add(edit{kind: insSuffix, off: off, end: off, text: text, key: key})
}

// insertCopyAt is insertCopy with an explicit key; with owns, the copy
// also renders the hoisted declarations and copies anchored in [lo, hi).
func (e *editor) insertCopyAt(off, key int, pre string, lo, hi int, post string, owns bool, ownAt int) {
	e.add(edit{kind: insPrefix, off: off, end: off, text: pre, key: key, copy: true, clo: lo, chi: hi, post: post, owns: owns, ownAt: ownAt})
}

// moveOut deletes [off, end), whose text an owning copy renders elsewhere.
func (e *editor) moveOut(off, end int) {
	e.add(edit{kind: replace, off: off, end: end, key: (end-off)*8 + lvAdapt - 1, moved: true})
}

// hoistAt is hoistExpr declaring the temporary at anchor off with key.
func (e *editor) hoistAt(anchor, key, off, end int, name string) {
	e.add(edit{kind: hoist, off: off, end: end, text: name, stmt: anchor, skey: key, key: (end-off)*8 + lvAdapt - 1})
}

// hoistOrder is hoistAt for the order of calls.
func (e *editor) hoistOrder(anchor, key, off, end int, name string) {
	e.add(edit{kind: hoist, off: off, end: end, text: name, stmt: anchor, skey: key, key: (end-off)*8 + lvAdapt - 1, order: true})
}

// keepHoist makes the hoist for the order of calls of [off, end) an
// ordinary one.
func (e *editor) keepHoist(off, end int) {
	for i := range e.edits {
		if x := &e.edits[i]; x.kind == hoist && x.order && x.off == off && x.end == end {
			x.order = false
		}
	}
}

// hoistDecl is hoistAt declaring decl (several names) instead of name.
func (e *editor) hoistDecl(anchor, key, off, end int, name, decl string) {
	e.add(edit{kind: hoist, off: off, end: end, text: name, decl: decl, stmt: anchor, skey: key, key: (end-off)*8 + lvAdapt - 1})
}

// hoistExpr moves src[off:end) (with its own edits) into "name := ...;"
// before the statement at stmt and leaves name in its place.
func (e *editor) hoistExpr(stmt, off, end int, name string) {
	e.add(edit{kind: hoist, off: off, end: end, text: name, stmt: stmt, key: (end-off)*8 + lvAdapt - 1})
}

// hoistAll is hoistExpr taking every wrapping of the expression (clones
// included) into the temporary.
func (e *editor) hoistAll(stmt, off, end int, name string) {
	e.add(edit{kind: hoist, off: off, end: end, text: name, stmt: stmt, key: (end-off)*8 + 7})
}

// seg maps a run of output bytes to input offsets: bytes copied from the
// input map one to one; inserted text maps to its anchor.
type seg struct {
	out, in, n int
	inserted   bool
}

type rendered struct {
	text strings.Builder
	segs []seg
}

func (r *rendered) copyIn(src []byte, lo, hi int) {
	if hi <= lo {
		return
	}
	r.segs = append(r.segs, seg{out: r.text.Len(), in: lo, n: hi - lo})
	r.text.Write(src[lo:hi])
}

func (r *rendered) insert(s string, anchor int) {
	if s == "" {
		return
	}
	r.segs = append(r.segs, seg{out: r.text.Len(), in: anchor, n: len(s), inserted: true})
	r.text.WriteString(s)
}

func (r *rendered) append(o *rendered) {
	base := r.text.Len()
	for _, s := range o.segs {
		s.out += base
		r.segs = append(r.segs, s)
	}
	r.text.WriteString(o.text.String())
}

// sorted orders the edits for application at their offsets.
func (e *editor) sorted() []edit {
	es := append([]edit(nil), e.edits...)
	sort.SliceStable(es, func(i, j int) bool { return lessEdit(es[i], es[j]) })
	return es
}

// lessEdit orders edits at one offset: closing suffixes (inner first),
// then openings, replacements and hoists (outer first).
func lessEdit(a, b edit) bool {
	if a.off != b.off {
		return a.off < b.off
	}
	ca, cb := a.kind == insSuffix, b.kind == insSuffix
	if ca != cb {
		return ca
	}
	if ca {
		if a.key != b.key {
			return a.key < b.key
		}
		return a.seq > b.seq
	}
	if a.key != b.key {
		return a.key > b.key
	}
	return a.seq < b.seq
}

// within reports whether edit x belongs inside the range of hoist h
// (wrappings of the hoisted expression itself stay outside).
func within(x, h edit) bool {
	if x.seq == h.seq || x.off < h.off || x.end > h.end {
		return false
	}
	if x.kind == insPrefix && x.off == h.off && x.key > h.key {
		return false
	}
	if x.kind == insSuffix && x.off == h.end && x.key > h.key {
		return false
	}
	return true
}

// movedWith reports whether edit x belongs to the text moved out by m
// (wrappings of that text included).
func movedWith(x, m edit) bool {
	if x.seq == m.seq || x.off < m.off || x.end > m.end || x.copy {
		return false
	}
	if x.key >= 1<<39 {
		return x.off > m.off && x.off < m.end
	}
	if x.kind == insSuffix {
		return x.off-x.key/8 >= m.off // the wrapped node starts inside
	}
	return true
}

// apply renders the whole file. Edits inside a replaced range are
// dropped; edits inside a hoisted range are rendered into the hoisted
// declaration.
func (e *editor) apply() *rendered {
	es := dropOrderHoists(e.sorted())
	var top []edit
	for _, x := range es {
		inside := false
		for _, h := range es {
			if h.kind == hoist && within(x, h) || h.moved && movedWith(x, h) {
				inside = true
				break
			}
		}
		if !inside {
			top = append(top, x)
		}
	}
	var base []edit // edits outside hoisted ranges, for owning copies
	for _, x := range es {
		inside := x.moved
		for _, h := range es {
			if h.kind == hoist && within(x, h) {
				inside = true
				break
			}
		}
		if !inside {
			base = append(base, x)
		}
	}
	// hoisted declarations at one anchor: inner expressions first, then
	// source order
	var hs []edit
	for _, h := range es {
		if h.kind == hoist {
			hs = append(hs, h)
		}
	}
	sort.SliceStable(hs, func(i, j int) bool {
		if hs[i].end != hs[j].end {
			return hs[i].end < hs[j].end
		}
		return hs[i].off > hs[j].off
	})
	for rank, h := range hs {
		var inner []edit
		for _, x := range es {
			if within(x, h) {
				if x.copy && !x.owns && x.pre == nil {
					// a copy inside the hoisted range (a guarded field
					// moved within a literal, 0066 decision 8) renders
					// its source with the edits inside it
					x.pre = e.renderCopy(x, es)
				}
				inner = append(inner, x)
			}
		}
		pre := &rendered{}
		decl := h.text
		if h.decl != "" {
			decl = h.decl
		}
		pre.insert(decl+" := ", h.off)
		pre.append(e.renderRange(h.off, h.end, inner))
		pre.insert("; ", h.off)
		k := 1<<40 + 1
		if h.skey != 0 {
			k = h.skey
		}
		top = append(top, edit{kind: insPrefix, off: h.stmt, end: h.stmt, key: k, seq: rank, pre: pre})
	}
	// copies, innermost first: an owning copy takes the declarations and
	// copies anchored inside its range
	var cps []int
	for i, x := range top {
		if x.copy {
			cps = append(cps, i)
		}
	}
	sort.SliceStable(cps, func(i, j int) bool {
		a, b := top[cps[i]], top[cps[j]]
		return a.chi-a.clo < b.chi-b.clo
	})
	owned := map[int]bool{}
	for _, i := range cps {
		x := top[i]
		var inner []edit
		if x.owns {
			// hoisted ranges render as their temporaries
			for _, y := range base {
				if y.copy || y.moved || y.off < x.clo || y.end > x.chi {
					continue
				}
				if y.off == x.clo && y.key >= 1<<39 && !(x.ownAt != 0 && y.key >= x.ownAt-2 && y.key <= x.ownAt) {
					continue // inserted before the statement, not part of the copied text
				}
				if y.off == x.chi && y.key >= 1<<39 {
					continue // closes something around the copied text
				}
				inner = append(inner, y)
			}
		} else {
			top[i].pre = e.renderCopy(x, es)
			continue
		}
		if x.owns {
			for j, y := range top {
				if j != i && !owned[j] && y.pre != nil && y.kind == insPrefix && y.off >= x.clo && y.off < x.chi && (y.off > x.clo || x.ownAt != 0 && y.key >= x.ownAt-2 && y.key <= x.ownAt) {
					inner = append(inner, y)
					owned[j] = true
				}
			}
			sort.SliceStable(inner, func(a, b int) bool { return lessEdit(inner[a], inner[b]) })
		}
		pre := &rendered{}
		pre.insert(x.text, x.off)
		pre.append(e.renderRange(x.clo, x.chi, inner))
		pre.insert(x.post, x.off)
		top[i].pre = pre
	}
	if len(owned) > 0 {
		var keep []edit
		for j, y := range top {
			if !owned[j] {
				keep = append(keep, y)
			}
		}
		top = keep
	}
	sort.SliceStable(top, func(i, j int) bool { return lessEdit(top[i], top[j]) })
	return e.renderRange(0, len(e.src), top)
}

// renderCopy renders a non-owning copy x: its text, src[x.clo:x.chi)
// with the edits inside (moved-out deletions and other copies aside),
// and its post.
func (e *editor) renderCopy(x edit, es []edit) *rendered {
	var inner []edit
	for _, y := range es {
		if !y.copy && !y.moved && y.kind != hoist && y.off >= x.clo && y.end <= x.chi {
			inner = append(inner, y)
		}
	}
	pre := &rendered{}
	pre.insert(x.text, x.off)
	pre.append(e.renderRange(x.clo, x.chi, inner))
	pre.insert(x.post, x.off)
	return pre
}

// renderRange renders src[lo:hi) with the given (sorted) edits.
func (e *editor) renderRange(lo, hi int, es []edit) *rendered {
	r := &rendered{}
	cur := lo
	// the replacement ending at cur, if the last edit rendered was one
	replFrom, replKey := -1, 0
	for _, x := range es {
		if x.off < lo || x.end > hi || x.off < cur {
			continue // outside, or inside a replaced range
		}
		if x.kind == insSuffix && x.off == cur && replFrom >= 0 && x.key < 1<<39 {
			// the closing of a wrapping whose opening the replacement
			// dropped (a node ending where the replaced range ends: a
			// deleted "defer f.Close() // comment" that a defer rewrite
			// also wrapped)
			if start := x.off - x.key/8; start > replFrom || start == replFrom && x.key < replKey {
				continue
			}
		}
		replFrom = -1
		r.copyIn(e.src, cur, x.off)
		cur = x.off
		switch x.kind {
		case insPrefix, insSuffix:
			if x.pre != nil {
				r.append(x.pre)
				continue
			}
			r.insert(x.text, x.off)
		case replace, hoist:
			r.insert(x.text, x.off)
			cur = x.end
			if x.kind == replace && x.end > x.off {
				replFrom, replKey = x.off, x.key
			}
		}
	}
	r.copyIn(e.src, cur, hi)
	return r
}

// inOffset maps an output offset to the input offset it came from.
func (r *rendered) inOffset(out int) int {
	off, _ := (&Lowered{r: r}).GoOffset(out)
	return off
}

// dropOrderHoists removes the hoists for the order of calls whose text a
// larger replacement drops or a non-owning copy repeats: the call stays
// where it is rather than run twice.
func dropOrderHoists(es []edit) []edit {
	var out []edit
	for _, h := range es {
		drop := false
		if h.kind == hoist && h.order {
			for _, x := range es {
				switch {
				case x.kind == replace && !x.moved && x.off <= h.off && h.end <= x.end && x.end-x.off > h.end-h.off:
					drop = true
				case x.kind == replace && x.moved && x.off <= h.off && h.end <= x.end:
					drop = true
				case x.copy && !x.owns && x.clo <= h.off && h.end <= x.chi:
					drop = true
				}
			}
		}
		if !drop {
			out = append(out, h)
		}
	}
	return out
}
