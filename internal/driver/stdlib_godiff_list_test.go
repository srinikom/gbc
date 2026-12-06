package driver_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// TestStdDifferentialList: container/list (M74 T2,
// docs/design/0067-linked-containers.md), Go programs over Go's API
// translated to GBC's handles: every List method and Element member,
// the zero List, list.New().Init(), nil and handle comparisons,
// iteration forwards and backwards, removal while iterating (and the
// classic mistake that stops after the first removal), an LRU cache
// (elements in a map, values read and written through, the eviction
// reading a removed element's value), struct and string values,
// handles in slices and map keys, removed elements (Next/Prev nil,
// Value kept, Remove/Move no-ops, insertions at them nil), elements of
// another list (no-ops, nil insertions), stale handles whose slots
// were reused where Go's result needs no old value, PushBackList and
// PushFrontList of basic values. Output equal to Go's.
func TestStdDifferentialList(t *testing.T) {
	goDiffRun(t, listProg)
}

const listProg = `package main

import (
	"container/list"
	"fmt"
	"strings"
)

func show(name string, l *list.List) {
	var b strings.Builder
	for e := l.Front(); e != nil; e = e.Next() {
		fmt.Fprint(&b, " ", e.Value)
	}
	b.WriteString(" |")
	for e := l.Back(); e != nil; e = e.Prev() {
		fmt.Fprint(&b, " ", e.Value)
	}
	fmt.Printf("%s:%s len=%d\n", name, b.String(), l.Len())
}

type entry struct {
	key   string
	value int
}

type Cache struct {
	max   int
	ll    *list.List
	items map[string]*list.Element
}

func NewCache(max int) *Cache {
	return &Cache{max: max, ll: list.New(), items: map[string]*list.Element{}}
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
	e := c.ll.PushFront(&entry{key, value})
	c.items[key] = e
	if c.ll.Len() > c.max {
		c.removeOldest()
	}
}

func (c *Cache) removeOldest() {
	e := c.ll.Back()
	if e != nil {
		c.removeElement(e)
	}
}

func (c *Cache) removeElement(e *list.Element) {
	c.ll.Remove(e)
	kv := e.Value.(*entry)
	delete(c.items, kv.key)
	fmt.Println("evict", kv.key, kv.value)
}

func (c *Cache) Keys() []string {
	var keys []string
	for e := c.ll.Front(); e != nil; e = e.Next() {
		keys = append(keys, e.Value.(*entry).key)
	}
	return keys
}

func (c *Cache) Bump(key string) {
	e, ok := c.items[key]
	if !ok {
		return
	}
	ent := e.Value.(*entry)
	ent.value *= 2
	c.ll.MoveToBack(e)
}

func basics() {
	l := list.New()
	show("empty", l)
	fmt.Println(l.Front() == nil, l.Back() == nil)
	e4 := l.PushBack(4)
	e1 := l.PushFront(1)
	e3 := l.InsertBefore(3, e4)
	e2 := l.InsertAfter(2, e1)
	l.PushBack(5)
	show("pushed", l)
	fmt.Println(e1.Value, e2.Value, e3.Value, e4.Value)
	fmt.Println(e1.Next() == e2, e2.Prev() == e1, e1.Prev() == nil, l.Back().Next() == nil)
	fmt.Println(e1 == e2, e1 != e2, l.Front() == e1, l.Back() != e4)

	l.MoveToFront(e4)
	show("MoveToFront", l)
	l.MoveToFront(e4)
	show("MoveToFront again", l)
	l.MoveToBack(e1)
	show("MoveToBack", l)
	l.MoveToBack(e1)
	l.MoveBefore(e1, e4)
	show("MoveBefore", l)
	l.MoveAfter(e4, e3)
	show("MoveAfter", l)
	l.MoveBefore(e2, e2)
	l.MoveAfter(e2, e2)
	show("self moves", l)
	l.MoveAfter(e3, e2)
	l.MoveBefore(e2, e3)
	show("neighbour moves", l)

	e3.Value = 30
	fmt.Println(e3.Value)
	v := l.Remove(e2)
	fmt.Println("removed", v, l.Len())
	show("after Remove", l)

	l.Init()
	show("Init", l)
	l.PushBack("again")
	show("after Init", l)

	m := list.New().Init()
	m.PushBack(1)
	show("New().Init()", m)
}

func iterate() {
	l := list.New()
	for i := 0; i < 8; i++ {
		l.PushBack(i)
	}
	for e := l.Front(); e != nil; {
		next := e.Next()
		if e.Value.(int)%3 == 0 {
			l.Remove(e)
		}
		e = next
	}
	show("removed multiples of 3", l)
	e := l.Front()
	for i, n := 0, l.Len(); i < n; i++ {
		next := e.Next()
		if e.Value.(int)%2 != 0 {
			l.MoveToBack(e)
		}
		e = next
	}
	show("evens first", l)
	sum := 0
	for e := l.Front(); e != nil; e = e.Next() {
		sum += e.Value.(int)
	}
	fmt.Println("sum", sum)
	// the classic mistake: Next of a removed element is nil
	n := 0
	for e := l.Front(); e != nil; e = e.Next() {
		l.Remove(e)
		n++
	}
	fmt.Println("removed", n)
	show("after mistake", l)
	// remove everything properly
	for e := l.Front(); e != nil; e = l.Front() {
		l.Remove(e)
	}
	show("cleared", l)
}

func removed() {
	l := list.New()
	a := l.PushBack("a")
	b := l.PushBack("b")
	c := l.PushBack("c")
	l.Remove(b)
	fmt.Println(b.Value, b.Next() == nil, b.Prev() == nil)
	fmt.Println(l.Remove(b), l.Len())
	l.MoveToFront(b)
	l.MoveToBack(b)
	l.MoveBefore(b, a)
	l.MoveAfter(a, b)
	l.MoveBefore(c, b)
	fmt.Println(l.InsertBefore("x", b) == nil, l.InsertAfter("y", b) == nil)
	show("after no-ops", l)
	b.Value = "B"
	fmt.Println(b.Value)
	// slots reused: Go's results that need no old value
	l.PushBack("d")
	l.PushBack("e")
	fmt.Println(b.Next() == nil, b.Prev() == nil)
	l.Remove(b)
	l.MoveToFront(b)
	fmt.Println(l.InsertAfter("z", b) == nil)
	show("after reuse", l)
	fmt.Println(a.Value, c.Value)
}

func foreign() {
	l := list.New()
	m := list.New()
	a := l.PushBack(1)
	x := m.PushBack(10)
	m.PushBack(20)
	l.Remove(x)
	l.MoveToFront(x)
	l.MoveToBack(x)
	l.MoveBefore(x, a)
	l.MoveAfter(a, x)
	fmt.Println(l.InsertBefore(2, x) == nil, l.InsertAfter(3, x) == nil)
	show("l", l)
	show("m", m)
	fmt.Println(x.Value, x.Next().Value, a.Value)
}

func zero() {
	var l list.List
	show("zero", &l)
	l.PushFront(2)
	l.PushFront(1)
	l.PushBack(3)
	show("zero pushed", &l)
	var o list.List
	o.PushBack("o")
	l.PushBackList(&o)
	l.PushFrontList(&o)
	show("lists", &l)
	other := list.New()
	other.PushBack(1.5)
	other.PushBack(true)
	other.PushBack(int8(-3))
	other.PushBack(uint64(7))
	other.PushBack("str")
	l.PushBackList(other)
	l.PushFrontList(other)
	show("basic copies", &l)
	show("other", other)
	var empty list.List
	l.PushBackList(&empty)
	l.PushFrontList(list.New())
	fmt.Println(l.Len())
}

func handles() {
	l := list.New()
	var es []*list.Element
	for _, s := range []string{"p", "q", "r", "s"} {
		es = append(es, l.PushBack(s))
	}
	seen := map[*list.Element]bool{}
	for _, e := range es {
		seen[e] = true
	}
	fmt.Println(len(seen), seen[es[2]], seen[l.Front()])
	var none *list.Element
	fmt.Println(none == nil, es[0] != nil)
	none = es[1]
	fmt.Println(none == es[1], none.Value)
	none = nil
	fmt.Println(none == nil)
	l.Remove(es[1])
	l.MoveToBack(es[0])
	show("handles", l)
	fmt.Println(find(l, "s") == es[3], find(l, "nope") == nil)
}

func find(l *list.List, s string) *list.Element {
	for e := l.Front(); e != nil; e = e.Next() {
		if e.Value.(string) == s {
			return e
		}
	}
	return nil
}

func lru() {
	c := NewCache(3)
	for i, k := range []string{"a", "b", "c", "a", "d", "b", "e", "a", "c"} {
		if v, ok := c.Get(k); ok {
			fmt.Println("hit", k, v)
			continue
		}
		c.Add(k, i)
	}
	c.Add("e", 100)
	c.Bump("e")
	fmt.Println(c.Keys(), c.ll.Len(), len(c.items))
	fmt.Println(c.Get("e"))
}

func main() {
	basics()
	iterate()
	removed()
	foreign()
	zero()
	handles()
	lru()
}
`

