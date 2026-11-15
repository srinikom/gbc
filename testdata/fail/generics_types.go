package main

import "fmt"

// Generics: constraint, instantiation and inference errors
// (docs/design/0023-generics.md).

type Number interface{ ~int | ~float64 }

type Shower interface{ Show() string }

type Res struct{ n int }

func (r mut[Res]) Drop() { fmt.Println("drop", r.n) }

type Pt struct{ x int }

func (p ref[Pt]) Show() string { return "pt" }

func Sum[T Number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func Eq[T any](a, b T) bool { return a == b } // ERROR type "operator == not defined on a (type T)"

func Add[T any](a, b T) T { return a + b } // ERROR type "operator + not defined on a (type T)"

func Len[T any](x T) int { return len(x) } // ERROR type "invalid argument"

func Call[T Shower](x T) string { return x.Name() } // ERROR type "x.Name undefined"

func Neg[T Number](x T) T { return -x }

func Strs[T ~string](x T) int { return len(x) }

func ShowAll[T Shower](xs []T) {
	for i := range xs {
		fmt.Println(xs[i].Show())
	}
}

func Keep[T copyable](x T) (T, T) { return x, x }

func Zero[T any]() T {
	var z T
	return z
}

func Id[T any](x T) T { return x }

func NeedsNum[T Number](x T) T { return x }

func Fwd[T any](x T) T { return NeedsNum(x) } // ERROR type "T does not satisfy Number"

func Both[T any, a lifetime](x ref[T, a]) {} // ERROR unsupported "both type parameters and lifetime parameters"

func SelfRef[T interface{ Get() T }](x T) {} // ERROR unsupported "constraints that refer to type parameters"

type Box[T any] struct{ v T }


type Elems interface{ int | string }

type Mixed interface {
	~int
	String() string
}

func Each[T any](xs []T, f func(T)) {
	for _, x := range xs { // ERROR move "cannot copy element of non-copyable type T"
		f(x)
	}
}

func Keys[K comparable, V any](m map[K]V) []K {
	var out []K
	for k := range m {
		out = append(out, k) // ERROR type "cannot use k (type ref[K])"
	}
	return out
}

func main() {
	var n Number // ERROR type "cannot use Number as a type"
	var e Elems  // ERROR type "cannot use Elems as a type"
	var c comparable // ERROR type "cannot use comparable as a type"
	_ = Sum([]string{"a"}) // ERROR type "string does not satisfy Number"
	_ = Keep(Res{1})       // ERROR type "Res is not implicitly copyable"
	ShowAll([]Pt{{1}})
	ShowAll([]int{1}) // ERROR type "missing method Show"
	x := 1
	_ = Id(&x)     // ERROR type "type arguments must be owned types"
	_ = Zero()     // ERROR type "cannot infer T"
	f := Id[int]   // ERROR unsupported "generic function Id can only be called"
	g := Id        // ERROR unsupported "generic function Id can only be called"
	var b Box      // ERROR type "cannot use generic type Box without instantiation"
	_ = Id[int, int](1) // ERROR type "got 2 type arguments but Id has 1 type parameters"
	_ = Id[string](1)   // ERROR type "cannot use 1"
	_ = Neg[uint](1)    // ERROR type "uint does not satisfy Number"
	_ = Strs("s")
	var bb Box[ref[int]] // ERROR type "type arguments must be owned types"
	_ = Box[int, int]{}  // ERROR type "got 2 type arguments but Box has 1"
	_ = Id(1, 2)         // ERROR type "too many arguments"
	_, _, _, _, _, _ = n, e, c, f, g, b
	_ = bb
	var m Mixed // ERROR type "cannot use Mixed as a type"
	_ = m
}
