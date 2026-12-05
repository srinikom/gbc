package main

// Thread-safe borrowed interfaces in Go input (M58,
// docs/design/0048-func-type-directives.md decision 5): sumAll's src is
// inferred ref[Source, sync] because wg.Go goroutines read it, so a
// caller cannot lend a value holding a cell or an rc (//gbc:shared), nor
// pass on its own borrowed interface parameter. Accepted uses:
// testdata/run/sync_ifaces.go.

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type Source interface {
	Value(i int) int
}

//gbc:shared
type Shared struct{ base int }

func (s *Shared) Value(i int) int { return s.base + i }

type Holder struct{ s *Shared }

func (h *Holder) Value(i int) int { return h.s.base * i }

func sumAll(src Source, n int) int64 {
	var wg sync.WaitGroup
	var total atomic.Int64
	for i := 0; i < n; i++ {
		wg.Go(func() { total.Add(int64(src.Value(i))) })
	}
	wg.Wait()
	return total.Load()
}

func shared() {
	s := &Shared{base: 1}
	fmt.Println(sumAll(s, 2)) // ERROR send "as ref[Source, sync] value in argument to sumAll: rc handles are not thread-safe"
}

func holder() {
	h := &Holder{s: &Shared{base: 2}}
	fmt.Println(sumAll(h, 2)) // ERROR send "rc handles are not thread-safe"
}

func relay(src Source) {
	fmt.Println(sumAll(src, 2)) // ERROR send "a borrowed interface may refer to a value that is not safe to share between goroutines; lend the value itself or an owned interface; add //gbc:param src=sync above line 49"
}

func main() {}
