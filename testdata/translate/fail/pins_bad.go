// Pins a parameter's type cannot take (M48 T5): errors at the directive.
package main

import "fmt"

//gbc:param n=ref // CANNOT "//gbc:param n=ref: n (int) is passed by value in GBC; only own applies"
func Twice(n int) int { return 2 * n }

//gbc:param xs=ref // CANNOT "//gbc:param xs=ref: xs is a slice: pin view or mutview (or own)"
func Len(xs []int) int { return len(xs) }

//gbc:param m=view // CANNOT "//gbc:param m=view: m is not a slice: view and mutview apply to slices"
func Size(m map[string]int) int { return len(m) }

//gbc:param s=ref // CANNOT "Apply is used as a function value, so its parameters keep Go's modes"
func Apply(s []string) int { return len(s) }

func main() {
	f := Apply
	fmt.Println(Twice(2), Len([]int{1}), Size(map[string]int{}), f([]string{"a"}))
}
