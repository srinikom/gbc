// gocompat

// container/list in Go source (docs/design/0067-linked-containers.md):
// elements are GBC handles, e.Next()/e.Value go through the list the
// element belongs to. A word-frequency LRU over a text: the cache keeps
// *list.Element in a map, moves hits to the front, updates values in
// place, and evicts the back element reading its value after Remove;
// then a queue drained from the front and a list filtered while it is
// walked.
package main

import (
	"container/list"
	"fmt"
	"strings"
)

type item struct {
	word  string
	count int
}

type LRU struct {
	cap   int
	order *list.List
	index map[string]*list.Element
}

func (c *LRU) touch(w string) {
	if e, ok := c.index[w]; ok {
		e.Value.(*item).count++
		c.order.MoveToFront(e)
		return
	}
	c.index[w] = c.order.PushFront(&item{word: w, count: 1})
	if c.order.Len() > c.cap {
		old := c.order.Back()
		c.order.Remove(old)
		it := old.Value.(*item)
		delete(c.index, it.word)
		fmt.Printf("evict %s(%d)\n", it.word, it.count)
	}
}

func (c *LRU) dump() {
	var parts []string
	for e := c.order.Front(); e != nil; e = e.Next() {
		it := e.Value.(*item)
		parts = append(parts, fmt.Sprintf("%s:%d", it.word, it.count))
	}
	fmt.Println(strings.Join(parts, " "))
}

func main() {
	c := &LRU{cap: 3, order: list.New(), index: map[string]*list.Element{}}
	for _, w := range strings.Fields("the cat sat on the mat the cat ran") {
		c.touch(w)
	}
	c.dump()

	var q list.List
	for i := 1; i <= 5; i++ {
		q.PushBack(i * i)
	}
	for q.Len() > 0 {
		fmt.Print(q.Remove(q.Front()), " ")
	}
	fmt.Println(q.Len())

	l := list.New()
	for _, s := range []string{"keep", "drop", "keep2", "drop2", "keep3"} {
		l.PushBack(s)
	}
	for e := l.Front(); e != nil; {
		next := e.Next()
		if strings.HasPrefix(e.Value.(string), "drop") {
			l.Remove(e)
		}
		e = next
	}
	for e := l.Back(); e != nil; e = e.Prev() {
		fmt.Print(e.Value, " ")
	}
	fmt.Println(l.Len())
}
