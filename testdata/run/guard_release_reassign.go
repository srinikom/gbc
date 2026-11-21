package main

// Regression: after g.Release() / g.Unlock() moved a guard out, its
// scope-end Drop (a no-op) still counted as a use of the guard, so the
// guarded variable stayed borrowed until the end of the scope ("cannot
// assign to c because it is borrowed"). Found by M37 (Go by Example
// generics translated with -rc: tail = tail.next after a BorrowMut).

import "fmt"

type node struct {
	next rc[cell[node]]
	val  int
}

func main() {
	c := cell(1)
	g := c.BorrowMut()
	*g = 2
	g.Release()
	c = cell(3) // reassigning the cell after the release
	fmt.Println(*c.Borrow())

	m := mutex(10)
	h := m.Lock()
	*h += 1
	h.Unlock()
	m = mutex(20)
	h2 := m.Lock()
	fmt.Println(*h2)
	h2.Unlock()

	tail := rc(cell(node{val: 1}))
	head := clone(tail)
	for i := 2; i <= 4; i++ {
		r := tail.BorrowMut()
		r.next = rc(cell(node{val: i}))
		r.Release()
		next := clone(tail.Borrow().next)
		tail = next // the list step of the translated generics example
	}
	for p := clone(head); p != nil; {
		fmt.Println(p.Borrow().val)
		q := clone(p.Borrow().next)
		p = q
	}
}

/* The same program in Go (go run prints identical output):
 * package main
 *
 * import "fmt"
 *
 * type node struct {
 * 	next *node
 * 	val  int
 * }
 *
 * func main() {
 * 	c := 1
 * 	c = 2
 * 	c = 3
 * 	fmt.Println(c)
 *
 * 	m := 10
 * 	m += 1
 * 	m = 20
 * 	fmt.Println(m)
 *
 * 	tail := &node{val: 1}
 * 	head := tail
 * 	for i := 2; i <= 4; i++ {
 * 		tail.next = &node{val: i}
 * 		tail = tail.next
 * 	}
 * 	for p := head; p != nil; p = p.next {
 * 		fmt.Println(p.val)
 * 	}
 * }
 */
