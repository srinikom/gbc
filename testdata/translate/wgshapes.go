// WaitGroup shapes that become wg.Go (0043 decision 7): wg.Done() as the
// literal's last statement, inside a deferred literal, or deferred after
// other statements; wg.Add(1) before each go statement in a loop and
// wg.Add(n) before a loop that starts n goroutines.
package main

import (
	"fmt"
	"sync"
)

func lastDone(xs []int) int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	sum := 0
	for _, x := range xs {
		wg.Add(1)
		go func(v int) {
			mu.Lock()
			sum += v * v
			mu.Unlock()
			wg.Done()
		}(x)
	}
	wg.Wait()
	return sum
}

func deferredLit(n int) int {
	var wg sync.WaitGroup
	limit := make(chan struct{}, 2)
	results := make(chan int, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		limit <- struct{}{}
		go func(i int) {
			defer func() {
				<-limit
				wg.Done()
			}()
			results <- i * 10
		}(i)
	}
	wg.Wait()
	close(results)
	total := 0
	for r := range results {
		total += r
	}
	return total
}

func deferLater(words []string) int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	wg.Add(len(words))
	for i := range words {
		go func(i int) {
			n := len(words[i])
			defer wg.Done()
			mu.Lock()
			total += n
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	return total
}

func main() {
	fmt.Println(lastDone([]int{1, 2, 3}))
	fmt.Println(deferredLit(4))
	fmt.Println(deferLater([]string{"a", "bb", "ccc"}))
}
