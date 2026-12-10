//go:build gbc

package main

// In-place delete and insert on an owned slice (docs/design/0072-
// translator-corpus-gaps-4.md decision 12 (B)): s = slices.Delete(s, i,
// j) destroys the elements [i, j) once and moves the tail down; s =
// slices.Insert(s, i, v...) moves the values in at i (a spread copies
// Copy elements). Both work on a variable or on a field reached through
// a mut borrow, for any element type. Tags print their destruction:
// the removed ones at the statement, the rest at the end of their owner,
// on a normal return, an early exit and a panic (bounds checked first,
// with Go's messages, the values not moved in destroyed). The leak check
// covers every element.

import (
	"fmt"
	"slices"
)

type Tag struct{ name string }

func (t mut[Tag]) Drop() { fmt.Println("drop", t.name) }

type Holder struct{ items []Tag }

func names(s view[Tag]) string {
	out := ""
	for i := range s {
		out += s[i].name + ","
	}
	return out
}

func tags(ns ...string) []Tag {
	var s []Tag
	for i := range ns {
		s = append(s, Tag{clone(ns[i])})
	}
	return s
}

func normal() {
	s := tags("a", "b", "c", "d", "e")
	s = slices.Delete(s, 1, 3)
	fmt.Println(names(s[:]), len(s), cap(s))
	s = slices.Insert(s, 1, Tag{"x"}, Tag{"y"})
	fmt.Println(names(s[:]), len(s))
	s = slices.Delete(s, 3, len(s)) // a truncation
	fmt.Println(names(s[:]), len(s))
	s = slices.Delete(s, 1, 1)   // nothing removed
	s = slices.Insert(s, len(s)) // nothing inserted
	s = slices.Insert(s, len(s), Tag{"z"})
	fmt.Println(names(s[:]))
	fmt.Println("normal end")
}

func field(h mut[Holder]) {
	h.items = slices.Insert(h.items, 0, Tag{"o"})
	h.items = slices.Delete(h.items, 2, 3)
	fmt.Println(names(h.items[:]))
}

func early(n int) int {
	s := tags("p", "q", "r")
	s = slices.Delete(s, 0, 1)
	if n > 0 {
		fmt.Println("early exit")
		return len(s)
	}
	s = slices.Insert(s, 0, Tag{"never"})
	return len(s)
}

func deletePanics() {
	defer func() { fmt.Println("recovered:", recover()) }()
	s := tags("u", "v")
	s = slices.Delete(s, 1, 3)
	fmt.Println("not reached", len(s))
}

func insertPanics() {
	defer func() { fmt.Println("recovered:", recover()) }()
	s := tags("w")
	s = slices.Insert(s, 2, Tag{"lost1"}, Tag{"lost2"})
	fmt.Println("not reached", len(s))
}

func orderPanics() {
	defer func() { fmt.Println("recovered:", recover()) }()
	s := tags("m", "n", "o")
	i, j := 2, 1
	s = slices.Delete(s, i, j)
	fmt.Println("not reached", len(s))
}

func plain() {
	ns := []int{1, 2, 3}
	ms := []int{7, 8}
	ns = slices.Insert(ns, 3, ms...)
	ns = slices.Insert(ns, 0, ns...) // the source is the slice itself
	ns = slices.Delete(ns, 1, 4)
	fmt.Println(ns, len(ns))
	var none []int
	none = slices.Delete(none, 0, 0)
	none = slices.Insert(none, 0, 5)
	fmt.Println(none)
}

func main() {
	normal()
	h := Holder{items: tags("p", "q")}
	field(mut(h))
	fmt.Println("early:", early(1))
	deletePanics()
	insertPanics()
	orderPanics()
	plain()
	fmt.Println("end")
}

