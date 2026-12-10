// gocompat
// exit: 2
// stderr: panic: runtime error: invalid memory address or nil pointer dereference

// Function parameters that are nil-able owning closures (docs/design/
// 0072-translator-corpus-gaps-4.md decision 7c, 7d): getopt's
// Getopt(args, nil) with the callee's fn == nil default, difflib's
// NewMatcherWithJunk storing isJunk and testing m.IsJunk != nil, a
// named function and capture-free and capturing literals passed for
// them, and a nil function parameter called (Go's panic and exit
// status; a recovered one first).
package main

import (
	"fmt"
	"strings"
)

type Option struct{ name string }

type Set struct{ seen []string }

func (s *Set) Getopt(args []string, fn func(Option) bool) error {
	if fn == nil {
		fn = func(Option) bool { return true }
	}
	for _, a := range args {
		if !fn(Option{a}) {
			return fmt.Errorf("stopped at %s", a)
		}
		s.seen = append(s.seen, a)
	}
	return nil
}

type SequenceMatcher struct {
	IsJunk func(string) bool
	a      []string
	junk   map[string]bool
}

func NewMatcherWithJunk(a []string, isJunk func(string) bool) *SequenceMatcher {
	m := SequenceMatcher{IsJunk: isJunk, junk: map[string]bool{}}
	m.a = a
	if m.IsJunk != nil {
		for _, s := range m.a {
			if m.IsJunk(s) {
				m.junk[s] = true
			}
		}
	}
	return &m
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func apply(n int, f func(int) int) int {
	if f == nil {
		return n
	}
	return f(n)
}

func call(f func() string) string { return f() }

func recovered() {
	defer func() { fmt.Println("recovered:", recover()) }()
	fmt.Println(call(nil))
}

func main() {
	s := &Set{}
	fmt.Println(s.Getopt([]string{"-a", "-b"}, nil), s.seen)
	stop := "-c"
	fmt.Println(s.Getopt([]string{"x", "-c", "y"}, func(o Option) bool { return o.name != stop }), s.seen)

	m := NewMatcherWithJunk([]string{"x", " ", "y", "\t"}, blank)
	fmt.Println(len(m.junk), m.junk[" "], m.IsJunk("z"))
	m2 := NewMatcherWithJunk([]string{"x"}, nil)
	fmt.Println(len(m2.junk), m2.IsJunk == nil)
	min := 2
	m3 := NewMatcherWithJunk([]string{"ab", "abc", "a"}, func(s string) bool { return len(s) < min })
	fmt.Println(len(m3.junk), m3.junk["a"])

	k := 10
	fmt.Println(apply(5, nil), apply(5, func(n int) int { return n * k }))
	recovered()
	fmt.Println(call(nil))
}
