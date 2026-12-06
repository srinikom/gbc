//go:build gbc

package main

// container/list's GBC API (docs/design/0067-linked-containers.md): the
// list owns its values in an arena, Elements are copied handles, values
// are reached through the list (l.Value(e) borrows it). Destruction
// counters (Tag's Drop) show each value destroyed exactly once: moved
// out by Remove, kept by Detach until its slot is reused, replaced by
// SetValue, dropped by an insertion at a foreign mark, by Init, by the
// list's destruction, and while a panic unwinds. Stale and foreign
// handles get Go's results where Go's need no old value, and panic
// where they do (recovered here). Not Go syntax; the equivalent Go
// program is recorded at the end of this file (go run prints the same
// output; it calls Drop where GBC destroys a value, and prints the
// GBC-only panics).

import (
	"container/list"
	"fmt"
)

type Tag struct{ name string }

func (t mut[Tag]) Drop() { fmt.Println("drop", t.name) }

func show(l ref[list.List]) {
	fmt.Print("[")
	for e := l.Front(); !e.IsNil(); e = l.Next(e) {
		switch v := l.Value(e).(type) {
		case *Tag:
			fmt.Print(" ", v.name)
		default:
			fmt.Print(" ", v)
		}
	}
	fmt.Print(" ] back:")
	for e := l.Back(); !e.IsNil(); e = l.Prev(e) {
		switch v := l.Value(e).(type) {
		case *Tag:
			fmt.Print(" ", v.name)
		default:
			fmt.Print(" ", v)
		}
	}
	fmt.Println(" len", l.Len())
}

func name(l ref[list.List], e list.Element) string {
	return clone(l.Value(e).(*Tag).name)
}

func try(what string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(what, "panic:", r)
		}
	}()
	f()
}

// unwind panics with a list holding values: they are destroyed while
// the panic unwinds.
func unwind() {
	var l list.List
	l.PushBack(&Tag{"u1"})
	l.PushBack(&Tag{"u2"})
	panic("boom")
}

func main() {
	l := list.New()
	a := l.PushBack(&Tag{"a"})
	b := l.PushBack(&Tag{"b"})
	c := l.PushFront(&Tag{"c"})
	d := l.InsertBefore(&Tag{"d"}, b)
	l.InsertAfter(&Tag{"e"}, b)
	show(&*l)

	l.MoveToFront(b)
	l.MoveToBack(c)
	l.MoveBefore(a, b)
	l.MoveAfter(d, c)
	l.MoveBefore(a, a) // e == mark: no-op
	show(&*l)

	// handles are plain data
	h := a
	fmt.Println(name(&*l, h), name(&*l, l.Next(h)), l.Prev(h).IsNil())

	// Remove moves the value out; Detach keeps it readable
	{
		v := l.Remove(d)
		fmt.Println("removed", v.(*Tag).name)
	}
	l.Detach(a)
	fmt.Println("detached", name(&*l, a), l.Next(a).IsNil(), l.Prev(a).IsNil())
	show(&*l)
	l.Detach(a)     // again: no-op
	l.MoveToFront(a) // not in the list: no-op
	fmt.Println(l.InsertAfter(&Tag{"x"}, a).IsNil())
	show(&*l)

	// freed slots are reused oldest first: d's (already empty), then a's
	f := l.PushBack(&Tag{"f"})
	fmt.Println("pushed", name(&*l, f), name(&*l, a))
	g := l.PushBack(&Tag{"g"})
	fmt.Println("pushed", name(&*l, g))
	fmt.Println(l.Next(a).IsNil(), l.Prev(a).IsNil())
	l.MoveToFront(a)
	l.Detach(a)
	try("Value", func() { fmt.Println(l.Value(a)) })
	try("Remove", func() { l.Remove(a) })
	show(&*l)

	// SetValue destroys the old value; ValueMut writes through
	l.SetValue(b, &Tag{"b2"})
	l.ValueMut(b).(*Tag).name = "b3"
	show(&*l)

	// another list's elements
	m := list.New()
	fe := m.PushBack(7)
	l.MoveToFront(fe)
	l.Detach(fe)
	fmt.Println(l.Next(fe).IsNil(), l.InsertBefore(&Tag{"y"}, fe).IsNil())
	try("foreign", func() { fmt.Println(l.Value(fe)) })
	fmt.Println(m.Value(fe), m.Len())

	// copies of basic values
	m.PushBack("s")
	m.PushFront(1.5)
	l.PushBackList(&*m)
	l.PushFrontList(&*m)
	show(&*l)
	n := list.New()
	n.PushBack(&Tag{"t"})
	try("PushBackList", func() { m.PushBackList(&*n) })
	show(&*m)

	// the zero List is ready to use; Init clears and makes old handles foreign
	var z list.List
	fmt.Println(z.Len(), z.Front().IsNil(), z.Back().IsNil())
	z.PushBack(&Tag{"z1"})
	z1 := z.Front()
	z.PushBack(&Tag{"z2"})
	z.Init()
	fmt.Println("init", z.Len(), z.Next(z1).IsNil())
	try("after Init", func() { fmt.Println(z.Value(z1)) })
	z.PushBack(&Tag{"z3"})
	show(&z)

	try("unwind", unwind)
	fmt.Println("end")
}