// The equivalent Go program (it prints what GBC's destructors print by
// calling Drop where GBC destroys a value; del checks the bounds as
// append(s[:i], s[j:]...) does, the form the translator writes as
// slices.Delete: Go's own slices.Delete words a j past the length as
// "[:j] with capacity len"):
//
//	package main
//
//	import (
//		"fmt"
//		"slices"
//	)
//
//	type Tag struct{ name string }
//
//	func (t *Tag) Drop() { fmt.Println("drop", t.name) }
//
//	type Holder struct{ items []Tag }
//
//	func names(s []Tag) string {
//		out := ""
//		for i := range s {
//			out += s[i].name + ","
//		}
//		return out
//	}
//
//	func tags(ns ...string) []Tag {
//		var s []Tag
//		for i := range ns {
//			s = append(s, Tag{ns[i]})
//		}
//		return s
//	}
//
//	func dropAll(s []Tag) {
//		for i := range s {
//			s[i].Drop()
//		}
//	}
//
//	// del drops s[i:j], then deletes them (bounds as append(s[:i], s[j:]...))
//	func del(s []Tag, i, j int) []Tag {
//		_ = s[:i]
//		_ = s[j:]
//		dropAll(s[i:j])
//		return slices.Delete(s, i, j)
//	}
//
//	func normal() {
//		s := tags("a", "b", "c", "d", "e")
//		defer func() { dropAll(s) }()
//		s = del(s, 1, 3)
//		fmt.Println(names(s), len(s), cap(s))
//		s = slices.Insert(s, 1, Tag{"x"}, Tag{"y"})
//		fmt.Println(names(s), len(s))
//		s = del(s, 3, len(s))
//		fmt.Println(names(s), len(s))
//		s = del(s, 1, 1)
//		s = slices.Insert(s, len(s))
//		s = slices.Insert(s, len(s), Tag{"z"})
//		fmt.Println(names(s))
//		fmt.Println("normal end")
//	}
//
//	func field(h *Holder) {
//		h.items = slices.Insert(h.items, 0, Tag{"o"})
//		h.items = del(h.items, 2, 3)
//		fmt.Println(names(h.items))
//	}
//
//	func early(n int) int {
//		s := tags("p", "q", "r")
//		defer func() { dropAll(s) }()
//		s = del(s, 0, 1)
//		if n > 0 {
//			fmt.Println("early exit")
//			return len(s)
//		}
//		s = slices.Insert(s, 0, Tag{"never"})
//		return len(s)
//	}
//
//	func deletePanics() {
//		s := tags("u", "v")
//		defer func() { dropAll(s) }()
//		defer func() { fmt.Println("recovered:", recover()) }()
//		s = del(s, 1, 3)
//		fmt.Println("not reached", len(s))
//	}
//
//	func insertPanics() {
//		s := tags("w")
//		defer func() { dropAll(s) }()
//		defer func() { fmt.Println("recovered:", recover()) }()
//		v := []Tag{{"lost1"}, {"lost2"}}
//		defer func() {
//			if len(s) < 3 {
//				dropAll(v)
//			}
//		}()
//		s = slices.Insert(s, 2, v...)
//		fmt.Println("not reached", len(s))
//	}
//
//	func orderPanics() {
//		s := tags("m", "n", "o")
//		defer func() { dropAll(s) }()
//		defer func() { fmt.Println("recovered:", recover()) }()
//		i, j := 2, 1
//		_ = s[i:j]
//		s = del(s, i, j)
//		fmt.Println("not reached", len(s))
//	}
//
//	func plain() {
//		ns := []int{1, 2, 3}
//		ms := []int{7, 8}
//		ns = slices.Insert(ns, 3, ms...)
//		ns = slices.Insert(ns, 0, ns...)
//		ns = slices.Delete(ns, 1, 4)
//		fmt.Println(ns, len(ns))
//		var none []int
//		none = slices.Delete(none, 0, 0)
//		none = slices.Insert(none, 0, 5)
//		fmt.Println(none)
//	}
//
//	func main() {
//		normal()
//		h := Holder{items: tags("p", "q")}
//		defer func() { dropAll(h.items) }()
//		field(&h)
//		fmt.Println("early:", early(1))
//		deletePanics()
//		insertPanics()
//		orderPanics()
//		plain()
//		fmt.Println("end")
//	}
