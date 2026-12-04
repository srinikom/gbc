//go:build gbc

package main

// clear and new(expr) (docs/design/0033-go-language-gaps.md decisions 3
// and 5): clear borrows the map or slice exclusively and needs zero
// values for slice elements.

type Res struct{ name string }

func (r mut[Res]) Drop() {}

func clears(rs []Res, m map[string]int, n int) {
	clear(mut(rs))      // ERROR type "cannot clear the elements: element type Res has no zero value"
	clear(m)            // ERROR mutability "clear needs a mutable borrow of the map or slice: clear(mut(m))"
	clear(&m)           // ERROR mutability "clear needs a mutable borrow of the map or slice: clear(mut(m))"
	clear(n)            // ERROR type "invalid argument: n (type int) must be a map or slice"
	clear(mut(rs), nil) // ERROR type "wrong number of arguments to clear (have 2)"
}

func news(r ref[int]) {
	_ = new(r) // ERROR unsupported "cannot be stored in a box"
}

func main() {}
