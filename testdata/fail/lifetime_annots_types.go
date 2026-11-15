package main

// Type errors for lifetime annotations (docs/design/0008-lifetimes.md).

type NotStruct[a lifetime] int // ERROR unsupported "lifetime parameters are only supported on struct types"

type U[a lifetime] struct{ r ref[int, a] }

type Plain struct{ n int }

type Elided[a lifetime] struct {
	r ref[int] // ERROR type "reference field of Elided must name one of its lifetimes (e.g. ref[int, a])"
}

type Undeclared[a lifetime] struct {
	r ref[int, b] // ERROR type "undefined lifetime b"
}

type FuncField[a lifetime] struct {
	f func() // ERROR unsupported "func values cannot be stored in struct fields"
}

type NestedElided[a lifetime] struct {
	u U // ERROR type "field of borrowing type U must name its lifetimes (e.g. U[a])"
}

type TwoLevels[a lifetime] struct {
	u ref[U[a], a] // ERROR unsupported "reference field cannot point to U[a], which itself holds references"
}

type NoParams struct {
	u U[a] // ERROR type "undefined lifetime a"
}

func arity(u U[a, a]) {} // ERROR type "U has 1 lifetime parameter(s), got 2"

func notBorrowing(p Plain[a]) {} // ERROR type "Plain has no lifetime parameters"

func dup[a lifetime, a lifetime](x ref[int, a]) {} // ERROR type "lifetime a redeclared"

func mixed[T any, a lifetime](x ref[T, a]) {} // ERROR unsupported "both type parameters and lifetime parameters"

func tooMany[a lifetime](x ref[int, a, a]) {} // ERROR type "ref takes a type and an optional lifetime"

func named[a lifetime](x ref[int, a]) ref[int, a] { return x }

func (u ref[U[a]]) Set(x ref[int, a]) {}

type Setter interface{ Set(ref[int]) }

func (u ref[U[a]]) Len() int { return 1 }

type Lener interface{ Len() int }

func main() {
	var f func(ref[int, a]) ref[int] // ERROR unsupported "lifetimes cannot be named in function types"
	g := named                       // ERROR unsupported "function named names lifetimes in its signature"
	var s []U                        // ERROR unsupported "cannot be stored in a slice or array"
	var m map[int]U                  // ERROR unsupported "cannot be stored in a map"
	var b *U                         // ERROR unsupported "cannot be stored in a box"
	x := 1
	u := U{r: &x}
	h := u.Set              // ERROR unsupported "method U.Set names lifetimes in its parameters"
	k := &u.Len             // ERROR lifetime "owning method value &u.Len cannot hold a receiver of borrowing type"
	c := &func() { _ = u }  // ERROR lifetime "owning closure cannot capture u (type U)"
	var st ref[Setter] = &u // ERROR type "method Set names lifetimes in its parameters"
	var ln ref[Lener] = &u  // ok: Len has no lifetime parameters
	lo, hi := split(x, 1)   // ERROR type "split needs a view or mutview"
	xs := []int{1}
	l2, h2 := split(xs[:], "a") // ERROR type "split index \"a\" (type untyped string) must be an integer"
	cl := clone(u)              // ERROR type "clone"
	_, _, _, _, _, _, _, _, _, _ = f, g, s, m, b, h, k, c, st, ln
	_, _, _, _, _ = lo, hi, l2, h2, cl
}
