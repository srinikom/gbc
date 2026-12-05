// gocompat
// math/rand and math/rand/v2 (docs/design/0037-utility-packages.md, M41
// T6); sequences verified against Go by TestStdDifferentialRand. The
// top-level functions are safe for concurrent use: eight goroutines
// draw from them at once (run under make tsan); a seeded generator per
// goroutine gives Go's sequence.
package main

import (
	"fmt"
	r1 "math/rand"
	"math/rand/v2"
	"sync"
)

func main() {
	var wg sync.WaitGroup
	var mu sync.Mutex
	bad := 0
	sums := make([]uint64, 8)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			r := rand.New(rand.NewPCG(uint64(g), 7))
			var s uint64
			n := 0
			for i := 0; i < 2000; i++ {
				if v := rand.IntN(10); v < 0 || v >= 10 {
					n++
				}
				if f := rand.Float64(); f < 0 || f >= 1 {
					n++
				}
				if v := r1.Intn(6); v < 0 || v >= 6 {
					n++
				}
				if len(rand.Perm(4)) != 4 {
					n++
				}
				s += r.Uint64() % 1000
			}
			mu.Lock()
			bad += n
			sums[g] = s
			mu.Unlock()
		}(g)
	}
	wg.Wait()
	fmt.Println("out of range:", bad)
	fmt.Println(sums)

	r := r1.New(r1.NewSource(42))
	fmt.Println(r.Intn(100), r.Intn(100), r.Float64())
	p := rand.New(rand.NewPCG(42, 1024))
	fmt.Println(p.IntN(100), p.IntN(100), p.Float64())
	xs := []string{"a", "b", "c", "d"}
	rand.Shuffle(len(xs), func(i, j int) { xs[i], xs[j] = xs[j], xs[i] })
	fmt.Println(len(xs))
}
