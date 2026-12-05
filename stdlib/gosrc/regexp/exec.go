// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package regexp

import (
	"regexp/syntax"
)

// GBC: the NFA (Pike VM) of Go's exec.go. Go's threads point at their
// instruction and are linked from queue entries by pointer; here a
// thread is an index into the machine's thread arrays (its pc in tpc,
// its captures in tcap), queues hold indexes (-1 for no thread), and a
// machine is made for each search (Go pools them). The input is always
// a string (the []byte methods convert theirs).

// A queue is a 'sparse array' holding pending threads of execution.
// See https://research.swtch.com/2008/03/using-uninitialized-memory-for-fun-and.html
type queue struct {
	sparse []uint32
	pc     []uint32 // dense: the entry's instruction
	t      []int    // dense: the entry's thread, -1 for a place holder
	n      int      // number of dense entries in use
}

// A machine holds all the state during an NFA simulation.
type machine struct {
	qs       []queue  // two queues for runq, nextq
	tpc      []uint32 // thread instruction
	tcap     [][]int  // thread captures
	pool     []int    // free threads
	npool    int      // number of free threads in pool
	matched  bool     // whether a match was found
	matchcap []int    // capture information for the match
	scratch  []int    // the captures being added (Go's cap argument)
	ninst    int      // len(prog.Inst)
}

func newMachine(re *Regexp, ncap int) machine {
	n := len(re.prog.Inst)
	var m machine
	m.ninst = n
	for k := 0; k < 2; k++ {
		m.qs = append(m.qs, queue{sparse: make([]uint32, n), pc: make([]uint32, n), t: make([]int, n)})
	}
	m.matchcap = make([]int, ncap)
	m.scratch = make([]int, ncap)
	return m
}

// alloc allocates a new thread. It uses the free pool if possible.
func (m *machine) alloc() int {
	if m.npool > 0 {
		m.npool--
		return m.pool[m.npool]
	}
	t := len(m.tpc)
	m.tpc = append(m.tpc, 0)
	m.tcap = append(m.tcap, make([]int, len(m.matchcap)))
	return t
}

// free returns thread t to the pool.
func (m *machine) free(t int) {
	if m.npool < len(m.pool) {
		m.pool[m.npool] = t
	} else {
		m.pool = append(m.pool, t)
	}
	m.npool++
}

// A lazyFlag is a lazily-evaluated syntax.EmptyOp,
// for checking zero-width flags like ^ $ \A \z \B \b.
// It records the pair of relevant runes and does not
// determine the implied flags until absolutely necessary
// (most of the time, that means never).
type lazyFlag uint64

func newLazyFlag(r1, r2 rune) lazyFlag {
	return lazyFlag(uint64(r1)<<32 | uint64(uint32(r2)))
}

func (f lazyFlag) match(op syntax.EmptyOp) bool {
	if op == 0 {
		return true
	}
	r1 := rune(f >> 32)
	if op&syntax.EmptyBeginLine != 0 {
		if r1 != '\n' && r1 >= 0 {
			return false
		}
		op &^= syntax.EmptyBeginLine
	}
	if op&syntax.EmptyBeginText != 0 {
		if r1 >= 0 {
			return false
		}
		op &^= syntax.EmptyBeginText
	}
	if op == 0 {
		return true
	}
	r2 := rune(f)
	if op&syntax.EmptyEndLine != 0 {
		if r2 != '\n' && r2 >= 0 {
			return false
		}
		op &^= syntax.EmptyEndLine
	}
	if op&syntax.EmptyEndText != 0 {
		if r2 >= 0 {
			return false
		}
		op &^= syntax.EmptyEndText
	}
	if op == 0 {
		return true
	}
	if syntax.IsWordChar(r1) != syntax.IsWordChar(r2) {
		op &^= syntax.EmptyWordBoundary
	} else {
		op &^= syntax.EmptyNoWordBoundary
	}
	return op == 0
}

const endOfText rune = -1

// step returns the rune at s[pos:] and its width (Go's input.step).
func step(s string, pos int) (rune, int) {
	if pos < len(s) {
		return decodeAt(s, pos)
	}
	return endOfText, 0
}

