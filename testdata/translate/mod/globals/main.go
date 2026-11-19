package main

import (
	"fmt"
	"sync"

	"example.com/globals/stats"
)

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stats.Hit("all")
			if i%2 == 0 {
				stats.Hit("even")
			}
		}(i)
	}
	wg.Wait()
	fmt.Println(stats.Calls(), stats.Count("all"), stats.Count("even"), stats.Names())
}
