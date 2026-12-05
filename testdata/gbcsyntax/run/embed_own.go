//go:build gbc

package main

import (
	"errors"
	"fmt"
)

// Embedding with ownership (docs/design/0021-embedding.md): owned and
// boxed embedded fields, promoted ref/mut methods, disjoint borrows of
// sibling fields, destruction order, promotion through interfaces, and
// nil embedded boxes.

type Res struct{ id int }

func (r mut[Res]) Drop()        { fmt.Println("drop res", r.id) }
func (r ref[Res]) ID() int      { return r.id }
func (r mut[Res]) Renum(id int) { r.id = id }

type Name struct{ s string }

func (n ref[Name]) String() string { return "name:" + n.s }

type Base struct {
	Res
	tag string
}

func (b mut[Base]) Drop() { fmt.Println("drop base", b.tag) }

type Holder struct {
	*Base
	*Name
	count int
}

type IDer interface {
	ID() int
	Renum(mut, id int)
}

type Failure struct {
	error
	code int
}

type Span[a lifetime] struct {
	s ref[string, a]
}

func (p ref[Span[a]]) Len() int { return len(*p.s) }

// A borrowing struct embedded in another borrowing struct.
type Labeled[a lifetime] struct {
	Span[a]
	n int
}

func bump(p mut[int], q mut[string]) {
	*p++
	*q += "!"
}

func main() {
	{
		h := Holder{Base: &Base{Res{7}, "boxed"}, Name: &Name{"h"}}
		fmt.Println(h.ID(), h.tag, h.s)
		h.Renum(70) // through the box: h.Base.Res.Renum
		bump(mut(h.count), mut(h.tag))
		bump(mut(h.Base.Res.id), mut(h.s)) // disjoint places
		fmt.Println(h.ID(), h.count, h.tag, h.s)
		fmt.Println(h) // promoted String through the boxed *Name
		var i IDer = &Holder{Base: &Base{Res{8}, "dyn"}}
		i.Renum(80)
		fmt.Println(i.ID())
		r := ref[IDer](&h)
		fmt.Println(r.ID())
	}
	fmt.Println("--- move")
	{
		h := Holder{Base: &Base{Res{5}, "moved"}, Name: &Name{"m"}}
		id := h.ID // method value: borrows h.Base for its lifetime
		fmt.Println(id())
		b := h.Base // moves the box out; h.Base is reassigned below
		fmt.Println(b.tag, h.count)
		h.Base = &Base{Res{6}, "new"}
		fmt.Println(h.ID(), b.ID())
	}
	fmt.Println("--- borrowing")
	{
		str := "hello"
		l := Labeled{Span{&str}, 3}
		fmt.Println(l.Len(), *l.s, l.n)
	}
	fmt.Println("--- order")
	{
		b := Base{Res{1}, "outer"}
		b2 := Base{Res{2}, "replaced"}
		b.Res = Res{3} // destroys Res 1
		b2 = b         // destroys b2 (base, then its Res 2)
		fmt.Println(b2.ID())
	}
	fmt.Println("--- errors")
	var f Failure = Failure{errors.New("disk full"), 28}
	fmt.Println(f.Error(), f.code)
	fmt.Println(f)
	var e error = &Failure{fmt.Errorf("wrapped: %d", 5), 1}
	fmt.Println(e)
	fmt.Println("--- nil")
	defer func() {
		fmt.Println("recovered:", recover())
	}()
	var empty Holder
	fmt.Println(empty) // String through a nil *Name: reported like Go's fmt
	var n ref[IDer] = &empty
	fmt.Println(n.ID())
}
