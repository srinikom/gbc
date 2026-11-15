package main

import (
	"fmt"
	"strings"
)

// Ownership of variadic arguments (M17): f(a, b) moves the arguments into
// a temporary array that is destroyed at the end of the statement, also
// when the callee panics; f(s...) borrows s.

type T struct{ name string }

func (t mut[T]) Drop() { fmt.Println("drop", t.name) }

func names(ts ...T) string {
	out := ""
	for i := range ts {
		out += ts[i].name
	}
	return out
}

func join(sep ref[string], parts ...string) string {
	out := ""
	for i := range parts {
		if i > 0 {
			out += *sep
		}
		out += strings.ToUpper(&parts[i])
	}
	return out
}

func boom(ts ...T) int {
	if len(ts) > 1 {
		panic("too many")
	}
	return len(ts)
}

func safe() {
	defer func() {
		r := recover()
		fmt.Println("recovered:", r)
	}()
	fmt.Println(boom(T{"p1"}, T{"p2"}))
}

type Log struct{ lines []string }

func (l mut[Log]) Addf(format ref[string], args ...any) {
	l.lines = append(l.lines, fmt.Sprintf(*format, args...))
}

func main() {
	fmt.Println(names(T{"a"}, T{"b"}), "<- printed before a and b are dropped")
	fmt.Println("next statement")
	ts := []T{{"x"}, {"y"}}
	fmt.Println(names(ts...), len(ts)) // borrowed: ts keeps its elements
	ws := []string{"go", "gbc"}
	fmt.Println(join(&"+", ws...), join(&", ", "a", "b"), len(ws))
	safe()
	var l Log
	l.Addf(&"%d/%d", 1, 2)
	l.Addf(&"%s=%v", "k", &T{"boxed"})
	fmt.Println(l.lines)
	fmt.Println("end")
}
