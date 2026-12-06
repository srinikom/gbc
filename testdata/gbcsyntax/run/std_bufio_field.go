//go:build gbc

package main

// Another package's borrowing struct as a field, instantiated with the
// struct's lifetime (bufio.Reader[a], M75: textproto.Reader's shape).

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

type lines[a lifetime] struct {
	br bufio.Reader[a]
	n  int
}

func newLines[a lifetime](r ref[io.Reader, a]) lines[a] {
	return lines[a]{br: bufio.NewReader(r)}
}

func (l mut[lines[a]]) next() (string, bool) {
	s, err := l.br.ReadString('\n')
	if err != nil && s == "" {
		return "", false
	}
	l.n++
	return strings.TrimSuffix(&s, &"\n"), true
}

func main() {
	sr := strings.NewReader("one\ntwo\nthree")
	l := newLines(&sr)
	for {
		s, ok := l.next()
		if !ok {
			break
		}
		fmt.Println(l.n, s)
	}
}

// The equivalent Go program:
//
//	type lines struct {
//		br *bufio.Reader
//		n  int
//	}
//
//	func newLines(r io.Reader) *lines { return &lines{br: bufio.NewReader(r)} }
//
//	func (l *lines) next() (string, bool) {
//		s, err := l.br.ReadString('\n')
//		if err != nil && s == "" {
//			return "", false
//		}
//		l.n++
//		return strings.TrimSuffix(s, "\n"), true
//	}
//
//	func main() {
//		l := newLines(strings.NewReader("one\ntwo\nthree"))
//		for {
//			s, ok := l.next()
//			if !ok {
//				break
//			}
//			fmt.Println(l.n, s)
//		}
//	}