/* The equivalent Go program:

package main

import (
	"container/list"
	"fmt"
)

type Tag struct{ name string }

func (t *Tag) Drop() { fmt.Println("drop", t.name) }

func show(l *list.List) {
	fmt.Print("[")
	for e := l.Front(); e != nil; e = e.Next() {
		switch v := e.Value.(type) {
		case *Tag:
			fmt.Print(" ", v.name)
		default:
			fmt.Print(" ", v)
		}
	}
	fmt.Print(" ] back:")
	for e := l.Back(); e != nil; e = e.Prev() {
		switch v := e.Value.(type) {
		case *Tag:
			fmt.Print(" ", v.name)
		default:
			fmt.Print(" ", v)
		}
	}
	fmt.Println(" len", l.Len())
}

func name(e *list.Element) string { return e.Value.(*Tag).name }

func try(what string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(what, "panic:", r)
		}
	}()
	f()
}

func unwind() {
	var l list.List
	l.PushBack(&Tag{"u1"})
	l.PushBack(&Tag{"u2"})
	defer func() {
		for e := l.Front(); e != nil; e = e.Next() {
			e.Value.(*Tag).Drop()
		}
	}()
	panic("boom")
}

func main() {
	l := list.New()
	a := l.PushBack(&Tag{"a"})
	b := l.PushBack(&Tag{"b"})
	c := l.PushFront(&Tag{"c"})
	d := l.InsertBefore(&Tag{"d"}, b)
	l.InsertAfter(&Tag{"e"}, b)
	show(l)

	l.MoveToFront(b)
	l.MoveToBack(c)
	l.MoveBefore(a, b)
	l.MoveAfter(d, c)
	l.MoveBefore(a, a)
	show(l)

	h := a
	fmt.Println(name(h), name(h.Next()), h.Prev() == nil)

	{
		v := l.Remove(d)
		fmt.Println("removed", v.(*Tag).name)
		v.(*Tag).Drop()
	}
	l.Remove(a)
	fmt.Println("detached", name(a), a.Next() == nil, a.Prev() == nil)
	show(l)
	l.Remove(a)
	l.MoveToFront(a)
	x := &Tag{"x"}
	ok := l.InsertAfter(x, a) == nil
	x.Drop() // GBC destroys the value at once
	fmt.Println(ok)
	show(l)

	f := l.PushBack(&Tag{"f"})
	fmt.Println("pushed", name(f), name(a))
	a.Value.(*Tag).Drop() // GBC: a's slot is reused here
	g := l.PushBack(&Tag{"g"})
	fmt.Println("pushed", name(g))
	fmt.Println(a.Next() == nil, a.Prev() == nil)
	l.MoveToFront(a)
	l.Remove(a)
	fmt.Println("Value panic: list: element used after its slot was reused") // GBC only
	fmt.Println("Remove panic: list: element used after its slot was reused") // GBC only
	show(l)

	b.Value.(*Tag).Drop()
	b.Value = &Tag{"b2"}
	b.Value.(*Tag).name = "b3"
	show(l)

	m := list.New()
	fe := m.PushBack(7)
	l.MoveToFront(fe)
	l.Remove(fe)
	y := &Tag{"y"}
	ok = l.InsertBefore(y, fe) == nil
	y.Drop()
	fmt.Println(fe.Next() == nil, ok)
	fmt.Println("foreign panic: list: element of another list") // GBC only
	fmt.Println(fe.Value, m.Len())

	m.PushBack("s")
	m.PushFront(1.5)
	l.PushBackList(m)
	l.PushFrontList(m)
	show(l)
	n := list.New()
	n.PushBack(&Tag{"t"})
	fmt.Println("PushBackList panic: list: PushBackList and PushFrontList copy only booleans, numbers and strings") // GBC only
	show(m)

	var z list.List
	fmt.Println(z.Len(), z.Front() == nil, z.Back() == nil)
	z.PushBack(&Tag{"z1"})
	z1 := z.Front()
	z.PushBack(&Tag{"z2"})
	for e := z.Front(); e != nil; e = e.Next() {
		e.Value.(*Tag).Drop()
	}
	z.Init()
	fmt.Println("init", z.Len(), z1.Next() != nil) // Go: z1 still links the old chain; GBC: z1 is foreign, Next is nil
	fmt.Println("after Init panic: list: element of another list") // GBC only
	z.PushBack(&Tag{"z3"})
	show(&z)

	try("unwind", unwind)
	fmt.Println("end")
	// GBC destroys z, n, m and l (each list in slot order): emulated
	z.Front().Value.(*Tag).Drop()
	n.Front().Value.(*Tag).Drop()
	for _, t := range []*list.Element{g, b, c, f, l.Front().Next().Next().Next().Next()} {
		t.Value.(*Tag).Drop()
	}
}
*/
