//go:build gbc

package main

// Method values of generic types' instances
// (docs/design/0029-generic-function-values.md decision 4) follow 0006 as
// for any type: x.M borrows x (exclusively for a mut receiver), &x.M
// moves or copies x into an owning closure; a borrowing generic struct
// (0026) works the same way. The Go twin is at the end of the file.

import "fmt"

type Stack[T any] struct{ items []T }

func (s mut[Stack[T]]) Push(x T) { s.items = append(s.items, x) }

func (s ref[Stack[T]]) Len() int { return len(s.items) }

type Pair[K comparable, V any] struct {
	k K
	v V
}

func (p Pair[K, V]) Key() K { return p.k }

func (p ref[Pair[K, V]]) String() string { return fmt.Sprint(p.k, ":", p.v) }

// Window is a borrowing generic struct (0026).
type Window[T any, a lifetime] struct{ xs view[T, a] }

func (w ref[Window[T, a]]) Count() int { return len(w.xs) }

func (w mut[Window[T, a]]) Shrink() { w.xs = w.xs[1:] }

func twice(f func(int)) {
	f(1)
	f(2)
}

func call(f func() int) int { return f() }

type Button struct{ onClick *func() string }

func main() {
	// borrowing method values: mut receiver, then ref receiver
	var s Stack[int]
	twice(s.Push)
	push := s.Push
	push(3)
	n := s.Len
	fmt.Println(n(), call(s.Len), s.items)

	// owning method values copy a Copy receiver
	p := Pair[int, float64]{7, 2.5}
	key := &p.Key
	str := &p.String
	p.k = 8
	fmt.Println(key(), str(), p.Key())

	// an owning method value of a non-Copy receiver moves it
	named := Pair[string, int]{"x", 1}
	b := Button{onClick: &named.String}
	fmt.Println(b.onClick())

	// a borrowing generic struct
	words := []string{"a", "b", "c"}
	w := Window[string]{xs: words[:]}
	count := w.Count
	fmt.Println(count())
	shrink := w.Shrink
	shrink()
	shrink()
	fmt.Println(call(w.Count))
}

// Go twin (same output):
//
//	package main
//
//	import "fmt"
//
//	type Stack[T any] struct{ items []T }
//
//	func (s *Stack[T]) Push(x T) { s.items = append(s.items, x) }
//
//	func (s *Stack[T]) Len() int { return len(s.items) }
//
//	type Pair[K comparable, V any] struct {
//		k K
//		v V
//	}
//
//	func (p Pair[K, V]) Key() K { return p.k }
//
//	func (p Pair[K, V]) String() string { return fmt.Sprint(p.k, ":", p.v) }
//
//	type Window[T any] struct{ xs []T }
//
//	func (w *Window[T]) Count() int { return len(w.xs) }
//
//	func (w *Window[T]) Shrink() { w.xs = w.xs[1:] }
//
//	func twice(f func(int)) {
//		f(1)
//		f(2)
//	}
//
//	func call(f func() int) int { return f() }
//
//	type Button struct{ onClick func() string }
//
//	func main() {
//		var s Stack[int]
//		twice(s.Push)
//		push := s.Push
//		push(3)
//		n := s.Len
//		fmt.Println(n(), call(s.Len), s.items)
//		p := Pair[int, float64]{7, 2.5}
//		key := p.Key
//		str := p.String
//		p.k = 8
//		fmt.Println(key(), str(), p.Key())
//		named := Pair[string, int]{"x", 1}
//		b := Button{onClick: named.String}
//		fmt.Println(b.onClick())
//		words := []string{"a", "b", "c"}
//		w := Window[string]{xs: words}
//		count := w.Count
//		fmt.Println(count())
//		shrink := w.Shrink
//		shrink()
//		shrink()
//		fmt.Println(call(w.Count))
//	}
