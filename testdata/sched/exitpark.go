package main

// Goroutines exit while main parks again in the next round's Wait: the
// deadlock check of an exiting goroutine must not compare a stale live
// count with a newer parked count (TestSchedExitPark; a false "all
// goroutines are asleep" before the fix).

import (
	"fmt"
	"runtime"
	"sync"
)

func main() {
	for i := 0; i < 20000; i++ {
		var wg sync.WaitGroup
		for j := 0; j < 4; j++ {
			wg.Go(func() {
				runtime.Gosched()
			})
		}
		wg.Wait()
	}
	fmt.Println("ok")
}
