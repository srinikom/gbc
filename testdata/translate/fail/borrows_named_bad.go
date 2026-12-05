// //gbc:borrows k v and //gbc:lifetime misuse (M55,
// docs/design/0049-per-field-lifetimes.md decision 7); invalid names:
// borrows_named_args.go.
package main

import "fmt"

type Plain struct {
	s []byte //gbc:lifetime k // CANNOT "//gbc:lifetime k: applies to a field of a struct whose //gbc:borrows names its lifetimes"
}

//gbc:borrows k v
type Unknown struct {
	a []byte //gbc:lifetime k
	b []byte //gbc:lifetime w // CANNOT "//gbc:lifetime w: w is not a lifetime of Unknown (//gbc:borrows k v)"
}

//gbc:borrows k v
type Owning struct {
	a []byte //gbc:lifetime k
	b []byte //gbc:lifetime v
	n int    //gbc:lifetime k // CANNOT "//gbc:lifetime k: the field does not hold borrowed data"
}

//gbc:borrows k v
type Missing struct {
	a []byte //gbc:lifetime k
	b []byte // CANNOT "Missing.b holds borrowed data: name its lifetime with //gbc:lifetime (one of k, v)"
}

//gbc:borrows k v // CANNOT "//gbc:borrows k v: lifetime k is also a parameter of NewClash: rename one" // CANNOT "lifetime v is also a parameter of NewClash"
type Clash struct {
	a []byte //gbc:lifetime k
	b []byte //gbc:lifetime v
}

func NewClash(k, v []byte) *Clash { return &Clash{a: k, b: v} }

func main() {
	x := []byte("x")
	o := Owning{a: x[:], b: x[:], n: 2}
	m := Missing{a: x[:], b: x[:]}
	u := Unknown{a: x[:], b: x[:]}
	c := NewClash(x, x)
	fmt.Println(len(o.a), o.n, len(m.a), len(u.a), len(c.a), len(Plain{}.s))
}
