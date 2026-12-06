//go:build gbc

// exit: 2
// stderr: panic: sync: negative WaitGroup counter
package main

// A counting WaitGroup's counter may not go negative: Done without a
// matching Add panics with Go's message (docs/design/0060-shared-
// waitgroup.md decision 2), here from a deferred Done; the leak check
// verifies that unwinding frees the arc.

import (
	"fmt"
	"sync"
)

func finish(wg ref[sync.CountingWaitGroup]) {
	name := "finish"
	defer wg.Done()
	fmt.Println("finishing", name)
}

func main() {
	wg := arc(sync.CountingWaitGroup{})
	wg.Add(1)
	finish(&*wg)
	wg.Wait()
	fmt.Println("balanced")
	finish(&*wg) // one Done too many
	fmt.Println("not reached")
}

// The equivalent Go program (its go run output is the golden):
//
//	func finish(wg *sync.WaitGroup) {
//		defer wg.Done()
//		name := "finish"
//		fmt.Println("finishing", name)
//	}
//
//	func main() {
//		var wg sync.WaitGroup
//		wg.Add(1)
//		finish(&wg)
//		wg.Wait()
//		fmt.Println("balanced")
//		finish(&wg)
//		fmt.Println("not reached")
//	}
