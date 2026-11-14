//go:build ignore

package main

// Worker pool: 4 workers take jobs from a buffered channel and send
// results back; each job does a little arithmetic.

import "fmt"

func work(n int) int {
	h := n
	for i := 0; i < 200; i++ {
		h = (h*1103515245 + 12345) % 2147483648
	}
	return h % 1000
}

func worker(jobs <-chan int, results chan<- int) {
	for j := range jobs {
		results <- work(j)
	}
}

func main() {
	jobs := make(chan int, 256)
	results := make(chan int, 256)
	for w := 0; w < 4; w++ {
		go worker(clone(jobs), clone(results))
	}
	n := 200000
	go func() {
		for i := 0; i < n; i++ {
			jobs <- i
		}
		close(jobs)
	}()
	total := 0
	for i := 0; i < n; i++ {
		total += <-results
	}
	fmt.Println(total)
}
