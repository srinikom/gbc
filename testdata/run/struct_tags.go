// gocompat
// Struct tags (docs/design/0038-type-descriptors.md decision 1, M42 T1):
// accepted with Go's syntax (raw and interpreted literals, embedded
// fields), part of struct type identity; struct types that differ only
// in their tags convert to each other, as in Go.
package main

import "fmt"

type Point struct {
	X int `json:"x" xml:"x,attr"`
	Y int "json:\"y,omitempty\""
}

type Named struct {
	Point `json:"point"`
	Name  string `json:"name"`
	note  string
}

type plain struct {
	X int
	Y int
}

func main() {
	p := Point{1, 2}
	q := plain(p) // tags are ignored in conversions
	n := Named{Point: Point{3, 4}, Name: "n", note: "private"}
	fmt.Println(p, q, n.X, n.Name, n.note)
	anon := struct {
		A string `json:"a"`
	}{"tagged"}
	var same struct {
		A string `json:"a"`
	} = anon // identical types: same tags
	fmt.Printf("%v %+v %T\n", same, anon, p)
	r := Point(q)
	fmt.Println(r.X+r.Y, len(fmt.Sprint(n)))
}
