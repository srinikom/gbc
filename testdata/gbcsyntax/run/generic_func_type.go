//go:build gbc

package main

// Type inference through a generic defined function type (docs/design/
// 0072-translator-corpus-gaps-4.md decision 7e): T comes from an owning
// closure variable, an &func literal or a named function.

import "fmt"

type Op[T any] *func() (T, error)

func Run[T any](o Op[T]) (T, error) { return o() }

func ten() (int, error) { return 10, nil }

func main() {
	k := 3
	f := &func() (int, error) { return k, nil }
	fmt.Println(Run(f))
	fmt.Println(Run(&func() (bool, error) { return true, nil }))
	fmt.Println(Run(ten))
}
