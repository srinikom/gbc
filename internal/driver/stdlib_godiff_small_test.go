package driver_test

import "testing"

// TestStdDifferentialSmall: container/heap, unicode/utf16, html and
// structs (M70 T2), lowered from Go's source. heap: Init, Push, Pop, Fix
// and Remove on Go's IntHeap example (its Pop truncates *h, which the
// translator copies: *h = IntHeap(clone((*h)[:n-1]))) and on a
// priority queue, 200 pseudo-random pushes popped in order; utf16:
// EncodeRune, DecodeRune, AppendRune, IsSurrogate, RuneLen, Encode and
// Decode over surrogates, invalid and out-of-range runes; html:
// EscapeString and UnescapeString over named, numeric and malformed
// references (entities with and without semicolons, two-rune
// entities, replacement characters); structs.HostLayout as a field.
func TestStdDifferentialSmall(t *testing.T) {
	src := `package main

import (
	"container/heap"
	"fmt"
	"html"
	"strings"
	"structs"
	"unicode/utf16"
)

// IntHeap is a min-heap of ints.
type IntHeap []int

func (h IntHeap) Len() int           { return len(h) }
func (h IntHeap) Less(i, j int) bool { return h[i] < h[j] }
func (h IntHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *IntHeap) Push(x any) {
	*h = append(*h, x.(int))
}

func (h *IntHeap) Pop() any {
	n := len(*h)
	x := (*h)[n-1]
	*h = (*h)[:n-1]
	return x
}

// Item is a priority queue entry.
type Item struct {
	value    int // index into words
	priority int
}

// PQ is a max-priority queue of items.
type PQ []Item

func (pq PQ) Len() int { return len(pq) }

func (pq PQ) Less(i, j int) bool { return pq[i].priority > pq[j].priority }

func (pq PQ) Swap(i, j int) { pq[i], pq[j] = pq[j], pq[i] }

func (pq *PQ) Push(x any) {
	*pq = append(*pq, x.(Item))
}

func (pq *PQ) Pop() any {
	n := len(*pq)
	item := (*pq)[n-1]
	*pq = (*pq)[:n-1]
	return item
}

func heaps() {
	h := &IntHeap{5, 2, 8, 1, 9, 3}
	heap.Init(h)
	heap.Push(h, 4)
	heap.Push(h, 0)
	fmt.Println("min", (*h)[0], h.Len())
	(*h)[2] = -5
	heap.Fix(h, 2)
	fmt.Println("removed", heap.Remove(h, 3))
	for h.Len() > 0 {
		fmt.Print(heap.Pop(h), " ")
	}
	fmt.Println()
	r := uint32(7)
	h2 := &IntHeap{}
	for i := 0; i < 200; i++ {
		r = r*1103515245 + 12345
		heap.Push(h2, int(r>>16)%1000)
	}
	prev := -1
	ok := true
	sum := 0
	for h2.Len() > 0 {
		v := heap.Pop(h2).(int)
		if v < prev {
			ok = false
		}
		prev = v
		sum += v
	}
	fmt.Println("sorted", ok, sum)

	pq := PQ{}
	words := []string{"banana", "apple", "pear", "fig", "kiwi", "orange"}
	for i, w := range words[:5] {
		pq = append(pq, Item{value: i, priority: (i * 7) % 5 + len(w)*0})
	}
	heap.Init(&pq)
	heap.Push(&pq, Item{value: 5, priority: 1})
	for i := range pq {
		if pq[i].value == 5 {
			pq[i].priority = 9
			heap.Fix(&pq, i)
			break
		}
	}
	for pq.Len() > 0 {
		x := heap.Pop(&pq).(Item)
		fmt.Printf("%d:%s ", x.priority, words[x.value])
	}
	fmt.Println()
}

func utf16s() {
	runes := []rune{0, 'a', 0x7f, 0x80, 0x7ff, 0x800, 0xd7ff, 0xd800, 0xdbff, 0xdc00, 0xdfff, 0xe000, 0xfffd, 0xffff, 0x10000, 0x1f600, 0x10ffff, 0x110000, -1}
	for _, r := range runes {
		r1, r2 := utf16.EncodeRune(r)
		fmt.Printf("%x surr=%v len=%d enc=%x,%x dec=%x app=%v\n", r, utf16.IsSurrogate(r), utf16.RuneLen(r), r1, r2,
			utf16.DecodeRune(r1, r2), utf16.AppendRune([]uint16{1}, r))
	}
	enc := utf16.Encode(runes)
	fmt.Println(enc)
	fmt.Println(utf16.Decode(enc))
	fmt.Println(utf16.Decode([]uint16{0xd800, 'a', 0xdc00, 0xd83d, 0xde00, 0xd83d}))
	fmt.Println(utf16.Encode([]rune("héllo, 世界 😀")))
	fmt.Println(string(utf16.Decode(utf16.Encode([]rune("héllo, 世界 😀")))))
	fmt.Println(utf16.Encode([]rune{}), len(utf16.Decode([]uint16{})))
}

func htmls() {
	ins := []string{"", "plain", "<a href=\"x\">'Tom' & \"Jerry\"</a>", "&amp;&lt;&gt;&quot;&#39;&#34;",
		"&amp", "&ampx", "&notit;", "&notin;", "&#x41;&#65;&#X42;", "&#0;&#x80;&#x9f;&#xd800;&#x110000;&#99999999999;",
		"&;&#;&#x;&#xg;", "a & b &c d", "&AElig;&aelig &Aacute", "&nbsp;&NotNestedGreaterGreater;&acE;",
		"&lt", "&lt;&LT;&Lt;", "x&yen;y&yen", "&#12;&#13;&#128512;", "&zwj;&zwnj;&ThickSpace;",
		strings.Repeat("&amp;", 50), "&", "&&&", "&#", "&#x", "&a", "&abcdefghijklmnopqrstuvwxyzabcdefghijkl;"}
	for _, s := range ins {
		e := html.EscapeString(s)
		u := html.UnescapeString(s)
		fmt.Printf("%q -> %q | %q | %v\n", s, e, u, html.UnescapeString(e) == s)
	}
}

// point has the host's layout (structs.HostLayout, a zero-size marker).
type point struct {
	_    structs.HostLayout
	x, y int32
}

func main() {
	p := point{x: 1, y: 2}
	fmt.Println(p.x, p.y)
	heaps()
	utf16s()
	htmls()
}
`
	goDiffRun(t, src)
}
