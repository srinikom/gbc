package main

// Method values of generic instances borrow their receiver like any
// method value (docs/design/0029-generic-function-values.md decision 4,
// 0006).

type Stack[T any] struct{ items []T }

func (s mut[Stack[T]]) Push(x T) { s.items = append(s.items, x) }

func (s ref[Stack[T]]) Len() int { return len(s.items) }

func main() {
	var s Stack[int]
	push := s.Push
	s.items = nil // ERROR borrow "cannot assign to s.items because it is borrowed"
	push(1)
	n := s.Len
	push2 := s.Push // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	_ = n()
	push2(2)
	t := Stack[string]{}
	own := &t.Len
	_ = t.Len() // ERROR move "use of moved value: t"
	_ = own()
}
