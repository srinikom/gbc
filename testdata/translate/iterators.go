// Range-over-func, library iterators and the Go 1.21-1.26 language
// additions (docs/design/0033-go-language-gaps.md, 0034-iterators.md):
// a method returning an iterator over owned elements, a filter
// iterator, slices/maps/strings iterators with lent elements (borrowed
// in place, cloned where Go's copy is kept or changed), clear,
// new(expr), keyed array literals, errors.AsType and a local type.
package main

import (
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
)

type Bag struct{ items []string }

func (b *Bag) All() iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for i, s := range b.items {
			if !yield(i, s) {
				return
			}
		}
	}
}

func Filter(xs []int, keep func(int) bool) iter.Seq[int] {
	return func(yield func(int) bool) {
		for _, x := range xs {
			if keep(x) && !yield(x) {
				return
			}
		}
	}
}

func find(b *Bag, w string) int {
	for i, s := range b.All() {
		if s == w {
			return i
		}
	}
	return -1
}

type codeError struct{ code int }

func (e *codeError) Error() string { return fmt.Sprint("code ", e.code) }

func check(n int) error {
	if n < 0 {
		return fmt.Errorf("check: %w", &codeError{n})
	}
	return nil
}

type item struct {
	name string
	tags []string
}

func main() {
	b := &Bag{items: []string{"x", "yy", "z"}}
	for i, s := range b.All() {
		fmt.Println(i, s, len(s))
	}
	fmt.Println(find(b, "z"), find(b, "q"))
	for x := range Filter([]int{1, 2, 3, 4, 6}, func(n int) bool { return n%2 == 0 }) {
		if x > 4 {
			break
		}
		fmt.Println("even", x)
	}

	words := []string{"b", "c", "a"}
	for i, w := range slices.All(words) {
		fmt.Println(i, w, strings.ToUpper(w))
	}
	var kept []string
	for _, w := range slices.Backward(words) {
		w += "!"
		kept = append(kept, w)
	}
	fmt.Println(kept, words, slices.Sorted(slices.Values(words)))
	items := map[string]item{"x": {"x", []string{"t1", "t2"}}}
	for k, it := range maps.All(items) {
		fmt.Println(k, it.name, len(it.tags))
	}
	stock := map[string]int{"kiwi": 3, "fig": 1}
	fmt.Println(slices.Sorted(maps.Keys(stock)), slices.Sorted(maps.Values(stock)))
	copied := maps.Collect(maps.All(stock))
	fmt.Println(maps.Equal(stock, copied))
	for f := range strings.FieldsSeq(" go  by example ") {
		fmt.Print(f, ";")
	}
	fmt.Println()
	for l := range strings.Lines("a\nb\n") {
		fmt.Printf("%q ", l)
	}
	fmt.Println()

	clear(stock)
	fmt.Println(len(stock), len(copied))
	n := new(42)
	*n++
	fmt.Println(*n)
	arr := [...]string{3: "d", 0: "a"}
	fmt.Println(len(arr), arr)
	if ce, ok := errors.AsType[*codeError](check(-7)); ok {
		fmt.Println("as", ce.code)
	}
	type point struct{ x, y int }
	pts := []point{{2, 1}, {1, 2}}
	slices.SortFunc(pts, func(a, b point) int { return a.x - b.x })
	fmt.Println(pts)
}
