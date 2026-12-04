//go:build gbc

package lib

type Counter struct{ N int }

func (c mut[Counter]) Inc() { c.N++ }

var Hits Counter
var Names = []string{"a"}
var Index = map[string]int{}
var Boxed = &Counter{}

func Bump() {
	Hits.N++ // ERROR mutability "cannot assign to Hits.N (part of package-level variable Hits): package-level variables are read-only after initialization"
}