// indexAt is strings.Index(s[from:], sub) without slicing s (GBC:
// slicing copies); sub is not empty.
func indexAt(s, sub string, from int) int {
	n := len(sub)
	c := sub[0]
	for i := from; i+n <= len(s); i++ {
		if s[i] != c {
			continue
		}
		k := 1
		for k < n && s[i+k] == sub[k] {
			k++
		}
		if k == n {
			return i - from
		}
	}
	return -1
}

// context returns the empty-width context at pos (Go's input.context).
func context(s string, pos int) lazyFlag {
	r1, r2 := endOfText, endOfText
	// 0 < pos && pos <= len(s)
	if uint(pos-1) < uint(len(s)) {
		r1, _ = decodeLastAt(s, pos)
	}
	// 0 <= pos && pos < len(s)
	if uint(pos) < uint(len(s)) {
		r2, _ = decodeAt(s, pos)
	}
	return newLazyFlag(r1, r2)
}

// match runs the machine over the input starting at pos.
// It reports whether a match was found.
// If so, m.matchcap holds the submatch information.
func (m *machine) match(re *Regexp, s string, pos int) bool {
	startCond := re.cond
	if startCond == ^syntax.EmptyOp(0) { // impossible
		return false
	}
	m.matched = false
	for i := range m.matchcap {
		m.matchcap[i] = -1
	}
	runq, nextq := 0, 1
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
	for {
		if m.qs[runq].n == 0 {
			if startCond&syntax.EmptyBeginText != 0 && pos != 0 {
				// Anchored match, past beginning of text.
				break
			}
			if m.matched {
				// Have match; finished exploring alternatives.
				break
			}
			if len(re.prefix) > 0 && r1 != re.prefixRune {
				// Match requires literal prefix; fast search for it.
				advance := indexAt(s, re.prefix, pos)
				if advance < 0 {
					break
				}
				pos += advance
				r, width = step(s, pos)
				r1, width1 = step(s, pos+width)
			}
		}
		if !m.matched {
			if len(m.matchcap) > 0 {
				m.matchcap[0] = pos
			}
			for k := range m.scratch {
				m.scratch[k] = m.matchcap[k]
			}
			m.add(re, runq, uint32(re.prog.Start), pos, flag, -1)
		}
		flag = newLazyFlag(r, r1)
		m.stepq(re, runq, nextq, pos, pos+width, r, flag)
		if width == 0 {
			break
		}
		if len(m.matchcap) == 0 && m.matched {
			// Found a match and not paying attention
			// to where it is, so any match will do.
			break
		}
		pos += width
		r, width = r1, width1
		if r != endOfText {
			r1, width1 = step(s, pos+width)
		}
		runq, nextq = nextq, runq
	}
	m.clear(nextq)
	return m.matched
}

// clear frees all threads on the thread queue qi.
func (m *machine) clear(qi int) {
	for j := 0; j < m.qs[qi].n; j++ {
		if t := m.qs[qi].t[j]; t >= 0 {
			m.free(t)
		}
	}
	m.qs[qi].n = 0
}

