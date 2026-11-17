// gocompat

package main

// select stress (M30, docs/design/0017-scheduler.md): goroutines select
// over overlapping channel sets in different orders (one listing a channel
// twice), a producer selects between two send cases, close(quit) wakes
// every parked select at once, and the consumers then drain a buffered
// channel with default cases. Every value is received exactly once.

import (
	"fmt"
	"sync"
)

const n = 3000

func main() {
	for round := 0; round < 3; round++ {
		a := make(chan int)
		b := make(chan int)
		c := make(chan int, 4)
		d := make(chan int)
		quit := make(chan bool)
		results := make(chan int, 8)
		var pw, cw sync.WaitGroup
		pw.Go(func() {
			for i := 1; i <= n; i++ {
				a <- i
			}
		})
		pw.Go(func() {
			for i := 1; i <= n; i++ {
				c <- i
			}
		})
		pw.Go(func() {
			for i := 1; i <= 2*n; i++ {
				select {
				case b <- i:
				case d <- i:
				}
			}
		})
		cw.Go(func() {
			s := 0
			for {
				select {
				case v := <-a:
					s += v
				case v := <-b:
					s += v
				case v := <-c:
					s += v
				case v := <-d:
					s += v
				case v := <-a:
					s += v
				case <-quit:
					// drain what is left in c
					for more := true; more; {
						select {
						case v := <-c:
							s += v
						default:
							more = false
						}
					}
					results <- s
					return
				}
			}
		})
		cw.Go(func() {
			s := 0
			for {
				select {
				case <-quit:
					// drain what is left in c
					for more := true; more; {
						select {
						case v := <-c:
							s += v
						default:
							more = false
						}
					}
					results <- s
					return
				case v := <-d:
					s += v
				case v := <-c:
					s += v
				case v := <-b:
					s += v
				case v := <-a:
					s += v
				}
			}
		})
		cw.Go(func() {
			s := 0
			for {
				select {
				case v := <-b:
					s += v
				case <-quit:
					// drain what is left in c
					for more := true; more; {
						select {
						case v := <-c:
							s += v
						default:
							more = false
						}
					}
					results <- s
					return
				case v := <-d:
					s += v
				}
			}
		})
		cw.Go(func() {
			s := 0
			for {
				select {
				case v := <-c:
					s += v
				case v := <-a:
					s += v
				case <-quit:
					// drain what is left in c
					for more := true; more; {
						select {
						case v := <-c:
							s += v
						default:
							more = false
						}
					}
					results <- s
					return
				}
			}
		})
		pw.Wait()
		close(quit)
		cw.Wait()
		close(results)
		total := 0
		for s := range results {
			total += s
		}
		want := n*(n+1) + (2*n)*(2*n+1)/2
		fmt.Println("round", round, "total", total, "ok", total == want)
	}
}
