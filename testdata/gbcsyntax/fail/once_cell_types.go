//go:build gbc

package main

// once[T] and sync.Once (docs/design/0072-translator-corpus-gaps-4.md
// decision 1): the value is written only through the mut[T] Do gives
// its function; Get's reference is shared and keeps the cell borrowed;
// a once cell holds no references and is not copied; Peek (decision
// 1c) needs a value with a zero value that no shared reference can
// change (type errors; once_cell.go has the borrow errors).

import (
	"fmt"
	"sync"
)

type Val struct{ n int }

type Holder struct {
	o once[Val]
	k int
}

type Locked struct {
	mu mutex[int]
	n  int
}

type Res struct{ n int }

func (r mut[Res]) Drop() {}

func peekParam[T any](o ref[once[T]]) {
	_ = o.Peek() // ERROR type "o.Peek: T has no zero value"
}

func types() {
	var p once[Val]
	p.Do(func(g mut[Val]) {
		go func() { g.n = 3 }() // ERROR lifetime "owning closure cannot capture g (type mut[Val])"
	})

	var o once[Val]
	o.Do(func(g ref[Val]) {}) // ERROR type "cannot use func literal (type func(ref[Val])) as type func(mut[Val]) in argument to Do"
	o.Do(5)                   // ERROR type "cannot use 5 (untyped int) as func(mut[Val]) value"
	o.Lock()                  // ERROR type "o.Lock undefined (type once[Val] has methods Do, Get, GetMut and Peek)"
	var so sync.Once
	so.Do(func(g mut[struct{}]) {}) // ERROR type "cannot use func literal (type func(mut[struct{}])) as type func() in argument to Do"
	so.Get()                        // ERROR type "so.Get undefined (type sync.Once has methods Do)"
	so.Peek()                       // ERROR type "so.Peek undefined (type sync.Once has methods Do)"
	var lk once[Locked]
	_ = lk.Peek() // ERROR type "lk.Peek: Locked holds a mutex[int], which a shared reference to the zero value could change (use Get after Do)"
	var c once[[2]cell[int]]
	_ = c.Peek() // ERROR type "c.Peek: [2]cell[int] holds a cell[int], which a shared reference to the zero value could change"
	d := once(Res{n: 1})
	_ = d.Peek() // ERROR type "d.Peek: Res has no zero value"
	x := 1
	_ = once(&x) // ERROR unsupported "cannot be stored in a once"
	_ = clone(o) // ERROR type "cannot clone value of type once[Val]"
	fmt.Println(o) // ERROR type "cannot format o (type once[Val])"
}

func main() { types() }
