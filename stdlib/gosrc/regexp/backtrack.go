// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// backtrack is a regular expression search with submatch
// tracking for small regular expressions and texts. It allocates
// a bit vector with (length of input) * (length of prog) bits,
// to make sure it never explores the same (character position, instruction)
// state multiple times. This limits the search to run in time linear in
// the length of the test.
//
// backtrack is a fast replacement for the NFA code on small
// regexps when onepass cannot be used.
//
// GBC: Go's backtracker with the bit state made for each search (Go
// pools it), the job stack's length kept in njobs, and Go's gotos
// written as an inner loop.

package regexp

import (
	"regexp/syntax"
)

// A job is an entry on the backtracker's job stack. It holds
// the instruction pc and the position in the input.
type job struct {
	pc  uint32
	arg bool
	pos int
}

const (
	visitedBits        = 32
	maxBacktrackProg   = 500        // len(prog.Inst) <= max
	maxBacktrackVector = 256 * 1024 // bit vector size <= max (bits)
)

// bitState holds state for the backtracker.
type bitState struct {
	end      int
	cap      []int
	matchcap []int
	jobs     []job
	njobs    int
	visited  []uint32
}

// maxBitStateLen returns the maximum length of a string to search with
// the backtracker using prog.
func maxBitStateLen(prog *syntax.Prog) int {
	if !shouldBacktrack(prog) {
		return 0
	}
	return maxBacktrackVector / len(prog.Inst)
}

// shouldBacktrack reports whether the program is too
// long for the backtracker to run.
func shouldBacktrack(prog *syntax.Prog) bool {
	return len(prog.Inst) <= maxBacktrackProg
}

// newBitState returns the backtracker state for an input ending at
// end with ncap captures (Go's reset).
func newBitState(prog *syntax.Prog, end int, ncap int) bitState {
	var b bitState
	b.end = end
	b.jobs = make([]job, 0, 256)
	visitedSize := (len(prog.Inst)*(end+1) + visitedBits - 1) / visitedBits
	b.visited = make([]uint32, visitedSize)
	b.cap = make([]int, ncap)
	for i := range b.cap {
		b.cap[i] = -1
	}
	b.matchcap = make([]int, ncap)
	for i := range b.matchcap {
		b.matchcap[i] = -1
	}
	return b
}

// shouldVisit reports whether the combination of (pc, pos) has not
// been visited yet.
func (b *bitState) shouldVisit(pc uint32, pos int) bool {
	n := uint(int(pc)*(b.end+1) + pos)
	bit := uint32(1) << (n & (visitedBits - 1))
	if b.visited[n/visitedBits]&bit != 0 {
		return false
	}
	b.visited[n/visitedBits] |= bit
	return true
}

// push pushes (pc, pos, arg) onto the job stack if it should be
// visited.
func (b *bitState) push(re *Regexp, pc uint32, pos int, arg bool) {
	// Only check shouldVisit when arg is false.
	// When arg is true, we are continuing a previous visit.
	if re.prog.Inst[pc].Op != syntax.InstFail && (arg || b.shouldVisit(pc, pos)) {
		j := job{pc: pc, arg: arg, pos: pos}
		if b.njobs < len(b.jobs) {
			b.jobs[b.njobs] = j
		} else {
			b.jobs = append(b.jobs, j)
		}
		b.njobs++
	}
}

