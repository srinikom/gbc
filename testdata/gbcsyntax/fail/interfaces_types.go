//go:build gbc

package main

import "fmt"

// Type errors for interfaces (docs/design/0005-interfaces.md).

type Shape interface {
	Area() float64
	Scale(mut, f float64)
}

type Circle struct{ R float64 }

func (c ref[Circle]) Area() float64   { return c.R }
func (c mut[Circle]) Scale(f float64) { c.R *= f }

type Bad struct{ s string }

func (b Bad) Area() float64        { return 0 }
func (b mut[Bad]) Scale(f float64) {}

type ROnly interface{ Get() int }

type M struct{ n int }

func (m mut[M]) Get() int { return m.n }

type Iter[a lifetime] struct{ s view[int, a] }

type Wrong struct{}

func (w ref[Wrong]) Area() int       { return 0 }
func (w mut[Wrong]) Scale(f float64) {}

type Dup interface {
	A()
	A(x int) // ERROR type "duplicate method A"
}

type Destroy interface {
	Drop() // ERROR type "interfaces cannot declare Drop"
}


func (s ref[Shape]) Extra() {} // ERROR type "methods cannot be declared on interface types"

type PtrI *Shape // ERROR unsupported "pointer to interface type"

func shared(r ref[Shape]) { r.Scale(2) } // ERROR mutability "cannot call mutating method Shape.Scale through a shared reference r"

func noRefResult() interface{ F() ref[int, a] } { return nil } // ERROR unsupported "lifetimes cannot be named in function types"

func main() {
	var s Shape = Circle{1} // ok: boxed implicitly, a value (0043 decision 2)
	xs := []int{1}
	var it any = Iter{xs[:]} // ERROR type "an interface value owns its value, and Iter holds borrowed references"
	var b Shape = &Bad{}    // ERROR type "method Area takes its receiver of non-copyable type Bad by value"
	var ro ROnly = &M{}     // ERROR type "method Get has receiver mut[M] but ROnly declares it shared"
	var w Shape = &Wrong{}  // ERROR type "method Area has signature func() int, want func() float64"
	var miss Shape = &M{}   // ERROR type "M does not implement Shape (missing method Area)"
	c := Circle{1}
	var r ref[Shape] = &c
	var mr mut[Shape] = r          // ERROR mutability "cannot use shared reference r"
	var own Shape = r              // ERROR type "an owned interface value cannot be made from a reference"
	var r2 ref[Shape] = &Circle{2} // ERROR type "creates an owned box, not a borrow"
	if s == b {                    // ERROR unsupported "interface values can only be compared with nil"
	}
	if r == nil { // ERROR type "borrowed interface ref[Shape] is never nil"
	}
	_ = *r              // ERROR type "cannot dereference interface reference r"
	var n int = s       // ERROR type "cannot use s (type Shape) as type int"
	_ = s.(int)         // ERROR type "impossible type assertion: int does not implement Shape"
	_ = c.(Circle)      // ERROR type "c (type Circle) is not an interface"
	_ = s.(ref[Circle]) // ERROR type "cannot assert to reference type"
	m := mut(c)
	var mi mut[Shape] = m
	_, ok := mi.(Circle) // ERROR unsupported "comma-ok type assertion on a mutable interface reference"
	_, ok = s.(Destroy)
	f := Shape.Area                     // ERROR unsupported "method expression"
	defer s.Area()                      // ERROR unsupported "defer of s.Area is not supported"
	var e error = fmt.Errorf("x %w", c) // ERROR type "Circle does not implement error"
	_, _, _, _, _, _, _, _, _ = b, ro, w, miss, mr, own, r2, n, ok
	_, _ = f, e
}
