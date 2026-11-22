// gocompat
package main

// new(expr) (Go 1.26; docs/design/0033-go-language-gaps.md decision 3):
// a box initialized with the value, which moves in; an untyped constant
// takes its default type.

import "fmt"

type pt struct{ x, y int }

func label(n int) string { return fmt.Sprint("label", n) }

func main() {
	p := new(42)
	*p++
	fmt.Println(*p)
	q := new(pt{1, 2})
	q.x = 5
	fmt.Println(*q, q.y)
	f := new(1.5)
	fmt.Printf("%T %v\n", f, *f)
	s := new(label(7))
	fmt.Println(*s, len(*s))
	x := 7
	n := new(x)
	*n = 8
	fmt.Println(x, *n)
	t := new(int)
	fmt.Println(*t)
}
