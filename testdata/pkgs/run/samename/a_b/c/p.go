// Package p (example.com/samename/a_b/c): see a/b_c.
package p

// T has two fields here, one in a/b_c.
type T struct{ N, M int }

// Get is a method of the same name in both packages.
func (t T) Get() int { return t.N * t.M }

// New is a function of the same name in both packages.
func New(n int) T { return T{N: n, M: 10} }

// Count is a variable of the same name in both packages.
var Count = 4
