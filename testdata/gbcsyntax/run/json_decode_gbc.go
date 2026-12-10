//go:build gbc

package main

// json.Unmarshal writes only into the value it was lent mutably
// (docs/design/0038-type-descriptors.md, amendment A3; M42 T5): it never
// writes through or replaces a reference, creates a value only when its
// zero value is all zero bytes (no user Drop). An any variable is lent
// itself (docs/design/0076-database-sql.md decision 1 (A)): a nil one
// gets the decoded value, one holding a value has it replaced, and one
// holding a pointer to a struct is decoded through it, as in Go.

import (
	"encoding/json"
	"fmt"
)

type Res struct {
	N int
}

func (r mut[Res]) Drop() { fmt.Println("drop Res", r.N) }

type Holder struct {
	Name string
	Res  Res
	Box  *Res
	List []Res
}

type View[a lifetime] struct {
	Name string
	R    ref[int, a]
}

func main() {
	// an existing value with a Drop is decoded in place
	h := Holder{Name: "h", Res: Res{N: 1}, Box: &Res{N: 2}}
	err := json.Unmarshal([]byte(`{"Name": "x", "Res": {"N": 10}, "Box": {"N": 20}}`)[:], mut[any](mut(h)))
	fmt.Println(err, h.Name, h.Res.N, h.Box.N)

	// but not created: a nil box, new slice elements
	h2 := Holder{Res: Res{N: 0}}
	err = json.Unmarshal([]byte(`{"Box": {"N": 3}, "List": [{"N": 4}], "Name": "y"}`)[:], mut[any](mut(h2)))
	fmt.Println(err)
	fmt.Println(h2.Name, h2.Box == nil, len(h2.List))

	// a reference is never written through or replaced
	n := 5
	v := View{R: &n}
	err = json.Unmarshal([]byte(`{"Name": "v", "R": 7}`)[:], mut[any](mut(v)))
	fmt.Println(err)
	fmt.Println(v.Name, *v.R, n)

	// an any variable is lent itself
	var a any
	err = json.Unmarshal([]byte(`[1]`)[:], mut(a))
	fmt.Println(err, a)
	a = Res{N: 30}
	err = json.Unmarshal([]byte(`{"N": 31}`)[:], mut(a))
	fmt.Println(err, a)
	var b any = &Res{N: 40}
	err = json.Unmarshal([]byte(`{"N": 41}`)[:], mut(b))
	fmt.Println(err, b)
	err = json.Unmarshal([]byte(`null`)[:], mut(b))
	fmt.Println(err, b)
}
