// gocompat
// Regression (found during M71 T3): fmt's per-type formatters were named
// by the C representation, so a named string type with an Error or String
// method shared its formatter with string: after a type switch printed a
// myErr, printing a plain string (and a []string, a map of them) went
// through myErr.Error.
package main

import "fmt"

type myErr string

func (e myErr) Error() string { return "my: " + string(e) }

type label int

func (l label) String() string { return fmt.Sprintf("L%d", int(l)) }

func show(err error) {
	switch v := err.(type) {
	case myErr:
		fmt.Println("mine", v)
	}
}

func main() {
	show(myErr("x"))
	for _, h := range []string{"07", "08"} {
		fmt.Println(h)
	}
	names := []myErr{"a", "b"}
	for _, n := range names {
		fmt.Println(n)
	}
	fmt.Println(names, []string{"c", "d"})
	ls := []label{1, 2}
	for _, l := range ls {
		fmt.Println(l)
	}
	for _, n := range []int{3, 4} {
		fmt.Println(n)
	}
	fmt.Println(ls, []int{5}, map[string]myErr{"k": "v"}, map[string]string{"k": "v"})
}
