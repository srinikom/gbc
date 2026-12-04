package main

// Ownership and borrow errors with goroutines, channels and scoped
// goroutines (docs/design/0010-concurrency.md).

import (
	"fmt"
	"sync"
)

//gbc:param s=own
func consume(s string) { fmt.Println(s) }

func useAfterGo() {
	s := fmt.Sprint("hi")
	//gbc:move
	go consume(s)
	fmt.Println(s) // ERROR move "use of moved value: s"
}

func useAfterSend() {
	ch := make(chan []int, 1)
	xs := []int{1}
	//gbc:move
	ch <- xs
	fmt.Println(len(xs)) // ERROR move "use of moved value: xs"
	_ = <-ch
}

// A go literal captures by move: the channel handle moves into it.
func chanMovedIntoGo() {
	ch := make(chan int)
	//gbc:move
	go func() { ch <- 1 }()
	fmt.Println(<-ch) // ERROR move "use of moved value: ch"
}

func selectMovesSendValues() {
	ch := make(chan string, 1)
	s := fmt.Sprint(1)
	select {
	//gbc:move
	case ch <- s:
	default:
	}
	fmt.Println(s) // ERROR move "use of moved value: s"
}

// Two scoped goroutines may not mutate the same variable.
func twoWriters() {
	n := 0
	var wg sync.WaitGroup
	wg.Go(func() { n++ })
	wg.Go(func() { n++ }) // ERROR borrow "cannot borrow n as mutable more than once at a time"
	wg.Wait()
}

func loopWriters() {
	total := 0
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Go(func() { total += i }) // ERROR borrow "cannot borrow total as mutable more than once at a time"
	}
}

// The spawning function may not write what a goroutine reads before Wait.
func writeWhileShared() {
	xs := []int{1, 2, 3}
	var wg sync.WaitGroup
	wg.Go(func() { fmt.Println(xs[0]) })
	xs[0] = 5 // ERROR borrow "cannot assign to xs[_] because it is borrowed"
	wg.Wait()
	xs[1] = 6 // ok: the goroutines have finished
}

func readWhileExclusive() {
	n := 0
	var wg sync.WaitGroup
	wg.Go(func() { n = 1 })
	fmt.Println(n) // ERROR borrow "cannot use n because it is mutably borrowed"
}

// Destroyed before the WaitGroup waits for the goroutine using it.
func outlivedByGoroutine() {
	var wg sync.WaitGroup
	xs := []int{1}
	wg.Go(func() { fmt.Println(xs[0]) }) // ERROR lifetime "xs does not live long enough"
}

// A per-iteration variable that is not Copy is borrowed, and dies at the
// end of its iteration.
func perIteration() {
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		s := fmt.Sprint(i)
		wg.Go(func() { fmt.Println(s) }) // ERROR lifetime "s does not live long enough"
	}
}

// A moved mutview stays exclusive: the spawning function cannot use the
// data through another path while the goroutine runs.
func splitAndTouch() {
	out := []int{0, 0}
	var wg sync.WaitGroup
	part, rest := out[:1], out[1:]
	wg.Go(func() { part[0] = 1 })
	rest[0] = 2
	fmt.Println(out[0]) // ERROR borrow "cannot use out[_] because it is mutably borrowed"
	wg.Wait()
}

// a channel borrowed by a scoped goroutine cannot be moved before Wait
func moveBorrowedChan() {
	ch := make(chan int, 1)
	var wg sync.WaitGroup
	wg.Go(func() { ch <- 1 })
	//gbc:move
	other := ch // ERROR borrow "cannot move out of ch because it is borrowed"
	fmt.Println(len(other))
	wg.Wait()
}

// a block-local borrowed by a goroutine dies on the early return before
// the WaitGroup does
func earlyReturn(b bool) {
	var wg sync.WaitGroup
	if b {
		v := []int{1}
		wg.Go(func() { fmt.Println(v[0]) }) // ERROR lifetime "v does not live long enough"
		return
	}
}

func main() {}
