//go:build gbc

package main

// cell[T] checks borrows at run time (docs/design/0012-shared-ownership.md):
// conflicting guards panic, guards are released when destroyed (also
// while unwinding) or with Release; dereferencing a nil rc panics.

import "fmt"

type Doc struct {
	title string
	words int
}

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(name, "->", r)
		}
	}()
	f()
}

func main() {
	d := rc(cell(Doc{"draft", 0}))
	alias := clone(d)
	try("write while reading", func() {
		r := d.Borrow()
		w := alias.BorrowMut()
		w.words = r.words + 1
	})
	try("read while writing", func() {
		w := d.BorrowMut()
		w.words = 10
		r := alias.Borrow()
		fmt.Println("unreachable", r.words)
	})
	try("two readers are fine", func() {
		r1 := d.Borrow()
		r2 := alias.Borrow()
		fmt.Println("two readers:", r1.words, r2.title)
	})
	try("released early", func() {
		w := d.BorrowMut()
		w.words++
		w.Release()
		fmt.Println("after release:", alias.Borrow().words)
	})
	try("statement temporaries", func() {
		d.BorrowMut().words += 5 // guard destroyed at the end of the statement
		fmt.Println("after temporary:", alias.Borrow().words)
	})
	try("nil handle", func() {
		var empty rc[cell[Doc]]
		fmt.Println(empty.Borrow().title)
	})
	fmt.Println("final:", d.Borrow().title, d.Borrow().words)
}
