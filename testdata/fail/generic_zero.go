package main

// Zero values of a type parameter (docs/design/0072-translator-corpus-
// gaps-4.md decision 9 (B)): make([]T, n) and var z T constrain T with
// zeroable, so a type argument without a zero value (a //gbc:closer
// type has a destructor) is rejected at the call with 0023's wording
// (generic_zero_make.go: make).

import "fmt"

type Conn struct{ name string }

//gbc:closer
func (c *Conn) Close() error {
	fmt.Println("close", c.name)
	return nil
}

func Zero[T any]() T {
	var z T
	return z
}

func main() {
	c := Zero[Conn]() // ERROR type "Conn does not satisfy zeroable (type argument for T of Zero): Conn has no zero value"
	fmt.Println(c.name)
}
