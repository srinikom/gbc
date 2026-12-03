// A //gbc:shared sync value also guarded by a sync.Mutex (M48 T9): it is
// locked already; the translator does not nest the two locks.
package main

import (
	"fmt"
	"sync"
)

//gbc:shared sync
type Stats struct{ count int }

func main() {
	s := &Stats{} // CANNOT "s is //gbc:shared sync, which locks it already; do not guard it with mu too"
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			s = &Stats{count: s.count + 1}
			mu.Unlock()
		}()
	}
	wg.Wait()
	fmt.Println(s.count)
}
