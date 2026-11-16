package main

// Variadic parameters whose elements the body writes (and keeps none of)
// become mutview[T] parameters (M22, docs/design/0024-go-compat-gaps.md
// decision 6): f(k, s...) passes mut(s[:]), f(k, a, b) a mutable view of
// a temporary array whose writes are discarded, as Go's are.

import (
	"fmt"
	"strings"
)

func scale(k float64, xs ...float64) {
	for i := range xs {
		xs[i] *= k
	}
}

func scaleTwice(k float64, xs ...float64) {
	scale(k, xs...)
	scale(k, xs...)
}

func upper(words ...string) int {
	n := 0
	for i := range words {
		words[i] = strings.ToUpper(words[i])
		n += len(words[i])
	}
	return n
}

func sum(xs ...float64) float64 {
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t
}

type Log struct{ lines []string }

func (l *Log) add(prefix string, parts ...string) {
	for i := range parts {
		parts[i] = prefix + parts[i]
	}
	l.lines = append(l.lines, strings.Join(parts, ","))
}

func keep(xs ...int) []int { return xs }

func main() {
	s := []float64{1, 2, 3}
	scale(2, s...)
	fmt.Println(s)
	scale(3, 4, 5) // a temporary: the writes are discarded
	scale(1)
	scaleTwice(10, s...)
	fmt.Println(s, sum(s...))

	ws := []string{"go", "gbc"}
	fmt.Println(upper(ws...), ws)
	fmt.Println(upper("a", "bc"))

	var l Log
	l.add("x-", "a", "b")
	names := []string{"p", "q"}
	l.add("y-", names...)
	fmt.Println(l.lines, names)

	k := keep(1, 2, 3)
	fmt.Println(k, len(k))
}
