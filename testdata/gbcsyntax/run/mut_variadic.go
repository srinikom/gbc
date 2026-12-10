//go:build gbc

package main

// A ...mut[any] parameter (docs/design/0076-database-sql.md decision 1
// (A), Scan destinations): each argument is an exclusive borrow lent for
// the call; the callee reborrows one element at a time, type-switches it
// and writes through it (integers, a string, a slice, a struct with a
// destructor, and an any variable, which is lent itself (case *any): a
// nil one gets a value and one holding a Rec has it replaced and
// dropped), and a second ...mut[any] function forwards the list with
// scan(dest...). Writes stop at the first error (earlier destinations
// stay written) and at a panic; Tag counts destructions on every path:
// the old Rec values replaced through the list, the arguments' temporary
// arrays (which own nothing), and the destinations at the end of their
// scope. The equivalent Go program is at the end; its go run output is
// the golden.

import (
	"errors"
	"fmt"
	"sync/atomic"
)

var drops atomic.Int64

type Tag struct{ name string }

func (t mut[Tag]) Drop() {
	drops.Add(1)
	fmt.Println("drop", t.name)
}

type Rec struct {
	ID  int
	tag Tag
}

// set writes the i-th column into v: the destination's type picks the
// conversion, as database/sql's convertAssign does.
func set(v mut[any], i int) error {
	switch d := v.(type) {
	case int64:
		*d = int64(100 + i)
	case int:
		if i == 7 {
			panic("column 7")
		}
		*d += i
	case string:
		*d = fmt.Sprintf("col%d", i)
	case []int:
		*d = append(*d, i, i*i)
	case Rec:
		*d = Rec{ID: i, tag: Tag{fmt.Sprintf("rec%d", i)}}
	case *any:
		// an any variable lent itself: the new value replaces the old
		// one, which is dropped
		*d = Rec{ID: i, tag: Tag{fmt.Sprintf("any%d", i)}}
	default:
		return fmt.Errorf("column %d: unsupported destination", i)
	}
	return nil
}

func scan(dest ...mut[any]) error {
	for i := range dest {
		if err := set(dest[i], i); err != nil {
			return err
		}
	}
	return nil
}

// scanFrom forwards its destinations, as Row.Scan forwards to Rows.Scan.
func scanFrom(skip int, dest ...mut[any]) error {
	if len(dest) < skip {
		return errors.New("too few destinations")
	}
	fmt.Println("forwarding", len(dest))
	return scan(dest...)
}

func recovering(f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	f()
}

type Pair struct {
	A int64
	B string
}

func main() {
	func() {
		var n int64
		var s string
		var xs []int
		r := Rec{tag: Tag{"zero"}}
		var p Pair
		var v any
		var w any = Rec{tag: Tag{"w0"}}
		err := scan(mut(n), mut(s), mut(xs), mut(r), mut(p.A), mut(p.B), mut(v), mut(w))
		fmt.Println(err, n, s, xs, r.ID, r.tag.name, p, v, w)
		err = scanFrom(2, mut(xs), mut(n))
		fmt.Println(err, n, xs)
		fmt.Println(scan(), scanFrom(1))
	}()
	fmt.Println("drops", drops.Load())
	func() {
		// the first error: earlier destinations stay written
		var a, b int64
		var f float64
		r := Rec{tag: Tag{"kept"}}
		err := scan(mut(a), mut(b), mut(f), mut(r))
		fmt.Println(err, a, b, f, r.ID, r.tag.name)
	}()
	fmt.Println("drops", drops.Load())
	recovering(func() {
		var a int64
		var s string
		r := Rec{tag: Tag{"before"}}
		var i1, i2, i3, i4, i5 int
		defer func() { fmt.Println("unwound", a, s, r.ID, r.tag.name, i1, i2, i3, i4, i5) }()
		scan(mut(a), mut(s), mut(r), mut(i1), mut(i2), mut(i3), mut(i4), mut(i5))
		fmt.Println("not reached")
	})
	fmt.Println("drops", drops.Load())
}

// The equivalent Go program (go run prints the golden):
//
//	package main
//
//	import (
//		"errors"
//		"fmt"
//		"sync/atomic"
//	)
//
//	var drops atomic.Int64
//
//	type Tag struct{ name string }
//
//	func (t *Tag) Drop() {
//		drops.Add(1)
//		fmt.Println("drop", t.name)
//	}
//
//	type Rec struct {
//		ID  int
//		tag Tag
//	}
//
//	func set(v any, i int) error {
//		switch d := v.(type) {
//		case *int64:
//			*d = int64(100 + i)
//		case *int:
//			if i == 7 {
//				panic("column 7")
//			}
//			*d += i
//		case *string:
//			*d = fmt.Sprintf("col%d", i)
//		case *[]int:
//			*d = append(*d, i, i*i)
//		case *Rec:
//			d.tag.Drop()
//			*d = Rec{ID: i, tag: Tag{fmt.Sprintf("rec%d", i)}}
//		case *any:
//			if old, ok := (*d).(Rec); ok {
//				old.tag.Drop()
//			}
//			*d = Rec{ID: i, tag: Tag{fmt.Sprintf("any%d", i)}}
//		default:
//			return fmt.Errorf("column %d: unsupported destination", i)
//		}
//		return nil
//	}
//
//	func scan(dest ...any) error {
//		for i := range dest {
//			if err := set(dest[i], i); err != nil {
//				return err
//			}
//		}
//		return nil
//	}
//
//	func scanFrom(skip int, dest ...any) error {
//		if len(dest) < skip {
//			return errors.New("too few destinations")
//		}
//		fmt.Println("forwarding", len(dest))
//		return scan(dest...)
//	}
//
//	func recovering(f func()) {
//		defer func() {
//			if r := recover(); r != nil {
//				fmt.Println("recovered:", r)
//			}
//		}()
//		f()
//	}
//
//	type Pair struct {
//		A int64
//		B string
//	}
//
//	func main() {
//		func() {
//			var n int64
//			var s string
//			var xs []int
//			r := Rec{tag: Tag{"zero"}}
//			defer func() { r.tag.Drop() }()
//			var p Pair
//			var v any
//			var w any = Rec{tag: Tag{"w0"}}
//			defer func() { t := v.(Rec).tag; t.Drop() }()
//			defer func() { t := w.(Rec).tag; t.Drop() }()
//			err := scan(&n, &s, &xs, &r, &p.A, &p.B, &v, &w)
//			fmt.Println(err, n, s, xs, r.ID, r.tag.name, p, v, w)
//			err = scanFrom(2, &xs, &n)
//			fmt.Println(err, n, xs)
//			fmt.Println(scan(), scanFrom(1))
//		}()
//		fmt.Println("drops", drops.Load())
//		func() {
//			var a, b int64
//			var f float64
//			r := Rec{tag: Tag{"kept"}}
//			defer func() { r.tag.Drop() }()
//			err := scan(&a, &b, &f, &r)
//			fmt.Println(err, a, b, f, r.ID, r.tag.name)
//		}()
//		fmt.Println("drops", drops.Load())
//		recovering(func() {
//			var a int64
//			var s string
//			r := Rec{tag: Tag{"before"}}
//			var i1, i2, i3, i4, i5 int
//			defer func() { r.tag.Drop() }()
//			defer func() { fmt.Println("unwound", a, s, r.ID, r.tag.name, i1, i2, i3, i4, i5) }()
//			scan(&a, &s, &r, &i1, &i2, &i3, &i4, &i5)
//			fmt.Println("not reached")
//		})
//		fmt.Println("drops", drops.Load())
//	}
