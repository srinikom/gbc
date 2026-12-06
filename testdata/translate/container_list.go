package main

// container/list elements as handles (M74,
// docs/design/0067-linked-containers.md): e.Next(), e.Prev() and
// e.Value become calls on the list the element belongs to (made by it,
// passed to it, or the receiver's only list), nil comparisons IsNil,
// handle comparisons Equal, a Remove whose result is unused Detach.

import (
	"container/list"
	"fmt"
)

type entry struct {
	key   string
	value int
}

type Cache struct {
	max   int
	ll    *list.List
	items map[string]*list.Element
}

func (c *Cache) Get(key string) (int, bool) {
	if e, ok := c.items[key]; ok {
		c.ll.MoveToFront(e)
		return e.Value.(*entry).value, true
	}
	return 0, false
}

func (c *Cache) Add(key string, value int) {
	if e, ok := c.items[key]; ok {
		c.ll.MoveToFront(e)
		e.Value.(*entry).value = value
		return
	}
	c.items[key] = c.ll.PushFront(&entry{key, value})
	if c.ll.Len() > c.max {
		last := c.ll.Back()
		c.ll.Remove(last)
		delete(c.items, last.Value.(*entry).key)
	}
}

func (c *Cache) Keys() []string {
	var keys []string
	for e := c.ll.Front(); e != nil; e = e.Next() {
		keys = append(keys, e.Value.(*entry).key)
	}
	return keys
}

func find(l *list.List, s string) *list.Element {
	for e := l.Front(); e != nil; e = e.Next() {
		if e.Value.(string) == s {
			return e
		}
	}
	return nil
}

func main() {
	l := list.New().Init()
	for i := 0; i < 6; i++ {
		l.PushBack(i)
	}
	for e := l.Front(); e != nil; {
		next := e.Next()
		if e.Value.(int)%2 == 0 {
			l.Remove(e)
		}
		e = next
	}
	for e := l.Back(); e != nil; e = e.Prev() {
		fmt.Print(e.Value, " ")
	}
	fmt.Println(l.Len())
	first := l.Front()
	first.Value = 10
	v := l.Remove(first)
	fmt.Println(v, first.Next() == nil, first == l.Front())

	c := &Cache{max: 2, ll: list.New(), items: map[string]*list.Element{}}
	c.Add("a", 1)
	c.Add("b", 2)
	c.Get("a")
	c.Add("c", 3)
	c.Add("a", 4)
	fmt.Println(c.Keys())
	fmt.Println(c.Get("a"))

	words := list.New()
	words.PushBack("x")
	words.PushBack("y")
	fmt.Println(find(words, "y") != nil, find(words, "z") == nil)
}
