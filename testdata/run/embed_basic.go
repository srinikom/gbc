// gocompat
package main

// Embedded basic types (M22, docs/design/0024-go-compat-gaps.md decision
// 5): the field is named after the type (t.int, T{int: 3}), promotes
// nothing and is owned like an ordinary field.

import "fmt"

type T struct {
	int
	string
	name string
}

type Boxed struct {
	*int
	bool
	float64
	byte
	rune
}

type Celsius float64

type W struct {
	Celsius
	uint8
}

type Outer struct {
	T
	n int
}

func main() {
	t := T{int: 3, string: "s", name: "x"}
	t.int++
	t.string += "!"
	fmt.Println(t.int, t.string, t.name)
	fmt.Printf("%v %+v %#v\n", t, t, t)

	t.int *= 2
	p := &t.int // borrow the field
	q := &t.string
	fmt.Println(*p, *q, len(*q))

	s := t.string // moved out of t (Go copies)
	fmt.Println(s, len(s))

	b := Boxed{int: new(int), bool: true, float64: 1.5, byte: 'a', rune: 'é'}
	*b.int += 6
	fmt.Println(*b.int, b.bool, b.float64, b.byte, b.rune)

	w := W{Celsius: 36.6, uint8: 7}
	w.uint8 <<= 1
	fmt.Printf("%v %+v\n", w, w)

	o := Outer{T{int: 1, string: "in"}, 2}
	o.T.int += 40
	fmt.Println(o.int, o.T.string, o.n) // promoted through T: o.int is o.T.int

	ts := []T{{1, "a", "x"}, {int: 2}}
	for i := range ts {
		fmt.Println(ts[i].int, ts[i].string == "")
	}
	u := T{5, "five", "n"}
	v := u // moves u (Go copies); u is not used again
	fmt.Println(v.int, v.string)
}
