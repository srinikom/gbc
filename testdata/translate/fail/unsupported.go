package main

import (
	"fmt"
	"sync"
)

func Map[T any](xs []T, f func(T) T) []T { // ok since M21 (generics)
	for i := range xs {
		xs[i] = f(xs[i])
	}
	return xs
}

var cache = map[string]int{}

func remember(k string) {
	cache[k] += len(k) // CANNOT "package-level variable cache is modified after initialization"
}

func main() {
	var wg sync.WaitGroup
	wg.Add(1) // CANNOT "GBC WaitGroups only run goroutines with wg.Go"
	go work(&wg)
	wg.Wait()
	i := 0
loop:
	if i < 3 {
		i++
		goto loop // ok since M16
	}
	remember("x")
	fmt.Println(Map([]int{1}, func(v int) int { return v + 1 }), i)
}

func work(wg *sync.WaitGroup) {
	defer wg.Done() // CANNOT "GBC WaitGroups only run goroutines with wg.Go"
}

func pairOfInts() (int, int) { return 1, 2 }

func keep(xs ...int) []int { return xs }

var kept = keep(pairOfInts()) // CANNOT "the variadic parameter of keep becomes an owned slice"
