//go:build gbc

package main

// An arc handle shares its value: it implements no interface with a
// mutating method, and none of whose methods its value lacks or takes
// mutably (M99 T10).

type Counter interface {
	Inc(mut)
}

type Reader interface {
	Get() int
}

type C struct{ n int }

func (c mut[C]) Inc()     { c.n++ }
func (c mut[C]) Get() int { return c.n }

func main() {
	h := arc(C{})
	var a Counter = clone(h) // ERROR type "method Inc is mutating in Counter, and arc[C] only shares its value"
	var b Reader = h         // ERROR type "method Get has receiver mut[C], and arc[C] only shares its value"
	_, _ = a, b
}
