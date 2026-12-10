// Values stored in interfaces (0043 decision 2, 0072 decision 7n): a T
// stored by value has Go's value method set, so its own pointer-receiver
// String or Error is not called (codegen), but one promoted from an
// embedded field stays rejected.
package main

import "fmt"

type pt struct{ x int }

func (p *pt) String() string { return "pt" }

type code struct{ n int }

func (c *code) Error() string { return "code" }

type outer struct{ pt }

type wrapped struct{ code }

func show(v any) { fmt.Println(v) }

func main() {
	var c any = pt{1}
	fmt.Println(c)
	var o any = outer{pt{1}} // CANNOT "outer has a promoted pointer-receiver String method"
	fmt.Println(o)
	show(outer{pt{2}})                     // CANNOT "promoted pointer-receiver String method"
	vs := []any{code{3}, wrapped{code{3}}} // CANNOT "wrapped has a promoted pointer-receiver Error method"
	fmt.Println(vs, pt{4}, &pt{5})
}
