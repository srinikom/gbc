// gocompat

package main

// Concurrency that is also valid Go (docs/design/0010-concurrency.md):
// scoped goroutines with sync.WaitGroup.Go borrowing a slice and a
// channel, select with default,
// buffered channels, comma-ok receives and range over a closed channel.

import (
	"fmt"
	"sync"
)

func sum(xs []int, workers int) int {
	var wg sync.WaitGroup
	results := make(chan int, workers)
	for w := 0; w < workers; w++ {
		wg.Go(func() {
			s := 0
			for i := w; i < len(xs); i += workers {
				s += xs[i]
			}
			results <- s
		})
	}
	wg.Wait()
	close(results)
	total := 0
	for s := range results {
		total += s
	}
	return total
}

func squares(n int) []int {
	var wg sync.WaitGroup
	out := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Go(func() {
			fmt.Sprint(i) // read-only use of the copied index
		})
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		out[i] = i * i
	}
	return out
}

func nums(n int) []int {
	xs := []int{}
	for i := 1; i <= n; i++ {
		xs = append(xs, i)
	}
	return xs
}

func main() {
	fmt.Println("sum:", sum(nums(1000), 1), sum(nums(1000), 4), sum(nums(1000), 7))
	fmt.Println("squares:", squares(5))

	buf := make(chan string, 3)
	fmt.Println("len/cap:", len(buf), cap(buf))
	buf <- "a"
	buf <- "b"
	fmt.Println("len/cap:", len(buf), cap(buf))
	select {
	case s := <-buf:
		fmt.Println("selected", s)
	default:
		fmt.Println("default")
	}
	fmt.Println(<-buf)
	select {
	case s := <-buf:
		fmt.Println("selected", s)
	default:
		fmt.Println("default (empty)")
	}
	select {
	case buf <- "c":
		fmt.Println("sent c")
	default:
		fmt.Println("full")
	}
	close(buf)
	v, ok := <-buf
	fmt.Println(v, ok)
	v, ok = <-buf
	fmt.Printf("%q %v\n", v, ok)

	var nilch chan int
	select {
	case x := <-nilch:
		fmt.Println("impossible", x)
	default:
		fmt.Println("nil channel never ready")
	}

	done := make(chan int)
	var wg sync.WaitGroup
	wg.Go(func() {
		total := 0
		for v := range done {
			total += v
		}
		fmt.Println("receiver total:", total)
	})
	for i := 0; i < 10; i++ {
		done <- i
	}
	close(done)
	wg.Wait()
}
