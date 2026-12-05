// gocompat
// stderr: leak check skipped: 1 goroutine(s) still blocked

// Scoped goroutines (docs/design/0010-concurrency.md): wg.Go literals
// borrow, copy and move their captures; disjoint sub-slices give each
// goroutine exclusive access to part of a slice; a WaitGroup can be
// reused after Wait; go statements give the goroutine a method's value
// receiver (go c.Report(done) becomes go (&c.Report)(done), M57) and
// make a local closure owning (go f(done)). Converted from GBC syntax
// (testdata/gbcsyntax/run/conc_scoped.go) in M57.
package main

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

func fill(out []int) {
	var wg sync.WaitGroup
	rest := out
	i := 0
	for len(rest) > 0 {
		part, tail := rest[:1], rest[1:]
		rest = tail
		j := i
		wg.Go(func() { part[0] = j * j }) // part moved, j copied
		i++
	}
	wg.Wait()
}

// sumChunks adds each chunk of xs into its element of sums, one
// goroutine per chunk.
func sumChunks(sums []int, xs []int, size int) {
	var wg sync.WaitGroup
	rest := sums
	for c := 0; len(rest) > 0; c++ {
		part, tail := rest[:1], rest[1:]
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
}

func chunks(xs []int, n int) int {
	sums := make([]int, n)
	sumChunks(sums, xs, (len(xs)+n-1)/n)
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
	fill(xs)
	fmt.Println(xs)
	ys := []int{}
	for i := 1; i <= 100; i++ {
		ys = append(ys, i)
	}
	fmt.Println(chunks(ys, 3), chunks(ys, 7))
	reuse()

	done := make(chan string)
	c := Counter{"hits", 42}
	go c.Report(done)
	fmt.Println(<-done)
	k := 5
	f := func(out chan<- string) { out <- fmt.Sprint("owning closure k=", k) }
	go f(done)
	fmt.Println(<-done)

	// main may return while goroutines are still blocked; the leak
	// check is then skipped (their values are still live)
	go func() {
		<-done
	}()
	fmt.Println("main returns")
}