// TestListHandlePanics: the GBC-only panics of container/list (0067
// decision 6): reading the value of an element whose slot was reused,
// or of an element of another list (the translator's choice of list
// was wrong), Remove's result of such elements, and PushBackList of a
// value GBC cannot copy. Go prints the old values instead; GBC panics
// with these messages (docs/limitations.md).
func TestListHandlePanics(t *testing.T) {
	const src = `package main

import (
	"container/list"
	"fmt"
)

type Owner struct {
	ll *list.List
}

// show reads e through o's only list: e may belong to another list.
func (o *Owner) show(e *list.Element) {
	fmt.Println(e.Value)
}

func try(what string, f func()) {
	defer func() {
		fmt.Println(what, "panic:", recover())
	}()
	f()
}

func main() {
	l := list.New()
	e := l.PushBack(1)
	l.Remove(e)
	l.PushBack(2)
	try("reused", func() { fmt.Println(e.Value) })
	try("reused Remove", func() { v := l.Remove(e); fmt.Println(v) })
	try("reused set", func() { e.Value = 3 })

	o := &Owner{ll: list.New()}
	o.ll.PushBack("mine")
	f := l.Front()
	try("foreign", func() { o.show(f) })

	m := list.New()
	m.PushBack(&Owner{})
	try("PushBackList", func() { l.PushBackList(m) })
	fmt.Println(l.Len(), m.Len())
}
`
	want := `reused panic: list: element used after its slot was reused
reused Remove panic: list: element used after its slot was reused
reused set panic: list: element used after its slot was reused
foreign panic: list: element of another list
PushBackList panic: list: PushBackList and PushFrontList copy only booleans, numbers and strings
1 1
`
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := compileFixture([]string{file}, "go", false)
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(dir, "prog")
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: os.Getenv("GBC_SANITIZE") == "1"}); err != nil {
		t.Fatal(err)
	}
	if got := runProg(t, exe, dir, nil); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, strings.TrimSpace(want))
	}
}
