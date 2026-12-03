package translate

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"sort"
	"strings"
)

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

// loweredWire is the stored form of a Lowered (EncodeLowered).
type loweredWire struct {
	GoFile, Name, Pkg string
	Src               []byte
	Segs              [][4]int // out, in, n, inserted (0/1)
}

// EncodeLowered serializes lowered files with their position maps (the
// lowering cache, M47 T12).
func EncodeLowered(ls []*Lowered) ([]byte, error) {
	ws := make([]loweredWire, len(ls))
	for i, l := range ls {
		w := loweredWire{GoFile: l.GoFile, Name: l.Name, Pkg: l.Pkg, Src: l.Src}
		for _, s := range l.r.segs {
			ins := 0
			if s.inserted {
				ins = 1
			}
			w.Segs = append(w.Segs, [4]int{s.out, s.in, s.n, ins})
		}
		ws[i] = w
	}
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(ws); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// DecodeLowered restores EncodeLowered's files; goSrc returns the
// current contents of a Go file (the caller has checked they are the
// ones the files were lowered from).
func DecodeLowered(data []byte, goSrc func(name string) ([]byte, error)) ([]*Lowered, error) {
	var ws []loweredWire
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&ws); err != nil {
		return nil, err
	}
	out := make([]*Lowered, len(ws))
	for i, w := range ws {
		src, err := goSrc(w.GoFile)
		if err != nil {
			return nil, err
		}
		r := &rendered{}
		r.text.Write(w.Src)
		for _, s := range w.Segs {
			if s[0] < 0 || s[2] < 0 || s[0]+s[2] > len(w.Src) || s[1] < 0 || (s[3] == 0 && s[1]+s[2] > len(src)) {
				return nil, fmt.Errorf("lowered %s: segment out of range", w.Name)
			}
			r.segs = append(r.segs, seg{out: s[0], in: s[1], n: s[2], inserted: s[3] == 1})
		}
		out[i] = &Lowered{GoFile: w.GoFile, Name: w.Name, Pkg: w.Pkg, Src: w.Src, r: r, goSrc: src}
	}
	return out, nil
}

// Explain returns the GBC form of a Go line (M47 T14, -explain): the
// lowered lines holding text of goLine or text inserted for it, and the
// lowered signature of the function they are in ("" outside a function,
// or when goLine is the function's own first line).
func (l *Lowered) Explain(goLine int) (decl string, lines []string) {
	goStarts := []int{0}
	for i, c := range l.goSrc {
		if c == '\n' {
			goStarts = append(goStarts, i+1)
		}
	}
	lineOf := func(off int) int { return sort.SearchInts(goStarts, off+1) } // 1-based
	first := -1
	start := 0
	for start <= len(l.Src) {
		end := bytes.IndexByte(l.Src[start:], '\n')
		if end < 0 {
			end = len(l.Src)
		} else {
			end += start
		}
		for off := start; off < end; off++ {
			if c := l.Src[off]; c == ' ' || c == '\t' {
				continue
			}
			if g, _ := l.GoOffset(off); lineOf(g) == goLine {
				lines = append(lines, withoutComment(l.Src[start:end]))
				if first < 0 {
					first = off
				}
				break
			}
		}
		start = end + 1
	}
	if first < 0 {
		return "", nil
	}
	f, err := parser.ParseFile(token.NewFileSet(), "", l.Src, parser.SkipObjectResolution)
	if err != nil {
		return "", lines
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || int(fd.Pos())-1 > first || first >= int(fd.End())-1 {
			continue
		}
		if g, _ := l.GoOffset(int(fd.Pos()) - 1); lineOf(g) == goLine {
			return "", lines // the error is on the declaration itself
		}
		return "func " + funcSig(fd), lines
	}
	return "", lines
}

// withoutComment returns a line of Go syntax without its comments,
// trimmed (scanned, so "//" inside a string literal stays).
func withoutComment(line []byte) string {
	var sc scanner.Scanner
	fs := token.NewFileSet()
	sc.Init(fs.AddFile("", -1, len(line)), line, nil, scanner.ScanComments)
	var b strings.Builder
	last := 0
	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF {
			break
		}
		off := int(pos) - 1
		if tok == token.COMMENT {
			b.Write(line[last:off])
			last = off + len(lit)
		}
	}
	b.Write(line[last:])
	return strings.TrimSpace(b.String())
}
