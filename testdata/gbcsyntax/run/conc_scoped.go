//go:build gbc

// stderr: leak check skipped: 1 goroutine(s) still blocked
package main

// Scoped goroutines (docs/design/0010-concurrency.md): wg.Go literals
// borrow, copy and move their captures; disjoint mutviews from split give
// each goroutine exclusive access to part of a slice; a WaitGroup can be
// reused after Wait; go statements start methods with owned receivers and
// owning *func values.

import (
	"fmt"
	"sync"
)

type Counter struct {
	name string
	n    int
}

func (c Counter) Report(done chan<- string) {
	done <- fmt.Sprint(c.name, "=", c.n)
}

func fill(out mutview[int]) {
	var wg sync.WaitGroup
	rest := out
	i := 0
	for len(rest) > 0 {
		part, tail := split(rest, 1)
		rest = tail
		wg.Go(func() { part[0] = i * i }) // part moved, i copied
		i++
	}
	wg.Wait()
}

func chunks(xs view[int], n int) int {
	var wg sync.WaitGroup
	sums := make([]int, n)
	rest := mut(sums[:])
	size := (len(xs) + n - 1) / n
	for c := 0; c < n; c++ {
		part, tail := split(rest, 1)
		rest = tail
		lo := c * size
		hi := min(lo+size, len(xs))
		wg.Go(func() {
			for i := lo; i < hi; i++ {
				part[0] += xs[i] // xs is a shared borrow
			}
		})
	}
	wg.Wait()
	total := 0
	for _, s := range sums {
		total += s
	}
	return total
}

func reuse() {
	var wg sync.WaitGroup
	count := 0
	wg.Go(func() { count++ }) // exclusive borrow of count
	wg.Wait()                 // ... ends here
	fmt.Println("count after first wait:", count)
	wg.Go(func() { count += 10 })
	wg.Wait()
	fmt.Println("count after second wait:", count)
}

func main() {
	xs := make([]int, 8)
	fill(mut(xs[:]))
	fmt.Println(xs)
	ys := []int{}
	for i := 1; i <= 100; i++ {
		ys = append(ys, i)
	}
	fmt.Println(chunks(ys[:], 3), chunks(ys[:], 7))
	reuse()

	done := make(chan string)
	c := Counter{"hits", 42}
	go c.Report(clone(done))
	fmt.Println(<-done)
	k := 5
	f := &func(out chan<- string) { out <- fmt.Sprint("owning closure k=", k) }
	go f(clone(done))
	fmt.Println(<-done)

	// main may return while goroutines are still blocked; the leak
	// check is then skipped (their values are still live)
	go func() {
		<-done
	}()
	fmt.Println("main returns")
}
