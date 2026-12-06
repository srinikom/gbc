package driver_test

import "testing"

// TestStdDifferentialText: text/tabwriter and text/scanner (M70 T6),
// lowered from Go's source. tabwriter: 12 texts (cells, empty and
// trailing cells, escapes, HTML, \v and \f, UTF-8, no final newline)
// under AlignRight, Debug, DiscardEmptyColumns, FilterHTML|StripEscape,
// TabIndent, minwidth and '.' or '\t' padding; repeated Flush; a writer
// failing after 0, 3, 10 and 1000 bytes (Write's count and error, the
// state left for the next Flush) and a short writer. scanner: 8 sources
// under three Mode/Whitespace sets (tokens, TokenText, positions,
// ErrorCount and the error messages on standard error), Peek/Next,
// TokenString and Position.
func TestStdDifferentialText(t *testing.T) {
	goDiffRunStderr(t, textDiffProg, true)
}

const textDiffProg = `package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"text/scanner"
	"text/tabwriter"
)

func tab(minwidth, tabwidth, padding int, padchar byte, flags uint, text string) {
	var b bytes.Buffer
	w := tabwriter.NewWriter(&b, minwidth, tabwidth, padding, padchar, flags)
	fmt.Fprint(w, text)
	err := w.Flush()
	fmt.Printf("%q %v\n", b.String(), err)
}

func tabs() {
	texts := []string{
		"a\tb\tc\naa\tbbb\tc\naaaa\tb\tccccc\n",
		"x\ty\n\nlonger cell\tz\tw\n",
		"1\t22\t333\t\n4444\t55555\t\n",
		"no tabs at all\n",
		"trailing\t\n\t\tleading\n",
		"esc\xffaped\ttext\xff\tc\n",
		"html &amp; <b>bold</b>\tx\n",
		"a\vb\vc\n",
		"a\fb\tc\n",
		"héllo\twörld\t世界\n",
		"",
		"no newline\tat end",
	}
	flagsets := []uint{0, tabwriter.AlignRight, tabwriter.Debug, tabwriter.DiscardEmptyColumns, tabwriter.FilterHTML | tabwriter.StripEscape, tabwriter.TabIndent, tabwriter.AlignRight | tabwriter.Debug}
	for _, t := range texts {
		for _, f := range flagsets {
			tab(0, 8, 1, ' ', f, t)
		}
		tab(5, 0, 2, '.', 0, t)
		tab(0, 4, 0, '\t', 0, t)
	}
	var b bytes.Buffer
	w := tabwriter.NewWriter(&b, 4, 8, 1, '-', tabwriter.AlignRight)
	fmt.Fprintln(w, "a\tbb\tccc\t")
	fmt.Fprintln(w, "dddd\te\tf\t")
	w.Flush()
	fmt.Fprintln(w, "g\th\t")
	w.Flush()
	fmt.Printf("%q\n", b.String())
	for _, lim := range []int{0, 3, 10, 1000} {
		fw := failW{limit: lim}
		w := tabwriter.NewWriter(&fw, 0, 8, 1, ' ', tabwriter.Debug)
		n, err := fmt.Fprint(w, "aa\tb\nccc\td\n\nlast\tx")
		fmt.Println(n, err)
		_, err = w.Write([]byte("ab\fcd\tef\f"))
		fmt.Println(err)
		err = w.Flush()
		fmt.Printf("%v %q\n", err, fw.got.String())
		err = w.Flush()
		fmt.Println(err)
	}
	short := shortW{}
	w2 := tabwriter.NewWriter(&short, 0, 8, 1, ' ', 0)
	fmt.Fprint(w2, "a\tb\n")
	fmt.Println(w2.Flush())
}

// failW fails after limit bytes; Write has a shared receiver (GBC:
// the tabwriter borrows its output as a shared io.Writer).
type failW struct {
	limit int
	got   bytes.Buffer
}

func (f *failW) Write(p []byte) (int, error) {
	left := f.limit - f.got.Len()
	if len(p) > left {
		f.got.Write(p[:left])
		return left, errors.New("disk full")
	}
	f.got.Write(p)
	return len(p), nil
}

type shortW struct{}

func (s shortW) Write(p []byte) (int, error) {
	return len(p) / 2, nil
}

func scan(src string, mode uint, ws uint64) {
	var s scanner.Scanner
	s.Init(strings.NewReader(src))
	s.Filename = "in"
	if mode != 0 {
		s.Mode = mode
	}
	if ws != 0 {
		s.Whitespace = ws
	}
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		fmt.Printf("%s %s %q|", s.Position, scanner.TokenString(tok), s.TokenText())
	}
	fmt.Println()
	fmt.Println(s.ErrorCount, s.Pos())
}

func scans() {
	srcs := []string{
		"x := 3.14 + 0x1F * 'a' // comment\n\"str\\n\" ` + "`" + `raw\nstr` + "`" + ` /* block */ y",
		"if a >= b { return -1e10 } else { c++ }",
		"0b1010 0o17 017 1_000 .5 1e+ 0x 08 'ab' '\\z' \"unterminated",
		"héllo wörld λ := 世界",
		"/* unterminated comment",
		"a\tb\nc\r\nd",
		"",
		"0x1p-2 1.e3 .e 9.",
	}
	for i := range srcs {
		scan(srcs[i], 0, 0)
		scan(srcs[i], scanner.ScanIdents|scanner.ScanInts|scanner.ScanComments, 0)
		scan(srcs[i], scanner.GoTokens&^scanner.SkipComments, scanner.GoWhitespace&^(1<<'\n'))
	}
	var s scanner.Scanner
	s.Init(strings.NewReader("abc"))
	fmt.Printf("%c %c %c %c %c\n", s.Peek(), s.Next(), s.Next(), s.Peek(), s.Next())
	fmt.Println(s.Next() == scanner.EOF, s.Pos())
	for _, t := range []rune{scanner.EOF, scanner.Ident, scanner.Int, scanner.Float, scanner.Char, scanner.String, scanner.RawString, scanner.Comment, 'x', '\n', 0x10000} {
		fmt.Print(scanner.TokenString(t), " ")
	}
	fmt.Println()
	p := scanner.Position{Filename: "f", Line: 2, Column: 3}
	fmt.Println(p.String(), p.IsValid(), scanner.Position{}.String())
}

func main() {
	tabs()
	scans()
}
`
