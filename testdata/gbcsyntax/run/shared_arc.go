//go:build gbc

package main

// arc[T] across goroutines started with go (docs/design/0012-shared-
// ownership.md): an immutable configuration shared by every worker, and
// arc[mutex[T]] / arc[rwmutex[T]] for shared mutable state. Whichever
// thread destroys the last handle frees the value (atomic counts); the
// leak check verifies nothing is left.

import "fmt"

type Config struct {
	scale  int
	labels []string
}

type Totals struct {
	sum   int
	count int
}

func worker(id int, cfg arc[Config], totals arc[mutex[Totals]], seen arc[rwmutex[map[int]bool]], done chan<- int) {
	local := 0
	for i := 0; i < 1000; i++ {
		local += (i % 7) * cfg.scale
	}
	{
		g := totals.Lock()
		g.sum += local
		g.count++
	}
	{
		w := seen.Lock()
		(*w)[id] = true
	}
	r := seen.RLock()
	n := len(*r)
	r.RUnlock()
	done <- n
}

func main() {
	cfg := arc(Config{3, []string{"a", "b"}})
	totals := arc(mutex(Totals{}))
	seen := arc(rwmutex(map[int]bool{}))
	done := make(chan int, 8)
	for id := 0; id < 8; id++ {
		go worker(id, clone(cfg), clone(totals), clone(seen), clone(done))
	}
	maxSeen := 0
	for i := 0; i < 8; i++ {
		maxSeen = max(maxSeen, <-done)
	}
	g := totals.Lock()
	fmt.Println("sum:", g.sum, "workers:", g.count, "all seen:", maxSeen == 8)
	fmt.Println("config still shared:", cfg.scale, cfg.labels)
}
