// Package shapes declares an interface whose mutating method is
// implemented in another package (main): //gbc:mut makes the method mut
// in shapes (0040 review Q5; without it, main's mutating Scale methods
// are errors).
package shapes

import "fmt"

type Scaler interface {
	//gbc:mut
	Scale(k int)
	Area() int
	Name() string
}

// Grow scales every shape and reports the areas.
func Grow(xs []Scaler, k int) []string {
	var out []string
	for _, s := range xs {
		s.Scale(k)
		out = append(out, fmt.Sprintf("%s=%d", s.Name(), s.Area()))
	}
	return out
}

// Total sums the areas without changing the shapes.
func Total(xs []Scaler) int {
	t := 0
	for _, s := range xs {
		t += s.Area()
	}
	return t
}
