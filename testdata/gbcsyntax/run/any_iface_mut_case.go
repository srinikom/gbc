//go:build gbc

package main

// case Counter (an interface with a mutating method) in type switches
// and assertions over a mut[any] (maintenance 2026-12-10; 0005, 0076
// decision 1 (A)). The binding is a mut[Counter], an exclusive borrow
// of the dynamic value, so Inc writes through to the caller's value: a
// K lent directly, a *K box held by a lent any variable (seen through
// when the switch has no case *any), an element of a ...mut[any] list,
// a lent Counter. A K value boxed into an any follows Go's method set
// (Go's any(K{}) has no pointer-receiver methods): it matches neither
// Counter nor Getter. A switch with a case *any binds a lent variable
// there, as Go's *any. The equivalent Go program is at the end; its go
// run output is the golden.

import "fmt"

type Counter interface {
	Inc(mut)
	Get() int
}

type Getter interface {
	Get() int
}

type K struct{ N int }

func (k mut[K]) Inc()     { k.N++ }
func (k ref[K]) Get() int { return k.N }

// S is not Copy: the binding borrows it in place.
type S struct {
	Name string
	N    int
}

func (s mut[S]) Inc()     { s.N++ }
func (s ref[S]) Get() int { return s.N }

func plain(x mut[any]) {
	switch v := x.(type) {
	case Counter:
		v.Inc()
		fmt.Println("plain: counter", v.Get())
	case Getter:
		fmt.Println("plain: getter", v.Get())
	default:
		fmt.Println("plain: other")
	}
}

func withSlot(x mut[any]) {
	switch v := x.(type) {
	case Counter:
		v.Inc()
		fmt.Println("slot: counter", v.Get())
	case *any:
		fmt.Println("slot: variable")
	}
}

func list(xs ...mut[any]) {
	for i := range xs {
		switch v := xs[i].(type) {
		case Counter:
			v.Inc()
			fmt.Println("list: counter", v.Get())
		default:
			fmt.Println("list: other")
		}
	}
}

func assert(x mut[any]) {
	c := x.(Counter)
	c.Inc()
	c.Inc()
}

func shared(x ref[any]) {
	switch v := x.(type) {
	case Counter:
		fmt.Println("shared: counter", v.Get())
	default:
		fmt.Println("shared: other")
	}
}

func main() {
	k := K{1}
	s := S{"s", 10}
	var boxed any = &K{20}
	var val any = K{30}
	var c Counter = &K{40}

	plain(mut(k))
	plain(mut(s))
	plain(mut(boxed))
	plain(mut(val))
	plain(mut(c))
	withSlot(mut(k))
	withSlot(mut(boxed))
	list(mut(k), mut(s), mut(val))
	assert(mut(k))
	assert(mut(boxed))
	shared(&k)
	shared(&boxed)
	shared(&val)
	fmt.Println(k, s, boxed, val, c)
}

// The equivalent Go program (a K or S lent directly is its pointer, a
// lent any variable is the pointer it holds for plain and assert, and
// &boxed / &val (a *any) where a switch has a case *any or the variable
// holds a K value):
//
//	package main
//
//	import "fmt"
//
//	type Counter interface {
//		Inc()
//		Get() int
//	}
//
//	type Getter interface {
//		Get() int
//	}
//
//	type K struct{ N int }
//
//	func (k *K) Inc()     { k.N++ }
//	func (k *K) Get() int { return k.N }
//
//	type S struct {
//		Name string
//		N    int
//	}
//
//	func (s *S) Inc()     { s.N++ }
//	func (s *S) Get() int { return s.N }
//
//	func plain(x any) {
//		switch v := x.(type) {
//		case Counter:
//			v.Inc()
//			fmt.Println("plain: counter", v.Get())
//		case Getter:
//			fmt.Println("plain: getter", v.Get())
//		default:
//			fmt.Println("plain: other")
//		}
//	}
//
//	func withSlot(x any) {
//		switch v := x.(type) {
//		case Counter:
//			v.Inc()
//			fmt.Println("slot: counter", v.Get())
//		case *any:
//			fmt.Println("slot: variable")
//		}
//	}
//
//	func list(xs ...any) {
//		for i := range xs {
//			switch v := xs[i].(type) {
//			case Counter:
//				v.Inc()
//				fmt.Println("list: counter", v.Get())
//			default:
//				fmt.Println("list: other")
//			}
//		}
//	}
//
//	func assert(x any) {
//		c := x.(Counter)
//		c.Inc()
//		c.Inc()
//	}
//
//	func shared(x any) {
//		switch v := x.(type) {
//		case Counter:
//			fmt.Println("shared: counter", v.Get())
//		default:
//			fmt.Println("shared: other")
//		}
//	}
//
//	func main() {
//		k := K{1}
//		s := S{"s", 10}
//		var boxed any = &K{20}
//		var val any = K{30}
//		var c Counter = &K{40}
//
//		plain(&k)
//		plain(&s)
//		plain(boxed)
//		plain(&val)
//		plain(c)
//		withSlot(&k)
//		withSlot(&boxed)
//		list(&k, &s, &val)
//		assert(&k)
//		assert(boxed)
//		shared(&k)
//		shared(boxed)
//		shared(val)
//		fmt.Println(k, s, boxed, val, c)
//	}
