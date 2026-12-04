//go:build gbc

package main

// Type errors for goroutines, channels and sync.WaitGroup
// (docs/design/0010-concurrency.md).

import (
	"fmt"
	"sync"
)

type Counter struct{ n int }

func (c mut[Counter]) Inc() { c.n++ }
func (c Counter) Show()     { fmt.Println(c.n) }

func show(xs view[int]) {}
func use(r ref[int])    {}

func goStatements() {
	xs := []int{1, 2, 3}
	go show(xs[:]) // ERROR lifetime "go statement: argument xs[:] (type view[int]) holds a borrow"
	x := 1
	go use(&x) // ERROR lifetime "go statement: argument &x (type ref[int]) holds a borrow"
	c := Counter{}
	go c.Inc() // ERROR lifetime "go statement: method Inc borrows its receiver c"
	go c.Show()
	r := &x
	go func() { use(r) }() // ERROR lifetime "owning closure cannot capture r (type ref[int])"
	f := func() {}
	go f()            // ERROR lifetime "go statement: f is a borrowing func value"
	go fmt.Println(x) // ERROR unsupported "go statement with fmt.Println"
	go println(x)     // ERROR unsupported "go statement with println"
}

func channels() {
	var a chan ref[int] // ERROR unsupported "cannot be stored in a channel"
	ch := make(chan int)
	var s chan<- int = ch
	<-s // ERROR type "receive from send-only channel"
	var r <-chan int
	r <- 1   // ERROR type "send to receive-only channel"
	close(r) // ERROR type "close of receive-only channel"
	ch2 := make(chan string)
	ch2 <- 1 // ERROR type "cannot use 1"
	n := 0
	n <- 1   // ERROR type "send to non-channel n"
	m := <-n // ERROR type "receive from non-channel n"
	for v := range r {
		fmt.Println(v)
	}
	for v := range s { // ERROR type "range over send-only channel"
		fmt.Println(v)
	}
	println(ch == ch2) // ERROR type "invalid operation"
	_, _ = a, m
}

type Holder struct {
	wg sync.WaitGroup // ERROR type "sync.WaitGroup can only be declared as a local variable"
}

func takeWG(wg mut[sync.WaitGroup]) {} // ERROR type "sync.WaitGroup can only be declared as a local variable"

func waitGroups() {
	var wg sync.WaitGroup
	wg2 := wg       // ERROR type "sync.WaitGroup wg cannot be copied, moved or borrowed"
	wg.Add(1)       // ERROR type "wg.Add is not supported"
	defer wg.Wait() // ERROR type "defer wg.Wait() is not needed"
	f := func() {}
	wg.Go(f)              // ERROR type "wg.Go requires a function literal"
	wg.Go(func(n int) {}) // ERROR type "wg.Go requires a function literal with no parameters and no results"
	wg.Done()             // ERROR type "wg.Done is not supported"
	_ = wg2
}

func main() {}