// stepq executes one step of the machine, running each of the threads
// on runq and appending new threads to nextq (Go's machine.step).
// The step processes the rune c (which may be endOfText),
// which starts at position pos and ends at nextPos.
// nextCond gives the setting for the empty-width flags after c.
func (m *machine) stepq(re *Regexp, runq, nextq int, pos, nextPos int, c rune, nextCond lazyFlag) {
	longest := re.longest
	ncap := len(m.matchcap)
	for j := 0; j < m.qs[runq].n; j++ {
		t := m.qs[runq].t[j]
		if t < 0 {
			continue
		}
		if longest && m.matched && ncap > 0 && m.matchcap[0] < m.tcap[t][0] {
			m.free(t)
			continue
		}
		pc := m.tpc[t]
		add := false
		switch re.prog.Inst[pc].Op {
		default:
			panic("bad inst")

		case syntax.InstMatch:
			if ncap > 0 && (!longest || !m.matched || m.matchcap[1] < pos) {
				m.tcap[t][1] = pos
				for k := 0; k < ncap; k++ {
					m.matchcap[k] = m.tcap[t][k]
				}
			}
			if !longest {
				// First-match mode: cut off all lower-priority threads.
				for k := j + 1; k < m.qs[runq].n; k++ {
					if tt := m.qs[runq].t[k]; tt >= 0 {
						m.free(tt)
					}
				}
				m.qs[runq].n = 0
			}
			m.matched = true

		case syntax.InstRune:
			add = re.prog.Inst[pc].MatchRune(c)
		case syntax.InstRune1:
			add = c == re.prog.Inst[pc].Rune[0]
		case syntax.InstRuneAny:
			add = true
		case syntax.InstRuneAnyNotNL:
			add = c != '\n'
		}
		if add {
			for k := 0; k < ncap; k++ {
				m.scratch[k] = m.tcap[t][k]
			}
			t = m.add(re, nextq, re.prog.Inst[pc].Out, nextPos, nextCond, t)
		}
		if t >= 0 {
			m.free(t)
		}
	}
	m.qs[runq].n = 0
}

// add adds an entry to queue qi for pc, unless the queue already has
// such an entry. It also recursively adds an entry for all instructions
// reachable from pc by following empty-width conditions satisfied by
// cond. pos gives the current position in the input. The captures are
// m.scratch (GBC: Go's cap argument); t is a thread that may be reused
// (-1 for none), and add returns it if it was not used.
func (m *machine) add(re *Regexp, qi int, pc uint32, pos int, cond lazyFlag, t int) int {
	for {
		if pc == 0 {
			return t
		}
		if j := m.qs[qi].sparse[pc]; j < uint32(m.qs[qi].n) && m.qs[qi].pc[j] == pc {
			return t
		}

		j := m.qs[qi].n
		m.qs[qi].n++
		m.qs[qi].pc[j] = pc
		m.qs[qi].t[j] = -1
		m.qs[qi].sparse[pc] = uint32(j)

		op := re.prog.Inst[pc].Op
		out := re.prog.Inst[pc].Out
		arg := re.prog.Inst[pc].Arg
		switch op {
		default:
			panic("unhandled")
		case syntax.InstFail:
			return t
		case syntax.InstAlt, syntax.InstAltMatch:
			t = m.add(re, qi, out, pos, cond, t)
			pc = arg
		case syntax.InstEmptyWidth:
			if !cond.match(syntax.EmptyOp(arg)) {
				return t
			}
			pc = out
		case syntax.InstNop:
			pc = out
		case syntax.InstCapture:
			if int(arg) < len(m.scratch) {
				opos := m.scratch[arg]
				m.scratch[arg] = pos
				m.add(re, qi, out, pos, cond, -1)
				m.scratch[arg] = opos
				return t
			}
			pc = out
		case syntax.InstMatch, syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
			if t < 0 {
				t = m.alloc()
			}
			m.tpc[t] = pc
			for k := range m.scratch {
				m.tcap[t][k] = m.scratch[k]
			}
			m.qs[qi].t[j] = t
			return -1
		}
	}
}

// doMatch reports whether s matches the regexp.
func (re *Regexp) doMatch(s string) bool {
	_, ok := re.doExecute(s, 0, 0)
	return ok
}

// doExecute finds the leftmost match in s at or after pos and returns
// the positions of its first ncap/2 subexpressions; ok reports whether
// there was a match (GBC: Go returns nil for none).
func (re *Regexp) doExecute(s string, pos int, ncap int) (cap []int, ok bool) {
	if len(s) < re.minInputLen {
		return nil, false
	}
	if re.hasOnePass {
		return re.doOnePass(s, pos, ncap)
	}
	if len(s) < re.maxBitStateLen {
		return re.backtrack(s, pos, ncap)
	}

	m := newMachine(re, ncap)
	if !m.match(re, s, pos) {
		return nil, false
	}
	//gbc:take
	cap = m.matchcap
	return cap, true
}
