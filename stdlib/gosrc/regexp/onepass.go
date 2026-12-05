// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package regexp

import (
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// "One-pass" regexp execution.
// Some regexps can be analyzed to determine that they never need
// backtracking: they are guaranteed to run in one pass over the string
// without bothering to save all the usual NFA state.
// Detect those and execute them more quickly.
//
// GBC: Go's onepass.go with the instruction holding its syntax.Inst in a
// field (Go embeds it), the Alt rewrites of onePassCopy done through
// (pc, field) pairs (Go keeps pointers to the fields), makeOnePass's
// recursive closure a method of onePassBuilder, and mergeRuneSets
// without its closure.

// A onePassProg is a compiled one-pass regular expression program.
// It is the same as syntax.Prog except for the use of onePassInst.
type onePassProg struct {
	Inst   []onePassInst
	Start  int // index of start instruction
	NumCap int // number of InstCapture insts in re
}

// A onePassInst is a single instruction in a one-pass regular expression program.
// It is the same as syntax.Inst except for the new 'Next' field.
type onePassInst struct {
	in   syntax.Inst
	Next []uint32
}

// onePassPrefix returns a literal string that all matches for the
// regexp must start with. Complete is true if the prefix
// is the entire match. Pc is the index of the last rune instruction
// in the string. The onePassPrefix skips over the mandatory
// EmptyBeginText.
func onePassPrefix(p *syntax.Prog) (prefix string, complete bool, pc uint32) {
	i := &p.Inst[p.Start]
	if i.Op != syntax.InstEmptyWidth || (syntax.EmptyOp(i.Arg))&syntax.EmptyBeginText == 0 {
		return "", i.Op == syntax.InstMatch, uint32(p.Start)
	}
	pc = i.Out
	for p.Inst[pc].Op == syntax.InstNop {
		pc = p.Inst[pc].Out
	}
	// Avoid allocation of buffer if prefix is empty.
	if iop(p.Inst[pc].Op) != syntax.InstRune || len(p.Inst[pc].Rune) != 1 {
		return "", p.Inst[pc].Op == syntax.InstMatch, uint32(p.Start)
	}

	// Have prefix; gather characters.
	var buf strings.Builder
	for iop(p.Inst[pc].Op) == syntax.InstRune && len(p.Inst[pc].Rune) == 1 && syntax.Flags(p.Inst[pc].Arg)&syntax.FoldCase == 0 && p.Inst[pc].Rune[0] != utf8.RuneError {
		buf.WriteRune(p.Inst[pc].Rune[0])
		pc = p.Inst[pc].Out
	}
	last := pc
	if p.Inst[pc].Op == syntax.InstEmptyWidth &&
		syntax.EmptyOp(p.Inst[pc].Arg)&syntax.EmptyEndText != 0 &&
		p.Inst[p.Inst[pc].Out].Op == syntax.InstMatch {
		complete = true
	}
	return buf.String(), complete, last
}

// onePassNext selects the next actionable state of the prog, based on the input character.
// It should only be called when i.Op == InstAlt or InstAltMatch, and from the one-pass machine.
// One of the alternates may ultimately lead without input to end of line. If the instruction
// is InstAltMatch the path to the InstMatch is in i.Out, the normal node in i.Next.
func onePassNext(i *onePassInst, r rune) uint32 {
	next := i.in.MatchRunePos(r)
	if next >= 0 {
		return i.Next[next]
	}
	if i.in.Op == syntax.InstAltMatch {
		return i.in.Out
	}
	return 0
}

func iop(op syntax.InstOp) syntax.InstOp {
	switch op {
	case syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
		op = syntax.InstRune
	}
	return op
}

// Sparse Array implementation is used as a queueOnePass.
type queueOnePass struct {
	sparse          []uint32
	dense           []uint32
	size, nextIndex uint32
}

func (q *queueOnePass) empty() bool {
	return q.nextIndex >= q.size
}

func (q *queueOnePass) next() (n uint32) {
	n = q.dense[q.nextIndex]
	q.nextIndex++
	return
}

func (q *queueOnePass) clear() {
	q.size = 0
	q.nextIndex = 0
}

func (q *queueOnePass) contains(u uint32) bool {
	if u >= uint32(len(q.sparse)) {
		return false
	}
	return q.sparse[u] < q.size && q.dense[q.sparse[u]] == u
}

func (q *queueOnePass) insert(u uint32) {
	if !q.contains(u) {
		q.insertNew(u)
	}
}

func (q *queueOnePass) insertNew(u uint32) {
	if u >= uint32(len(q.sparse)) {
		return
	}
	q.sparse[u] = q.size
	q.dense[q.size] = u
	q.size++
}

func newQueue(size int) queueOnePass {
	return queueOnePass{
		sparse: make([]uint32, size),
		dense:  make([]uint32, size),
	}
}

// mergeRuneSets merges two non-intersecting runesets, and returns the merged result,
// and a NextIp array. The idea is that if a rune matches the OnePassRunes at index
// i, NextIp[i/2] is the target. If the input sets intersect, an empty runeset and a
// NextIp array with the single element mergeFailed is returned.
// The code assumes that both inputs contain ordered and non-intersecting rune pairs.
const mergeFailed = uint32(0xffffffff)

func mergeRuneSets(leftRunes, rightRunes []rune, leftPC, rightPC uint32) ([]rune, []uint32) {
	leftLen := len(leftRunes)
	rightLen := len(rightRunes)
	if leftLen&0x1 != 0 || rightLen&0x1 != 0 {
		panic("mergeRuneSets odd length []rune")
	}
	var (
		lx, rx int
	)
	merged := make([]rune, 0)
	next := make([]uint32, 0)

	ix := -1
	for lx < leftLen || rx < rightLen {
		// GBC: Go's extend closure, on the left or right set.
		left := true
		switch {
		case rx >= rightLen:
			left = true
		case lx >= leftLen:
			left = false
		case rightRunes[rx] < leftRunes[lx]:
			left = false
		default:
			left = true
		}
		var lo, hi rune
		var pc uint32
		if left {
			lo, hi, pc = leftRunes[lx], leftRunes[lx+1], leftPC
			lx += 2
		} else {
			lo, hi, pc = rightRunes[rx], rightRunes[rx+1], rightPC
			rx += 2
		}
		if ix > 0 && lo <= merged[ix] {
			return []rune{}, []uint32{mergeFailed}
		}
		merged = append(merged, lo, hi)
		ix += 2
		next = append(next, pc)
	}
	return merged, next
}

// cleanupOnePass drops working memory, and restores certain shortcut instructions.
func cleanupOnePass(prog *onePassProg, original *syntax.Prog) {
	for ix := range original.Inst {
		switch original.Inst[ix].Op {
		case syntax.InstAlt, syntax.InstAltMatch, syntax.InstRune:
		case syntax.InstCapture, syntax.InstEmptyWidth, syntax.InstNop, syntax.InstMatch, syntax.InstFail:
			prog.Inst[ix].Next = nil
		case syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
			prog.Inst[ix].Next = nil
			prog.Inst[ix].in = copyInst(&original.Inst[ix])
		}
	}
}

// copyInst returns a copy of i (GBC: its runes are copied too).
func copyInst(i *syntax.Inst) syntax.Inst {
	return syntax.Inst{Op: i.Op, Out: i.Out, Arg: i.Arg, Rune: append([]rune(nil), i.Rune...)}
}

// instField returns p.Inst[pc].Out (which == 0) or .Arg (which == 1).
func instField(p *onePassProg, pc uint32, which int) uint32 {
	if which == 0 {
		return p.Inst[pc].in.Out
	}
	return p.Inst[pc].in.Arg
}

// setInstField sets p.Inst[pc].Out (which == 0) or .Arg (which == 1).
func setInstField(p *onePassProg, pc uint32, which int, v uint32) {
	if which == 0 {
		p.Inst[pc].in.Out = v
	} else {
		p.Inst[pc].in.Arg = v
	}
}

func isAlt(op syntax.InstOp) bool {
	return op == syntax.InstAlt || op == syntax.InstAltMatch
}

// onePassCopy creates a copy of the original Prog, as we'll be modifying it.
func onePassCopy(prog *syntax.Prog) onePassProg {
	p := onePassProg{
		Start:  prog.Start,
		NumCap: prog.NumCap,
	}
	for i := range prog.Inst {
		p.Inst = append(p.Inst, onePassInst{in: copyInst(&prog.Inst[i])})
	}

	// rewrites one or more common Prog constructs that enable some otherwise
	// non-onepass Progs to be onepass. A:BD (for example) means an InstAlt at
	// ip A, that points to ips B & C.
	// A:BC + B:DA => A:BC + B:CD
	// A:BC + B:DC => A:DC + B:DC
	for i := range p.Inst {
		pc := uint32(i)
		if !isAlt(p.Inst[pc].in.Op) {
			continue
		}
		// A:Bx + B:Ay
		aOther, aAlt := 0, 1 // Go's p_A_Other, p_A_Alt: A's Out, Arg
		// make sure a target is another Alt
		alt := instField(&p, pc, aAlt)
		if !isAlt(p.Inst[alt].in.Op) {
			aAlt, aOther = aOther, aAlt
			alt = instField(&p, pc, aAlt)
			if !isAlt(p.Inst[alt].in.Op) {
				continue
			}
		}
		instAltOut, instAltArg := p.Inst[alt].in.Out, p.Inst[alt].in.Arg
		other := instField(&p, pc, aOther)
		// Analyzing both legs pointing to Alts is for another day
		if isAlt(p.Inst[other].in.Op) {
			// too complicated
			continue
		}
		// simple empty transition loop
		// A:BC + B:DA => A:BC + B:DC
		bAlt, bOther := 0, 1 // Go's p_B_Alt, p_B_Other: B's Out, Arg
		patch := false
		if instAltOut == pc {
			patch = true
		} else if instAltArg == pc {
			patch = true
			bAlt, bOther = bOther, bAlt
		}
		if patch {
			v := instField(&p, pc, aOther)
			setInstField(&p, alt, bAlt, v)
		}

		// empty transition to common target
		// A:BC + B:DC => A:DC + B:DC
		if instField(&p, pc, aOther) == instField(&p, alt, bAlt) {
			v := instField(&p, alt, bOther)
			setInstField(&p, pc, aAlt, v)
		}
	}
	return p
}

// onePassBuilder is the state of makeOnePass (GBC: Go's closure check
// captures these variables).
type onePassBuilder struct {
	p            onePassProg
	instQueue    queueOnePass
	visitQueue   queueOnePass
	onePassRunes [][]rune
	m            []bool
}

// nextOut returns a Next slice of n entries, all out.
func nextOut(n int, out uint32) []uint32 {
	next := make([]uint32, n)
	for i := range next {
		next[i] = out
	}
	return next
}

// foldRunes returns the rune pairs matching r0 and its case folds.
func foldRunes(r0 rune) []rune {
	var runes []rune
	runes = append(runes, r0, r0)
	for r1 := unicode.SimpleFold(r0); r1 != r0; r1 = unicode.SimpleFold(r1) {
		runes = append(runes, r1, r1)
	}
	slices.Sort(runes)
	return runes
}

// check checks that paths from Alt instructions are unambiguous, and
// rebuilds the new program as a onepass program.
func (b *onePassBuilder) check(pc uint32) (ok bool) {
	ok = true
	if b.visitQueue.contains(pc) {
		return
	}
	b.visitQueue.insert(pc)
	op := b.p.Inst[pc].in.Op
	out := b.p.Inst[pc].in.Out
	arg := b.p.Inst[pc].in.Arg
	switch op {
	case syntax.InstAlt, syntax.InstAltMatch:
		ok = b.check(out) && b.check(arg)
		// check no-input paths to InstMatch
		matchOut := b.m[out]
		matchArg := b.m[arg]
		if matchOut && matchArg {
			ok = false
			break
		}
		// Match on empty goes in inst.Out
		if matchArg {
			out, arg = arg, out
			b.p.Inst[pc].in.Out, b.p.Inst[pc].in.Arg = out, arg
			matchOut, matchArg = matchArg, matchOut
		}
		if matchOut {
			b.m[pc] = true
			b.p.Inst[pc].in.Op = syntax.InstAltMatch
		}

		// build a dispatch operator from the two legs of the alt.
		runes, next := mergeRuneSets(b.onePassRunes[out], b.onePassRunes[arg], out, arg)
		b.onePassRunes[pc] = runes
		failed := len(next) > 0 && next[0] == mergeFailed
		b.p.Inst[pc].Next = next
		if failed {
			ok = false
			break
		}
	case syntax.InstCapture, syntax.InstNop, syntax.InstEmptyWidth:
		ok = b.check(out)
		b.m[pc] = b.m[out]
		// pass matching runes back through these no-ops.
		runes := append([]rune{}, b.onePassRunes[out]...)
		n := len(runes)/2 + 1
		b.onePassRunes[pc] = runes
		b.p.Inst[pc].Next = nextOut(n, out)
	case syntax.InstMatch, syntax.InstFail:
		b.m[pc] = op == syntax.InstMatch
	case syntax.InstRune:
		b.m[pc] = false
		if len(b.p.Inst[pc].Next) > 0 {
			break
		}
		b.instQueue.insert(out)
		if len(b.p.Inst[pc].in.Rune) == 0 {
			b.onePassRunes[pc] = []rune{}
			b.p.Inst[pc].Next = []uint32{out}
			break
		}
		var runes []rune
		if len(b.p.Inst[pc].in.Rune) == 1 && syntax.Flags(arg)&syntax.FoldCase != 0 {
			runes = foldRunes(b.p.Inst[pc].in.Rune[0])
		} else {
			runes = append([]rune{}, b.p.Inst[pc].in.Rune...)
		}
		n := len(runes)/2 + 1
		b.onePassRunes[pc] = runes
		b.p.Inst[pc].Next = nextOut(n, out)
		b.p.Inst[pc].in.Op = syntax.InstRune
	case syntax.InstRune1:
		b.m[pc] = false
		if len(b.p.Inst[pc].Next) > 0 {
			break
		}
		b.instQueue.insert(out)
		// expand case-folded runes
		var runes []rune
		r0 := b.p.Inst[pc].in.Rune[0]
		if syntax.Flags(arg)&syntax.FoldCase != 0 {
			runes = foldRunes(r0)
		} else {
			runes = []rune{r0, r0}
		}
		n := len(runes)/2 + 1
		b.onePassRunes[pc] = runes
		b.p.Inst[pc].Next = nextOut(n, out)
		b.p.Inst[pc].in.Op = syntax.InstRune
	case syntax.InstRuneAny:
		b.m[pc] = false
		if len(b.p.Inst[pc].Next) > 0 {
			break
		}
		b.instQueue.insert(out)
		b.onePassRunes[pc] = []rune{0, unicode.MaxRune}
		b.p.Inst[pc].Next = []uint32{out}
	case syntax.InstRuneAnyNotNL:
		b.m[pc] = false
		if len(b.p.Inst[pc].Next) > 0 {
			break
		}
		b.instQueue.insert(out)
		runes := []rune{0, '\n' - 1, '\n' + 1, unicode.MaxRune}
		n := len(runes)/2 + 1
		b.onePassRunes[pc] = runes
		b.p.Inst[pc].Next = nextOut(n, out)
	}
	return
}

// makeOnePass creates a onepass Prog, if possible. It is possible if at any alt,
// the match engine can always tell which branch to take. The routine may modify
// p if it is turned into a onepass Prog. If it isn't possible for this to be a
// onepass Prog, ok is false (GBC: Go returns nil). makeOnePass is recursive
// to the size of the Prog.
func makeOnePass(p onePassProg) (onePassProg, bool) {
	// If the machine is very long, it's not worth the time to check if we can use one pass.
	if len(p.Inst) >= 1000 {
		return p, false
	}

	n := len(p.Inst)
	b := onePassBuilder{
		p:            p,
		instQueue:    newQueue(n),
		visitQueue:   newQueue(n),
		onePassRunes: make([][]rune, n),
		m:            make([]bool, n),
	}

	b.instQueue.clear()
	b.instQueue.insert(uint32(b.p.Start))
	for !b.instQueue.empty() {
		b.visitQueue.clear()
		pc := b.instQueue.next()
		if !b.check(pc) {
			//gbc:take
			q := b.p
			return q, false
		}
	}
	for i := range b.p.Inst {
		//gbc:take
		b.p.Inst[i].in.Rune = b.onePassRunes[i]
	}
	//gbc:take
	q := b.p
	return q, true
}

// compileOnePass returns a new *syntax.Prog suitable for onePass execution if the original Prog
// can be recharacterized as a one-pass regexp program; ok is false if the
// Prog cannot be converted. For a one pass prog, the fundamental condition that must
// be true is: at any InstAlt, there must be no ambiguity about what branch to  take.
func compileOnePass(prog *syntax.Prog) (p onePassProg, ok bool) {
	if prog.Start == 0 {
		return
	}
	// onepass regexp is anchored
	if prog.Inst[prog.Start].Op != syntax.InstEmptyWidth ||
		syntax.EmptyOp(prog.Inst[prog.Start].Arg)&syntax.EmptyBeginText != syntax.EmptyBeginText {
		return
	}
	hasAlt := false
	for i := range prog.Inst {
		if isAlt(prog.Inst[i].Op) {
			hasAlt = true
			break
		}
	}
	// If we have alternates, every instruction leading to InstMatch must be EmptyEndText.
	// Also, any match on empty text must be $.
	for i := range prog.Inst {
		opOut := prog.Inst[prog.Inst[i].Out].Op
		switch prog.Inst[i].Op {
		default:
			if opOut == syntax.InstMatch && hasAlt {
				return
			}
		case syntax.InstAlt, syntax.InstAltMatch:
			if opOut == syntax.InstMatch || prog.Inst[prog.Inst[i].Arg].Op == syntax.InstMatch {
				return
			}
		case syntax.InstEmptyWidth:
			if opOut == syntax.InstMatch {
				if syntax.EmptyOp(prog.Inst[i].Arg)&syntax.EmptyEndText == syntax.EmptyEndText {
					continue
				}
				return
			}
		}
	}
	// Creates a slightly optimized copy of the original Prog
	// that cleans up some Prog idioms that block valid onepass programs
	cp := onePassCopy(prog)

	// checkAmbiguity on InstAlts, build onepass Prog if possible
	p, ok = makeOnePass(cp)

	if ok {
		cleanupOnePass(&p, prog)
	}
	return
}

// doOnePass implements r.doExecute using the one-pass execution engine.
func (re *Regexp) doOnePass(s string, pos, ncap int) ([]int, bool) {
	startCond := re.cond
	if startCond == ^syntax.EmptyOp(0) { // impossible
		return nil, false
	}

	matchcap := make([]int, ncap)
	matched := false
	for i := range matchcap {
		matchcap[i] = -1
	}

	r, r1 := endOfText, endOfText
	width, width1 := 0, 0
	r, width = step(s, pos)
	if r != endOfText {
		r1, width1 = step(s, pos+width)
	}
	var flag lazyFlag
	if pos == 0 {
		flag = newLazyFlag(-1, r)
	} else {
		flag = context(s, pos)
	}
	pc := re.onepass.Start
	// If there is a simple literal prefix, skip over it.
	if pos == 0 && flag.match(syntax.EmptyOp(re.onepass.Inst[pc].in.Arg)) &&
		len(re.prefix) > 0 {
		// Match requires literal prefix; fast search for it.
		if !strings.HasPrefix(s, re.prefix) {
			return nil, false
		}
		pos += len(re.prefix)
		r, width = step(s, pos)
		r1, width1 = step(s, pos+width)
		flag = context(s, pos)
		pc = int(re.prefixEnd)
	}
Loop:
	for {
		inst := &re.onepass.Inst[pc]
		pc = int(inst.in.Out)
		switch inst.in.Op {
		default:
			panic("bad inst")
		case syntax.InstMatch:
			matched = true
			if len(matchcap) > 0 {
				matchcap[0] = 0
				matchcap[1] = pos
			}
			break Loop
		case syntax.InstRune:
			if !inst.in.MatchRune(r) {
				break Loop
			}
		case syntax.InstRune1:
			if r != inst.in.Rune[0] {
				break Loop
			}
		case syntax.InstRuneAny:
			// Nothing
		case syntax.InstRuneAnyNotNL:
			if r == '\n' {
				break Loop
			}
		// peek at the input rune to see which branch of the Alt to take
		case syntax.InstAlt, syntax.InstAltMatch:
			pc = int(onePassNext(inst, r))
			continue
		case syntax.InstFail:
			break Loop
		case syntax.InstNop:
			continue
		case syntax.InstEmptyWidth:
			if !flag.match(syntax.EmptyOp(inst.in.Arg)) {
				break Loop
			}
			continue
		case syntax.InstCapture:
			if int(inst.in.Arg) < len(matchcap) {
				matchcap[inst.in.Arg] = pos
			}
			continue
		}
		if width == 0 {
			break
		}
		flag = newLazyFlag(r, r1)
		pos += width
		r, width = r1, width1
		if r != endOfText {
			r1, width1 = step(s, pos+width)
		}
	}

	if !matched {
		return nil, false
	}
	return matchcap, true
}
