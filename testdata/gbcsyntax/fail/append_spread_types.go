//go:build gbc

package main

// append(dst, src...) copies Copy elements (docs/design/0014-stdlib.md).

func f(xs ...int) {} // ok since M17

func g(xs []int) {}

func main() {
	a := []int{1}
	ss := []string{"a"}
	ss = append(ss, ss...) // ERROR move "but string is not copyable; append them one at a time"
	var arr [2]int
	a = append(a, arr...)  // ERROR type "cannot use array arr with ...: use arr[:]"
	a = append(a, 1, a...) // ERROR type "can only use ... with final argument in list"
	a = append(a, "s"...)  // ERROR type "cannot use \"s\" (type string) as []int value with ..."
	f(a...)                // ok since M17
	g(a...)                // ERROR type "cannot use ... in call to non-variadic g"
}
