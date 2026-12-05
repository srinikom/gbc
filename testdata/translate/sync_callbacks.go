package main

// Thread-safe callbacks (M58, docs/design/0048-func-type-directives.md
// decision 4): work, captured by wg.Go, is inferred func(sync, i int);
// each is marked by //gbc:param each=sync without a goroutine; callers'
// literals are unchanged.

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func parallel(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}

//gbc:param each=sync
func serial(n int, each func(i int)) {
	for i := 0; i < n; i++ {
		each(i)
	}
}

func main() {
	var sum atomic.Int64
	parallel(4, func(i int) { sum.Add(int64(i)) })
	serial(3, func(i int) { sum.Add(int64(i)) })
	fmt.Println(sum.Load())
}
