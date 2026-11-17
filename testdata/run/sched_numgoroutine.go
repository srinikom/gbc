package main

// runtime.NumGoroutine after sync.WaitGroup.Wait no longer counts the
// goroutines Wait waited for, on both goroutine runtimes (maintenance fix
// 2026-11-16: the count used to drop after Done, so Wait could return
// while a finished goroutine was still counted). Not // gocompat: Go
// counts a goroutine until it has exited, after its Done.

import (
	"fmt"
	"runtime"
	"sync"
)

func main() {
	wrong := 0
	for i := 0; i < 2000; i++ {
		var wg sync.WaitGroup
		for j := 0; j < 4; j++ {
			wg.Go(func() {
				runtime.Gosched()
			})
		}
		wg.Wait()
		if runtime.NumGoroutine() != 1 {
			wrong++
		}
	}
	fmt.Println("rounds with goroutines left after Wait:", wrong)
}
