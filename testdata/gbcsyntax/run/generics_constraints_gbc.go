//go:build gbc

package main

// Constraints that refer to type parameters in GBC's borrowing forms
// (docs/design/0026-borrowing-generics.md): Max over a borrowed slice of
// any cmp.Ordered element (strings are cloned, not copied), Min over a
// self-referential Lesser[T] taking references, and a lifetime-annotated
// generic result inferred through a ~[]E constraint.

import (
	"cmp"
	"fmt"
)

func Max[S ~[]E, E cmp.Ordered](s ref[S]) E {
	best := 0
	for i := range *s {
		if (*s)[i] > (*s)[best] {
			best = i
		}
	}
	return clone((*s)[best])
}

type Lesser[T any] interface {
	Less(o ref[T]) bool
}

func Min[T Lesser[T]](a, b ref[T]) ref[T] {
	if b.Less(a) {
		return b
	}
	return a
}

type Card struct {
	rank int
	name string
}

func (c ref[Card]) Less(o ref[Card]) bool { return c.rank < o.rank }

// Largest returns a reference into s, so s stays borrowed while it is used.
func Largest[S ~[]E, E cmp.Ordered, a lifetime](s ref[S, a]) ref[E, a] {
	best := 0
	for i := range *s {
		if (*s)[i] > (*s)[best] {
			best = i
		}
	}
	return &(*s)[best]
}

type Names []string

func main() {
	words := []string{"pear", "apple", "quince", "fig"}
	fmt.Println(Max(&words), words)
	nums := []float64{2.5, -1, 9.75}
	fmt.Println(Max(&nums))

	ace, two := Card{14, "ace"}, Card{2, "two"}
	low := Min(&ace, &two)
	fmt.Println(low.name, low.rank)

	ns := Names{"x", "zed", "y"}
	top := Largest(&ns)
	fmt.Println(*top, len(ns))
}
