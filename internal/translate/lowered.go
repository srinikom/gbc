package translate

import "sort"

// Lowered is one translated file before formatting (0040 decision 1, M47
// T3). Its GBC text is built by source edits of the Go input
// (edit.go), so every byte maps back to an offset of the Go file:
// copied text to the same text, inserted text (borrows, clones,
// temporaries) to the input offset it was inserted at.
type Lowered struct {
	GoFile string // the Go input file, as given or found
	Name   string // output name: the key of the file in Result.Files
	Pkg    string // import path of the file's package ("main" outside a module)
	Src    []byte // GBC source, unformatted (the map is byte-exact)

	r     *rendered
	goSrc []byte
}

// GoOffset maps a byte offset of Src to the offset of GoFile it came
// from. inserted reports text the translator added; it maps to the input
// offset where it was inserted.
func (l *Lowered) GoOffset(off int) (goOff int, inserted bool) {
	r := l.r
	i := sort.Search(len(r.segs), func(i int) bool { return r.segs[i].out+r.segs[i].n > off })
	if i == len(r.segs) {
		if len(r.segs) == 0 {
			return 0, false
		}
		s := r.segs[len(r.segs)-1]
		return s.in + s.n, false
	}
	s := r.segs[i]
	if s.inserted || off < s.out {
		return s.in, s.inserted
	}
	return s.in + (off - s.out), false
}

// GoPosition maps a 1-based line and column of Src to the line and
// column of GoFile (columns count bytes, as go/token does). Positions
// past the end map to the end of the Go file.
func (l *Lowered) GoPosition(line, col int) (goLine, goCol int, inserted bool) {
	off := offsetOf(l.Src, line, col)
	g, ins := l.GoOffset(off)
	gl, gc := lineCol(l.goSrc, g)
	return gl, gc, ins
}

// offsetOf converts a 1-based line and column of src to a byte offset.
func offsetOf(src []byte, line, col int) int {
	off, l := 0, 1
	for off < len(src) && l < line {
		if src[off] == '\n' {
			l++
		}
		off++
	}
	off += col - 1
	if off > len(src) {
		off = len(src)
	}
	if off < 0 {
		off = 0
	}
	return off
}

// lineCol converts a byte offset of src to a 1-based line and column.
func lineCol(src []byte, off int) (int, int) {
	if off > len(src) {
		off = len(src)
	}
	line, start := 1, 0
	for i := 0; i < off; i++ {
		if src[i] == '\n' {
			line++
			start = i + 1
		}
	}
	return line, off - start + 1
}
