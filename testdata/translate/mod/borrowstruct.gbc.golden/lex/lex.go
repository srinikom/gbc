// Package lex declares a borrowing struct (a cursor over a byte slice
// owned by its caller, set through the exported field Src): it becomes
// Lexer[a] with a view field, and main's code using it keeps the
// lifetime (0025, 0031 decision 1). Whether it borrows is decided in this
// package (M49 rule 2): main's stores do not decide it, //gbc:borrows does.
package lex

//gbc:borrows
type Lexer[a lifetime] struct {
	Src view[byte, a]
	pos int
}

func (l ref[Lexer[a]]) peek() byte {
	if l.pos < len(l.Src) {
		return l.Src[l.pos]
	}
	return 0
}

// Word returns the next space-separated word as a sub-slice of Src.
func (l mut[Lexer[a]]) Word() view[byte, a] {
	for l.peek() == ' ' {
		l.pos++
	}
	start := l.pos
	for l.pos < len(l.Src) && l.Src[l.pos] != ' ' {
		l.pos++
	}
	return l.Src[start:l.pos]
}

func (l ref[Lexer[a]]) Rest() view[byte, a] { return l.Src[l.pos:] }
