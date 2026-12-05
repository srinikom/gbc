// gocompat
// Values stored in interfaces print as Go prints them: a value stored
// as T prints {...} and %T names T, one stored as *T prints &{...}
// (docs/design/0043-translator-corpus-gaps.md decision 2).
package main

import (
	"errors"
	"fmt"
)

type point struct{ X, Y int }

type shape interface{ area() int }

type rect struct{ W, H int }

func (r rect) area() int { return r.W * r.H }

type sq struct{ S int }

func (s *sq) area() int { return s.S * s.S }

// a pointer-receiver String: used for a stored pointer (a stored value
// is rejected: testdata/translate/fail/iface_values.go)
type named struct{ N string }

func (n *named) String() string { return "named:" + n.N }

// a value-receiver String: used for both
type label struct{ L string }

func (l label) String() string { return "label:" + l.L }

type codeErr struct{ Code int }

func (e codeErr) Error() string { return fmt.Sprintf("code %d", e.Code) }

func logf(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}

func describe(v any) string {
	return fmt.Sprintf("%v|%+v|%T", v, v, v)
}

type holder struct {
	V any
	S shape
}

func main() {
	var a any = point{1, 2}
	var b any = &point{3, 4}
	fmt.Println(a, b)
	fmt.Printf("%v %+v %#v %T\n", a, a, a, a)
	fmt.Printf("%v %+v %T\n", b, b, b)
	fmt.Print(a, " ", b, "\n")
	fmt.Println(fmt.Sprint(a), fmt.Sprintf("%v|%6v", a, 1))

	// the same type stored as T and as *T
	shapes := []shape{rect{2, 3}, &rect{4, 5}, &sq{3}}
	for _, s := range shapes {
		fmt.Printf("%v %T %d\n", s, s, s.area())
	}
	fmt.Println(shapes[0], shapes[1])

	// composites: arrays, slices, maps
	vals := []any{[2]int{1, 2}, []string{"x", "y"}, map[string]int{"k": 1}, point{5, 6}, 7, "s"}
	fmt.Println(vals...)
	fmt.Println(vals)
	fmt.Println(logf("%v and %+v %v", point{5, 6}, point{8, 9}, []any{rect{1, 2}}))
	fmt.Println(describe(point{1, 1}), describe(&point{2, 2}), describe([]int{3}))

	// interface values inside a struct
	h := holder{V: point{0, 1}, S: rect{1, 1}}
	fmt.Printf("%v %+v\n", h, h)

	// String and Error methods follow Go's method sets
	var n2 any = &named{"p"}
	var l1 any = label{"v"}
	fmt.Println(n2, l1, named{"d"})
	var err error = codeErr{7}
	fmt.Println(err)
	fmt.Printf("%v %s %+v %T\n", err, err, err, err)
	wrapped := fmt.Errorf("wrap: %w", err)
	fmt.Println(wrapped)
	var ce codeErr
	if errors.As(wrapped, &ce) {
		fmt.Println("as", ce.Code)
	}

	// an interface converted to another keeps what it holds
	var s shape = rect{6, 7}
	var any2 any = s
	fmt.Printf("%v %T\n", any2, any2)
	if r, ok := any2.(rect); ok {
		fmt.Println("rect", r.W)
	}
	switch v := any2.(type) {
	case shape:
		fmt.Println("shape", v.area())
	}
}
