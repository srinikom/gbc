// flags: -rc

// A generic singly linked list with shared tail pointers (Go by Example's
// generics, M37): -rc makes *element[T] an rc[cell[element[T]]]; the
// appended node is a composite literal inside the guarded assignment
// (the guard's Release goes after it), the loop step helper is generic,
// and copying T values out of the list constrains List's T with
// copyable.
package main

import "fmt"

type List[T any] struct {
	head, tail *element[T]
}

type element[T any] struct {
	next *element[T]
	val  T
}

func (lst *List[T]) Push(v T) {
	if lst.tail == nil {
		lst.head = &element[T]{val: v}
		lst.tail = lst.head
	} else {
		lst.tail.next = &element[T]{val: v}
		lst.tail = lst.tail.next
	}
}

func (lst *List[T]) All() []T {
	var elems []T
	for e := lst.head; e != nil; e = e.next {
		elems = append(elems, e.val)
	}
	return elems
}

func main() {
	var ints List[int]
	ints.Push(10)
	ints.Push(13)
	ints.Push(23)
	fmt.Println("list:", ints.All())
	var fs List[float64]
	fs.Push(1.5)
	fmt.Println(fs.All(), len(fs.All()))
}
