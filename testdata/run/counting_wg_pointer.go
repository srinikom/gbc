// gocompat

// WaitGroups passed by pointer and declared at package level are
// counting WaitGroups shared through arc (docs/design/0060-shared-
// waitgroup.md decision 4): each worker owns a clone of the handle.
package main

import (
	"fmt"
	"sync"
)

var started sync.WaitGroup

func worker(id int, wg *sync.WaitGroup, out chan<- int) {
	defer wg.Done()
	out <- id * id
}

func main() {
	var wg sync.WaitGroup
	out := make(chan int, 5)
	for i := 1; i <= 5; i++ {
		wg.Add(1)
		go worker(i, &wg, out)
	}
	wg.Wait()
	close(out)
	sum := 0
	for v := range out {
		sum += v
	}
	fmt.Println("sum", sum)

	started.Add(3)
	for i := 0; i < 3; i++ {
		go func() {
			defer started.Done()
		}()
	}
	started.Wait()
	fmt.Println("started")
}
