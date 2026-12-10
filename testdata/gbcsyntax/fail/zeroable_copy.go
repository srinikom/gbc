//go:build gbc

package main

// zeroable (docs/design/0072-translator-corpus-gaps-4.md decision 9
// (B)) gives a type parameter a zero value, not copies.

import "fmt"

func Dup[T zeroable](x T) (T, T) {
	return x, x // ERROR move "use of moved value: x"
}

func main() {
	a, b := Dup(1)
	fmt.Println(a, b)
}
