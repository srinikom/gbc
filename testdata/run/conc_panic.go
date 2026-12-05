package main

// Channel runtime errors are recoverable panics with Go's messages; a
// goroutine can recover its own panic; a panic in the spawning function
// unwinds through a WaitGroup, which waits for its goroutines before
// anything they borrow is destroyed (docs/design/0010-concurrency.md).

import (
	"fmt"
	"sync"
)

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(name, "recovered:", r)
		}
	}()
	f()
}

func sendClosed() {
	ch := make(chan Res, 1)
	close(ch)
	ch <- Res{"sent-to-closed"}
}

func closeTwice() {
	ch := make(chan int)
	close(ch)
	close(ch)
}

func closeNil() {
	var ch chan int
	close(ch)
}

func selectSendClosed() {
	ch := make(chan Res)
	close(ch)
	select {
	case ch <- Res{"select-send"}:
	}
}

func recoverInGoroutine() {
	var wg sync.WaitGroup
	wg.Go(func() {
		defer func() {
			fmt.Println("goroutine recovered:", recover())
		}()
		r := Res{"goroutine-local"}
		_ = r.name
		var xs []int
		fmt.Println(xs[3])
	})
	wg.Wait() // the goroutine has finished unwinding
	fmt.Println("after wait")
}

func unwindThroughWG() {
	data := Res{"borrowed-data"}
	started := make(chan bool)
	release := make(chan bool)
	var wg sync.WaitGroup
	wg.Go(func() {
		started <- true
		<-release
		fmt.Println("goroutine still sees", data.name)
	})
	<-started
	release <- true
	panic("spawner fails")
}

func main() {
	try("send", sendClosed)
	try("close twice", closeTwice)
	try("close nil", closeNil)
	try("select send", selectSendClosed)
	recoverInGoroutine()
	try("wg", unwindThroughWG)
}
