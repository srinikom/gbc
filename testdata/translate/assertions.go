// Type assertions used as values and the truncation of a named slice
// type (M70 T2): GBC's x.(T) lends the dynamic value, so a Copy result
// is read through it (*x.(T)), a value that copies exactly is cloned
// where an owned value is needed, and the v of v, ok := x.(T) is a
// borrowed variable; *h = (*h)[:n] of a named slice type copies to the
// named type, as container/heap's Pop idiom needs.
package main

import (
	"container/heap"
	"fmt"
)

type pair struct {
	name string
	n    int
}

func keep(s []int, x any) []int { return append(s, x.(int)) }

func names(ps []pair, x any) []pair { return append(ps, x.(pair)) }

// IntHeap is Go's container/heap example.
type IntHeap []int

func (h IntHeap) Len() int           { return len(h) }
func (h IntHeap) Less(i, j int) bool { return h[i] < h[j] }
func (h IntHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *IntHeap) Push(x any) { *h = append(*h, x.(int)) }

func (h *IntHeap) Pop() any {
	n := len(*h)
	x := (*h)[n-1]
	*h = (*h)[:n-1]
	return x
}

func main() {
	var a any = 41
	v := a.(int)
	fmt.Println(v+1, a.(int)*2, keep(nil, a))
	if w, ok := a.(int); ok {
		fmt.Println("ok", w+1)
	}
	if _, ok := a.(string); !ok {
		fmt.Println("not a string")
	}
	var p any = pair{"x", 3}
	fmt.Println(names(nil, p), p.(pair).n)

	h := &IntHeap{5, 2, 8}
	heap.Init(h)
	heap.Push(h, 1)
	for h.Len() > 0 {
		fmt.Print(heap.Pop(h).(int)+0, " ")
	}
	fmt.Println()
}
