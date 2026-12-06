// gocompat
package main

// Everyday text tools (M70): an aligned report with text/tabwriter, a
// tokenizer for a small expression language with text/scanner, and a
// top-k of word counts with container/heap.

import (
	"container/heap"
	"fmt"
	"os"
	"strings"
	"text/scanner"
	"text/tabwriter"
)

type count struct {
	w int // index into the sorted word list
	n int
}

// minHeap keeps the k most frequent words (the least frequent on top).
type minHeap []count

func (h minHeap) Len() int { return len(h) }
func (h minHeap) Less(i, j int) bool {
	if h[i].n != h[j].n {
		return h[i].n < h[j].n
	}
	return h[i].w > h[j].w
}
func (h minHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)   { *h = append(*h, x.(count)) }
func (h *minHeap) Pop() any {
	n := len(*h)
	x := (*h)[n-1]
	*h = (*h)[:n-1]
	return x
}

func main() {
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', tabwriter.AlignRight|tabwriter.Debug)
	fmt.Fprintln(w, "item\tqty\tprice\t")
	fmt.Fprintln(w, "apples\t12\t3.50\t")
	fmt.Fprintln(w, "kiwis\t7\t12.25\t")
	fmt.Fprintln(w, "watermelon\t1\t4.00\t")
	w.Flush()

	src := `let total = price * 1.08 + 0x10 // with tax
print("total:", total) /* done */`
	var s scanner.Scanner
	s.Init(strings.NewReader(src))
	s.Filename = "calc"
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		fmt.Printf("%s\t%s\t%q\n", s.Position, scanner.TokenString(tok), s.TokenText())
	}

	text := "the cat and the dog and the bird saw the cat"
	freq := map[string]int{}
	for _, f := range strings.Fields(text) {
		freq[f]++
	}
	h := &minHeap{}
	words := []string{"and", "bird", "cat", "dog", "saw", "the"}
	for i := range words {
		heap.Push(h, count{i, freq[words[i]]})
		if h.Len() > 3 {
			heap.Pop(h)
		}
	}
	for h.Len() > 0 {
		c := heap.Pop(h).(count)
		fmt.Println(words[c.w], c.n)
	}
}
