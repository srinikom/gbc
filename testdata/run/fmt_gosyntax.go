// gocompat
package main

// fmt %#v prints Go syntax (M22, docs/design/0024-go-compat-gaps.md
// decision 4): basic values, strings, structs, nested structs, slices,
// arrays, maps with sorted keys, nil slices and maps, top-level boxes,
// interfaces, generic instances, embedded fields; String methods are not
// used. The output is Go's (nested pointers are left to fmt_gosyntax_gbc).

import (
	"errors"
	"fmt"
)

type P struct {
	X int
	S string
}

type Inner struct{ N []int }

type Outer struct {
	Name  string
	In    Inner
	Tags  map[string]int
	Arr   [2]bool
	Err   error
	Any   any
	Bytes []byte
	U     uint8
	F     float64
}

type Pair[A any, B any] struct {
	First  A
	Second B
}

type Base struct{ ID int }

type Emb struct {
	Base
	Note string
}

type Shape interface{ Area() int }

type Sq struct{ N int }

func (s Sq) Area() int { return s.N * s.N }

type Named struct{ V int }

func (n Named) String() string { return "named!" }

type Celsius float64

func main() {
	fmt.Printf("%#v %#v %#v %#v %#v\n", 42, -7, "hi\n", true, 2.5)
	fmt.Printf("%#v %#v %#v %#v\n", uint8(31), uint(255), 'x', Celsius(36.6))
	p := P{1, "a"}
	fmt.Printf("%#v\n", p)
	fmt.Printf("%#v\n", &P{2, "b"})
	var np *P
	fmt.Printf("%#v\n", np)
	o := Outer{Name: "o", In: Inner{[]int{1, 2}}, Tags: map[string]int{"b": 2, "a": 1}, Arr: [2]bool{true, false}, Bytes: []byte("hi"), U: 200, F: 1e21}
	fmt.Printf("%#v\n", o)
	o2 := Outer{Any: 5}
	fmt.Printf("%#v\n", o2)
	var e error = errors.New("boom")
	fmt.Printf("%#v\n", e) // top level: &errors.errorString{s:"boom"}
	fmt.Printf("%#v %#v %#v\n", []int{1, 2, 3}, [3]string{"a", "b", "c"}, map[int]bool{3: true, 1: false})
	var ns []int
	var nm map[string]int
	fmt.Printf("%#v %#v\n", ns, nm)
	fmt.Printf("%#v %#v\n", []byte("ok"), [2]byte{1, 2})
	fmt.Printf("%#v\n", Pair[int, string]{1, "one"})
	fmt.Printf("%#v\n", Pair[P, []string]{P{3, "c"}, []string{"x"}})
	fmt.Printf("%#v\n", Emb{Base{7}, "n"})
	var sh Shape = &Sq{3}
	var a any = "str"
	var a2 any = 3.5
	var nilAny any
	fmt.Printf("%#v %#v %#v %#v\n", sh, a, a2, nilAny)
	fmt.Printf("%#v %v %s\n", Named{1}, Named{2}, Named{3})
	fmt.Printf("[%#v][%+#v]\n", struct{ A, B int }{1, 2}, P{4, "d"})
	fmt.Printf("%#v\n", []any{1, "a", nil, uint16(9)})
	fmt.Printf("%#v\n", map[string][]int{"k": {1}, "j": nil})
	f := "%#v|%#v|%#v\n"
	fmt.Printf(f, p, []int{9}, map[string]P{"z": {6, "f"}})
	s := fmt.Sprintf("%#v", Inner{nil})
	fmt.Println(s, len(s))
}
