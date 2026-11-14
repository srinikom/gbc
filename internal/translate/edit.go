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
	seq      int       // insertion order (stable tiebreak)
	pre      *rendered // prerendered insertion (hoisted declarations)
	// copy: an insertion of src[clo:chi) rendered with the edits inside
	// it, between text and post
	copy     bool
	clo, chi int
	post     string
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

// apply renders the whole file. Edits inside a replaced range are
// dropped; edits inside a hoisted range are rendered into the hoisted
// declaration.
func (e *editor) apply() *rendered {
	es := e.sorted()
	var top []edit
	for _, x := range es {
		inside := false
		for _, h := range es {
			if h.kind == hoist && within(x, h) {
				inside = true
				break
			}
		}
		if !inside {
			top = append(top, x)
		}
	}
	for _, h := range es {
		if h.kind != hoist {
			continue
		}
		var inner []edit
		for _, x := range es {
			if within(x, h) {
				inner = append(inner, x)
			}
		}
		pre := &rendered{}
		pre.insert(h.text+" := ", h.off)
		pre.append(e.renderRange(h.off, h.end, inner))
		pre.insert("; ", h.off)
		top = append(top, edit{kind: insPrefix, off: h.stmt, end: h.stmt, key: 1<<40 + 1, seq: h.seq, pre: pre})
	}
	for i, x := range top {
		if !x.copy {
			continue
		}
		var inner []edit
		for _, y := range es {
			if !y.copy && y.kind != hoist && y.off >= x.clo && y.end <= x.chi {
				inner = append(inner, y)
			}
		}
		pre := &rendered{}
		pre.insert(x.text, x.off)
		pre.append(e.renderRange(x.clo, x.chi, inner))
		pre.insert(x.post, x.off)
		top[i].pre = pre
	}
	sort.SliceStable(top, func(i, j int) bool { return lessEdit(top[i], top[j]) })
	return e.renderRange(0, len(e.src), top)
}

// renderRange renders src[lo:hi) with the given (sorted) edits.
func (e *editor) renderRange(lo, hi int, es []edit) *rendered {
	r := &rendered{}
	cur := lo
	for _, x := range es {
		if x.off < lo || x.end > hi || x.off < cur {
			continue // outside, or inside a replaced range
		}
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
		}
	}
	r.copyIn(e.src, cur, hi)
	return r
}

// inOffset maps an output offset to the input offset it came from.
func (r *rendered) inOffset(out int) int {
	i := sort.Search(len(r.segs), func(i int) bool { return r.segs[i].out+r.segs[i].n > out })
	if i == len(r.segs) {
		if len(r.segs) == 0 {
			return 0
		}
		s := r.segs[len(r.segs)-1]
		return s.in + s.n
	}
	s := r.segs[i]
	if s.inserted || out < s.out {
		return s.in
	}
	return s.in + (out - s.out)
}
