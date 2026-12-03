// Package p (example.com/samename/a/b_c): its path differs from a_b/c only
// in where the '/' and the '_' are, and both declare the same names.
package p

// T has one field here, two in a_b/c.
type T struct{ N int }

// Get is a method of the same name in both packages.
func (t T) Get() int { return t.N }

// New is a function of the same name in both packages.
func New(n int) T { return T{N: n} }

// Count is a variable of the same name in both packages.
var Count = 3
