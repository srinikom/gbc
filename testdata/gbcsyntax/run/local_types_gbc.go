//go:build gbc

package main

// Local types with GBC features (docs/design/0033-go-language-gaps.md
// decision 1): borrowed callback parameters of a local type, a local type
// owning a value with a destructor (dropped at the end of main), a type
// switch on a boxed local type, and a local type in a generic method.

import (
	"cmp"
	"fmt"
	"slices"
)

type Stack[T any] struct{ items []T }

func (s mut[Stack[T]]) PushTwo(a, b T) int {
	type both struct{ x, y T }
	p := both{a, b}
	s.items = append(s.items, p.x)
	s.items = append(s.items, p.y)
	return len(s.items)
}

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

func early(stop bool) {
	type guard struct{ r Res }
	g := guard{Res{"early"}}
	if stop {
		return
	}
	fmt.Println("not reached", g.r.name)
}

func main() {
	type Person struct {
		name string
		age  int
	}
	people := []Person{{"Jax", 37}, {"TJ", 25}}
	slices.SortFunc(mut(people[:]), func(a, b ref[Person]) int { return cmp.Compare(a.age, b.age) })
	fmt.Println(people)
	type holder struct{ r Res }
	h := holder{Res{"held"}}
	fmt.Println(h.r.name)
	early(true)
	var x any = &Person{"box", 1}
	switch v := x.(type) {
	case Person:
		fmt.Println("person", v.name)
	}
	var s Stack[string]
	fmt.Println(mut(s).PushTwo("a", "b"), s.items)
	var t Stack[int]
	fmt.Println(mut(t).PushTwo(1, 2), t.items)
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"cmp"
//		"fmt"
//		"slices"
//	)
//
//	type Stack[T any] struct{ items []T }
//
//	func (s *Stack[T]) PushTwo(a, b T) int {
//		type both struct{ x, y T }
//		p := both{a, b}
//		s.items = append(s.items, p.x)
//		s.items = append(s.items, p.y)
//		return len(s.items)
//	}
//
//	type Res struct{ name string }
//
//	func early(stop bool) {
//		type guard struct{ r Res }
//		g := guard{Res{"early"}}
//		if stop {
//			fmt.Println("drop", g.r.name)
//			return
//		}
//		fmt.Println("not reached", g.r.name)
//	}
//
//	func main() {
//		type Person struct {
//			name string
//			age  int
//		}
//		people := []Person{{"Jax", 37}, {"TJ", 25}}
//		slices.SortFunc(people, func(a, b Person) int { return cmp.Compare(a.age, b.age) })
//		fmt.Println(people)
//		type holder struct{ r Res }
//		h := holder{Res{"held"}}
//		fmt.Println(h.r.name)
//		early(true)
//		var x any = Person{"box", 1}
//		switch v := x.(type) {
//		case Person:
//			fmt.Println("person", v.name)
//		}
//		var s Stack[string]
//		fmt.Println(s.PushTwo("a", "b"), s.items)
//		var t Stack[int]
//		fmt.Println(t.PushTwo(1, 2), t.items)
//		fmt.Println("drop", h.r.name)
//	}
