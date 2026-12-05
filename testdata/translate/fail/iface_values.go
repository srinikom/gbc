// Values stored in interfaces (0043 decision 2): GBC calls the ref
// methods of an interface's contents, Go calls only the value methods of
// a T stored by value, so storing a T whose String or Error method has a
// pointer receiver stays rejected.
package main

import "fmt"

type pt struct{ x int }

func (p *pt) String() string { return "pt" }

type code struct{ n int }

func (c *code) Error() string { return "code" }

func show(v any) { fmt.Println(v) }

func main() {
	var c any = pt{1} // CANNOT "pt has a pointer-receiver String method"
	fmt.Println(c)
	show(pt{2})          // CANNOT "pointer-receiver String method"
	vs := []any{code{3}} // CANNOT "code has a pointer-receiver Error method"
	fmt.Println(vs, pt{4}, &pt{5})
}
