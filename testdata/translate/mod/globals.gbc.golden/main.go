package main

import (
	"fmt"
	"sync"

	"example.com/globals/stats"
)

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			i := i
			stats.Hit(&"all")
			if i%2 == 0 {
				stats.Hit(&"even")
			}
		})
	}
	wg.Wait()
	fmt.Println(stats.Calls(), stats.Count(&"all"), stats.Count(&"even"), stats.Names())
}
