//go:build gbc

package main

// Generics and ownership (docs/design/0023-generics.md): generic
// containers own values with destructors; mut/ref receivers on generic
// types; borrowed iteration; copyable constraints; destruction order.

import "fmt"



type Res struct{ id int }

func (r mut[Res]) Drop() {

	fmt.Println("drop", r.id)
}

func (r ref[Res]) Name() string { return fmt.Sprintf("res%d", r.id) }

type Namer interface{ Name() string }

// Option owns at most one value.
type Option[T any] struct {
	val *cell[T]
}

type cell[T any] struct{ v T }

func Some[T any](x T) Option[T] { return Option[T]{&cell[T]{x}} }

func None[T any]() Option[T] { return Option[T]{} }

func (o ref[Option[T]]) IsSome() bool { return o.val != nil }

func (o mut[Option[T]]) Take() Option[T] { return Option[T]{take(o.val)} }

func (o ref[Option[T]]) Get() ref[T] { return &o.val.v }

type List[T any] struct {
	head *node[T]
	n    int
}

type node[T any] struct {
	val  T
	next *node[T]
}

func (l mut[List[T]]) Push(x T) {
	l.head = &node[T]{x, take(l.head)}
	l.n++
}

func (l mut[List[T]]) Pop() Option[T] {
	if l.head == nil {
		return None[T]()
	}
	n := take(l.head)
	l.head = take(n.next)
	l.n--
	return Some(n.val)
}

// Each borrows every element in turn.
func (l ref[List[T]]) Each(f func(ref[T])) {
	for p := &l.head; *p != nil; p = &(*p).next {
		f(&(*p).val)
	}
}

func Names[T Namer](l ref[List[T]]) []string {
	var out []string
	l.Each(func(x ref[T]) { out = append(out, x.Name()) })
	return out
}

type Guarded[T any] struct {
	v    T
	name string
}

func (g mut[Guarded[T]]) Drop() { fmt.Println("guard", g.name) }

func Swap[T copyable](a, b mut[T]) {
	t := *a
	*a = *b
	*b = t
}

func Count[T any](n int, x T) int {
	if n == 0 {
		return 0
	}
	return 1 + Count(n-1, x)
}

type Stack[T any] struct {
	items List[T]
}

func (s mut[Stack[T]]) Push(x T) { s.items.Push(x) }

func (s mut[Stack[T]]) Pop() Option[T] { return s.items.Pop() }

func (s ref[Stack[T]]) Len() int { return s.items.n }

func Drain[T any](s mut[Stack[T]], each func(T)) {
	for s.Len() > 0 {
		o := s.Pop()
		v := o.Take()
		if v.IsSome() {
			c := take(v.val)
			each(c.v)
		}
	}
}

func main() {
	{
		var l List[Res]
		for i := 1; i <= 3; i++ {
			l.Push(Res{i})
		}
		fmt.Println(Names(&l), l.n)
		if r := l.Pop(); r.IsSome() {
			fmt.Println("popped", r.Get().id)
		}
		fmt.Println("end of block")
	}
	fmt.Println("after block")
	o := Some(Res{10})
	fmt.Println(o.IsSome())
	b := o.Take()
	fmt.Println(o.IsSome(), b.Get().id)
	g := Guarded[Res]{Res{20}, "g"}
	_ = g
	x, y := 1, 2
	Swap(mut(x), mut(y))
	fmt.Println(x, y)
	fmt.Println(Count(3, "s"))
	var st Stack[Res]
	st.Push(Res{31})
	st.Push(Res{32})
	Drain(mut(st), func(r Res) { fmt.Println("drained", r.id) })
	fmt.Println("stack empty", st.Len())
	var names Stack[string]
	names.Push("x")
	names.Push("y")
	fmt.Println(names.Len())
}
