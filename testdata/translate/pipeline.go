// flags: -clone
package main

import (
	"fmt"
	"strings"
	"sync"
)

type Job struct {
	ID   int
	Text string
}

type Result struct {
	ID    int
	Words int
	Upper string
}

func produce(texts []string) <-chan Job {
	out := make(chan Job)
	go func() {
		for i, t := range texts {
			out <- Job{ID: i, Text: t}
		}
		close(out)
	}()
	return out
}

func main() {
	texts := []string{"a b c", "hello world", "one", "x y z w", "go go go"}
	jobs := produce(texts)
	results := make(chan Result, len(texts))
	done := make(chan bool)
	for w := 0; w < 3; w++ {
		go func() {
			for j := range jobs {
				results <- Result{ID: j.ID, Words: len(strings.Fields(j.Text)), Upper: strings.ToUpper(j.Text)}
			}
			done <- true
		}()
	}
	for w := 0; w < 3; w++ {
		<-done
	}
	close(results)
	byID := make([]Result, len(texts))
	for r := range results {
		byID[r.ID] = r
	}
	total := 0
	for _, r := range byID {
		total += r.Words
		fmt.Println(r.ID, r.Words, r.Upper)
	}
	fmt.Println("total", total)
	var mu sync.Mutex
	seen := map[int]bool{}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			mu.Lock()
			seen[n*n] = true
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	fmt.Println(len(seen), seen[16])
}
