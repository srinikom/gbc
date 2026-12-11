//go:build gbc

package main

// An arc handle implements an interface whose methods its value declares
// with shared receivers (M99 T10, docs/design/0078-os-net-http-slog-
// coverage.md decision 8: *slog.LevelVar as a slog.Leveler): calls go
// through the handle to the shared value, clones of the interface (a
// cloneable one, 0039) are new handles, and the value is dropped with
// the last handle. A handle prints through its value's String method.

import (
	"fmt"
	"sync/atomic"
)

type Leveler interface {
	cloneable
	Level() int
}

type Getter interface {
	Level() int
}

type Var struct {
	v atomic.Int64
}

func (v ref[Var]) Level() int     { return int(v.v.Load()) }
func (v ref[Var]) Set(n int)      { v.v.Store(int64(n)) }
func (v ref[Var]) String() string { return fmt.Sprintf("Var(%d)", v.Level()) }

var drops atomic.Int64

type Res struct{ name string }

func (r ref[Res]) Level() int { return len(r.name) }
func (r mut[Res]) Drop()      { drops.Add(1) }

func main() {
	h := arc(Var{})
	var l Leveler = clone(h)
	var l2 Leveler = clone(l)
	h.Set(3)
	fmt.Println(l.Level(), l2.Level(), h)
	var g any = clone(h)
	if lv, ok := g.(Getter); ok {
		h.Set(4)
		fmt.Println("as Getter", lv.Level())
	}
	fmt.Println(g)

	func() {
		r := arc(Res{"abcde"})
		var a Getter = clone(r)
		var b Getter = r
		fmt.Println(a.Level(), b.Level(), drops.Load())
	}()
	fmt.Println("drops", drops.Load())
}

// The equivalent Go program (its go run output is the golden):
//
//	package main
//
//	import (
//		"fmt"
//		"sync/atomic"
//	)
//
//	type Leveler interface{ Level() int }
//	type Getter interface{ Level() int }
//
//	type Var struct{ v atomic.Int64 }
//
//	func (v *Var) Level() int     { return int(v.v.Load()) }
//	func (v *Var) Set(n int)      { v.v.Store(int64(n)) }
//	func (v *Var) String() string { return fmt.Sprintf("Var(%d)", v.Level()) }
//
//	var drops int
//
//	type Res struct{ name string }
//
//	func (r *Res) Level() int { return len(r.name) }
//
//	func main() {
//		h := &Var{}
//		var l Leveler = h
//		var l2 Leveler = l
//		h.Set(3)
//		fmt.Println(l.Level(), l2.Level(), h)
//		var g any = h
//		if lv, ok := g.(Getter); ok {
//			h.Set(4)
//			fmt.Println("as Getter", lv.Level())
//		}
//		fmt.Println(g)
//
//		func() {
//			r := &Res{"abcde"}
//			var a Getter = r
//			var b Getter = r
//			fmt.Println(a.Level(), b.Level(), drops)
//			drops++ // GBC: Res's Drop when the last handle goes
//		}()
//		fmt.Println("drops", drops)
//	}
