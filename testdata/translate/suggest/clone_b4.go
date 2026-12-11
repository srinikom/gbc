// B4: a borrowing struct in an interface (x/mod/modfile), M96 repro
// (progress/M96-corpus-triage.md): the struct borrows only through one
// slice field of copyable elements, so every rejection suggests
// //gbc:clone above that field (M97 T2, docs/design/0073-borrowing-
// struct-shapes.md decision 3); TestCloneFieldSuggestions applies it
// with gbc translate -w and runs the program against go run.
package main

import "fmt"

type Expr interface{ Span() int }

type Line struct {
	Token []string
}

func (l *Line) Span() int { return len(l.Token) }

func (l *Line) set(toks []string) { l.Token = toks[1:] }

func main() {
	l := new(Line) // CANNOT "add //gbc:clone above field Line.Token (line 14) to own copies of the slices stored into it"
	l.set([]string{"require", "x", "v1"})
	var stmts []Expr
	stmts = append(stmts, l)     // CANNOT "add //gbc:clone above field Line.Token (line 14) to own copies of the slices stored into it"
	fmt.Println(stmts[0].Span()) // 2
}