// tryBacktrack runs a backtracking search starting at pos.
func (re *Regexp) tryBacktrack(b *bitState, s string, pc uint32, pos int) bool {
	longest := re.longest

	b.push(re, pc, pos, false)
	for b.njobs > 0 {
		b.njobs--
		l := b.njobs
		// Pop job off the stack.
		pc := b.jobs[l].pc
		pos := b.jobs[l].pos
		arg := b.jobs[l].arg

		// Go: rather than push and pop, code that is going to push and
		// continue the loop updates pc, pos and arg and jumps to
		// CheckAndLoop (here: continues the inner loop with check set).
		check := false
	Inner:
		for {
			if check && !b.shouldVisit(pc, pos) {
				break Inner
			}
			check = true

			op := re.prog.Inst[pc].Op
			out := re.prog.Inst[pc].Out
			iarg := re.prog.Inst[pc].Arg
			switch op {
			default:
				panic("bad inst")
			case syntax.InstFail:
				panic("unexpected InstFail")
			case syntax.InstAlt:
				// Cannot just
				//   b.push(inst.Out, pos, false)
				//   b.push(inst.Arg, pos, false)
				// If during the processing of inst.Out, we encounter
				// inst.Arg via another path, we want to process it then.
				// Pushing it here will inhibit that. Instead, re-push
				// inst with arg==true as a reminder to push inst.Arg out
				// later.
				if arg {
					// Finished inst.Out; try inst.Arg.
					arg = false
					pc = iarg
				} else {
					b.push(re, pc, pos, true)
					pc = out
				}

			case syntax.InstAltMatch:
				// One opcode consumes runes; the other leads to match.
				switch re.prog.Inst[out].Op {
				case syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
					// inst.Arg is the match.
					b.push(re, iarg, pos, false)
					pc = iarg
					pos = b.end
					continue Inner
				}
				// inst.Out is the match - non-greedy
				end := b.end
				b.push(re, out, end, false)
				pc = out

			case syntax.InstRune:
				r, width := step(s, pos)
				if !re.prog.Inst[pc].MatchRune(r) {
					break Inner
				}
				pos += width
				pc = out

			case syntax.InstRune1:
				r, width := step(s, pos)
				if r != re.prog.Inst[pc].Rune[0] {
					break Inner
				}
				pos += width
				pc = out

			case syntax.InstRuneAnyNotNL:
				r, width := step(s, pos)
				if r == '\n' || r == endOfText {
					break Inner
				}
				pos += width
				pc = out

			case syntax.InstRuneAny:
				r, width := step(s, pos)
				if r == endOfText {
					break Inner
				}
				pos += width
				pc = out

			case syntax.InstCapture:
				if arg {
					// Finished inst.Out; restore the old value.
					b.cap[iarg] = pos
					break Inner
				}
				if iarg < uint32(len(b.cap)) {
					// Capture pos to register, but save old value.
					old := b.cap[iarg]
					b.push(re, pc, old, true) // come back when we're done.
					b.cap[iarg] = pos
				}
				pc = out

			case syntax.InstEmptyWidth:
				flag := context(s, pos)
				if !flag.match(syntax.EmptyOp(iarg)) {
					break Inner
				}
				pc = out

			case syntax.InstNop:
				pc = out

			case syntax.InstMatch:
				// We found a match. If the caller doesn't care
				// where the match is, no point going further.
				if len(b.cap) == 0 {
					return true
				}

				// Record best match so far.
				// Only need to check end point, because this entire
				// call is only considering one start position.
				if len(b.cap) > 1 {
					b.cap[1] = pos
				}
				if old := b.matchcap[1]; old == -1 || (longest && pos > 0 && pos > old) {
					for k := range b.matchcap {
						b.matchcap[k] = b.cap[k]
					}
				}

				// If going for first match, we're done.
				if !longest {
					return true
				}

				// If we used the entire text, no longer match is possible.
				if pos == b.end {
					return true
				}

				// Otherwise, continue on in hope of a longer match.
				break Inner
			}
		}
	}

	return longest && len(b.matchcap) > 1 && b.matchcap[1] >= 0
}

// backtrack runs a backtracking search of prog on the input starting at pos.
func (re *Regexp) backtrack(s string, pos int, ncap int) ([]int, bool) {
	startCond := re.cond
	if startCond == ^syntax.EmptyOp(0) { // impossible
		return nil, false
	}
	if startCond&syntax.EmptyBeginText != 0 && pos != 0 {
		// Anchored match, past beginning of text.
		return nil, false
	}

	end := len(s)
	b := newBitState(re.prog, end, ncap)

	// Anchored search must start at the beginning of the input
	if startCond&syntax.EmptyBeginText != 0 {
		if len(b.cap) > 0 {
			b.cap[0] = pos
		}
		if !re.tryBacktrack(&b, s, uint32(re.prog.Start), pos) {
			return nil, false
		}
	} else {

		// Unanchored search, starting from each possible text position.
		// Notice that we have to try the empty string at the end of
		// the text, so the loop condition is pos <= end, not pos < end.
		// This looks like it's quadratic in the size of the text,
		// but we are not clearing visited between calls to TrySearch,
		// so no work is duplicated and it ends up still being linear.
		width := -1
		found := false
		for ; pos <= end && width != 0; pos += width {
			if len(re.prefix) > 0 {
				// Match requires literal prefix; fast search for it.
				advance := indexAt(s, re.prefix, pos)
				if advance < 0 {
					return nil, false
				}
				pos += advance
			}

			if len(b.cap) > 0 {
				b.cap[0] = pos
			}
			if re.tryBacktrack(&b, s, uint32(re.prog.Start), pos) {
				// Match must be leftmost; done.
				found = true
				break
			}
			_, width = step(s, pos)
		}
		if !found {
			return nil, false
		}
	}

	//gbc:take
	matchcap := b.matchcap
	return matchcap, true
}
