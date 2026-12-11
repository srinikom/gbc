package main

// The transaction literal returned from its method (docs/design/0073-
// borrowing-struct-shapes.md decision 7, M97 T7): Begin's &memTx{m: m}
// stores the receiver, so memTx borrows the Mem; returned beyond the
// local Mem it borrows, it is rejected at the Go line.

import "fmt"

type Mem struct{ n int }

type memTx struct {
	m *Mem
}

func (tx *memTx) Read() int { return tx.m.n }

func (m *Mem) Begin() *memTx {
	return &memTx{m: m}
}

func open() *memTx { // CANNOT "memTx borrows and cannot be passed to or returned from a function"
	m := &Mem{n: 3}
	return m.Begin()
}

func main() {
	tx := open()
	fmt.Println(tx.Read())
}
