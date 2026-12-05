//go:build gbc

package main

import "fmt"

func has(s ref[string], sub ref[string]) bool { return len(*s) >= len(*sub) }
func pick(a ref[string], b ref[string]) ref[string] { return b }
func name() ref[string] { return &"static name" }
func num(p ref[float64]) float64 { return *p * 2 }

const Max = 7

func main() {
	s := "hello"
	fmt.Println(has(&s, &"he"), *pick(&s, &"lit"), *name(), num(&3), *&Max)
	r := &"init"
	for i := 0; i < 2; i++ {
		r = &"loop"
	}
	var a ref[any] = &"x"
	fmt.Println(*r, a)
}
