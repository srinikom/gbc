// gocompat
package main

// Captured integer and bool variables shared between owning closures,
// goroutines, wg.Go literals and the enclosing function (M56,
// docs/design/0046-shared-captures.md decisions 1, 2, 4): each becomes
// an arc[atomic.T]; the handles are freed when the last closure goes
// (the leak check), also when a closure panics.

import (
	"fmt"
	"sync"
)

func counter() (func(), func() int) {
	n := 0
	inc := func() { n++ }
	get := func() int { return n }
	return inc, get
}

func inLoop() {
	total := uint64(0)
	var fs []func()
	for i := 0; i < 5; i++ {
		fs = append(fs, func() { total += uint64(i * i) })
	}
	for i := range fs {
		fs[i]()
	}
	fmt.Println("loop", total)
}

func workers() {
	var hits int64
	stop := false
	results := make(chan int, 4)
	token := make(chan bool, 1) // hands the counter from goroutine to goroutine
	token <- true
	for w := 0; w < 4; w++ {
		go func() {
			<-token
			for i := 0; i < 1000; i++ {
				hits++
			}
			token <- true
			results <- w
		}()
	}
	sum := 0
	for range 4 {
		sum += <-results
	}
	<-token
	stop = true
	check := func() bool { return stop }
	keep := []func() bool{check}
	var wg sync.WaitGroup
	wg.Go(func() { hits += 5 }) // a scoped goroutine borrows the handle
	wg.Wait()
	fmt.Println("workers", hits, sum, keep[0]())
}

func nested() func() func() int {
	count := 0
	return func() func() int {
		count += 10
		return func() int {
			count++
			return count
		}
	}
}

func panics() (n int32) {
	calls := int32(0)
	fs := []func(){func() {
		calls++
		if calls > 1 {
			panic("again")
		}
	}}
	defer func() {
		if r := recover(); r != nil {
			n = calls
		}
	}()
	fs[0]()
	fs[0]()
	return 0
}

func main() {
	inc, get := counter()
	inc()
	inc()
	fmt.Println("counter", get())
	inLoop()
	workers()
	mk := nested()
	f := mk()
	f()
	g := mk()
	fmt.Println("nested", f(), g())
	fmt.Println("panics", panics())
}
