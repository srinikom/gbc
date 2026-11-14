package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type TokenKind int

const (
	Num TokenKind = iota
	Op
	LParen
	RParen
	End
)

type Token struct {
	Kind TokenKind
	Text string
	Val  float64
}

type Lexer struct {
	src string
	pos int
}

func (l *Lexer) Next() (Token, error) {
	for l.pos < len(l.src) && l.src[l.pos] == ' ' {
		l.pos++
	}
	if l.pos >= len(l.src) {
		return Token{Kind: End}, nil
	}
	c := rune(l.src[l.pos])
	switch {
	case unicode.IsDigit(c) || c == '.':
		start := l.pos
		for l.pos < len(l.src) && (unicode.IsDigit(rune(l.src[l.pos])) || l.src[l.pos] == '.') {
			l.pos++
		}
		text := l.src[start:l.pos]
		v, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return Token{}, fmt.Errorf("bad number %q", text)
		}
		return Token{Kind: Num, Text: text, Val: v}, nil
	case strings.ContainsRune("+-*/", c):
		l.pos++
		return Token{Kind: Op, Text: string(c)}, nil
	case c == '(':
		l.pos++
		return Token{Kind: LParen, Text: "("}, nil
	case c == ')':
		l.pos++
		return Token{Kind: RParen, Text: ")"}, nil
	}
	return Token{}, fmt.Errorf("unexpected %q at %d", string(c), l.pos)
}

type Parser struct {
	toks []Token
	i    int
}

func Tokenize(s string) ([]Token, error) {
	l := &Lexer{src: s}
	var toks []Token
	for {
		t, err := l.Next()
		if err != nil {
			return nil, err
		}
		toks = append(toks, t)
		if t.Kind == End {
			return toks, nil
		}
	}
}

func (p *Parser) peek() Token { return p.toks[p.i] }

func (p *Parser) expr() (float64, error) {
	v, err := p.term()
	if err != nil {
		return 0, err
	}
	for p.peek().Kind == Op && (p.peek().Text == "+" || p.peek().Text == "-") {
		op := p.peek().Text
		p.i++
		r, err := p.term()
		if err != nil {
			return 0, err
		}
		if op == "+" {
			v += r
		} else {
			v -= r
		}
	}
	return v, nil
}

func (p *Parser) term() (float64, error) {
	v, err := p.factor()
	if err != nil {
		return 0, err
	}
	for p.peek().Kind == Op && (p.peek().Text == "*" || p.peek().Text == "/") {
		op := p.peek().Text
		p.i++
		r, err := p.factor()
		if err != nil {
			return 0, err
		}
		if op == "*" {
			v *= r
		} else {
			if r == 0 {
				return 0, errors.New("division by zero")
			}
			v /= r
		}
	}
	return v, nil
}

func (p *Parser) factor() (float64, error) {
	t := p.peek()
	switch t.Kind {
	case Num:
		p.i++
		return t.Val, nil
	case LParen:
		p.i++
		v, err := p.expr()
		if err != nil {
			return 0, err
		}
		if p.peek().Kind != RParen {
			return 0, errors.New("missing )")
		}
		p.i++
		return v, nil
	case Op:
		if t.Text == "-" {
			p.i++
			v, err := p.factor()
			return -v, err
		}
	}
	return 0, fmt.Errorf("unexpected token %q", t.Text)
}

func Eval(s string) (float64, error) {
	toks, err := Tokenize(s)
	if err != nil {
		return 0, err
	}
	p := &Parser{toks: toks}
	v, err := p.expr()
	if err != nil {
		return 0, err
	}
	if p.peek().Kind != End {
		return 0, fmt.Errorf("trailing %q", p.peek().Text)
	}
	return v, nil
}

func main() {
	for _, s := range []string{"1 + 2 * 3", "(1 + 2) * 3", "-4 / (2 - 2)", "2 * (3 + 4) - 10 / 4", "3 $ 4", "1.5 * 4)", "((2))"} {
		v, err := Eval(s)
		if err != nil {
			fmt.Printf("%-22s error: %v\n", s, err)
			continue
		}
		fmt.Printf("%-22s = %g\n", s, v)
	}
}
