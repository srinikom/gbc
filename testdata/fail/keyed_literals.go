package main

// Keyed array and slice literals (docs/design/0033-go-language-gaps.md
// decision 2): gaps need a zero value. Go's index rules, which go/types
// enforces for Go input: gbcsyntax/fail/keyed_literals_gbc.go.

// element types without a zero value cannot leave gaps: a struct with a
// destructor, an unconstrained type parameter
type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() {}

func gaps() {
	rs := [3]Res{1: {"b"}}            // ERROR type "element type Res has no zero value; give every index"
	more := []Res{2: {"c"}, 0: {"a"}} // ERROR type "element type Res has no zero value; give every index"
	all := [2]Res{1: {"b"}, 0: {"a"}} // every index given: accepted
	_, _, _ = rs, more, all
}

func generic[T any](x T) []T {
	return []T{1: x} // ERROR type "element type T has no zero value; give every index"
}

func main() {
	generic(1)
}
