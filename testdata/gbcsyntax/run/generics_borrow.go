//go:build gbc

package main

// Borrowing generics (docs/design/0026-borrowing-generics.md): a generic
// iterator over a view advanced while earlier elements are in use, a
// generic function whose result borrows only its first argument, and a
// generic borrowing struct with Drop recording its destruction.
//
// The iterator and Larger have a Go form since M59 (//gbc:borrows and
// //gbc:result on generic declarations): testdata/run/generic_borrows.go.
// Tally stays: a borrowing struct holding a mut[Log] and a Drop that
// writes through it is GBC (Go never runs Drop).

import (
	"cmp"
	"fmt"
)

type Iter[T any, a lifetime] struct {
	s view[T, a]
	i int
}

func (it mut[Iter[T, a]]) Next() (ref[T, a], bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false
	}
	it.i++
	return &it.s[it.i-1], true
}

func (it ref[Iter[T, a]]) Rest() view[T, a] { return it.s[it.i:] }

func Larger[T cmp.Ordered, a lifetime](x ref[T, a], y ref[T]) ref[T, a] {
	if *x >= *y {
		return x
	}
	return x // only x carries lifetime a
}

type Log struct{ lines []string }

func (l mut[Log]) add(s string) { l.lines = append(l.lines, s) }

// Tally counts values into a log it borrows; its Drop writes the total.
type Tally[K comparable, a lifetime] struct {
	name   string
	counts map[K]int
	log    mut[Log, a]
}

func (t mut[Tally[K, a]]) Add(k K) { t.counts[k]++ }

func (t mut[Tally[K, a]]) Drop() {
	t.log.add(fmt.Sprintf("drop %s: %d keys", t.name, len(t.counts)))
}

type Word struct{ text string }

func (w mut[Word]) Drop() { fmt.Println("drop word", w.text) }

func main() {
	nums := []int{3, 1, 4, 1, 5}
	it := Iter[int]{s: nums[:]}
	first, _ := it.Next()
	second, _ := it.Next()
	third, _ := it.Next()
	fmt.Println(*first, *second, *third, it.Rest())

	words := []Word{{"alpha"}, {"beta"}}
	wi := Iter[Word]{s: words[:]}
	for {
		w, ok := wi.Next()
		if !ok {
			break
		}
		fmt.Println("word", w.text)
	}

	n, m := 7, 9
	r := Larger(&n, &m)
	m = 20 // r does not borrow m
	fmt.Println(*r, m)
	s1, s2 := "pear", "apple"
	rs := Larger(&s1, &s2)
	fmt.Println(*rs)

	var log Log
	keys := []string{"a", "b", "a"}
	{
		t := Tally[string]{name: "letters", counts: map[string]int{}, log: mut(log)}
		for i := range keys {
			t.Add(clone(keys[i]))
		}
	} // t.Drop runs here, writing through its borrow of log
	{
		u := Tally[int]{name: "digits", counts: map[int]int{}, log: mut(log)}
		u.Add(4)
		u.Add(2)
	}
	fmt.Println(log.lines)
}
