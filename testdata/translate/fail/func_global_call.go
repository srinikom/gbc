// A call of a function value read from a package-level container
// (docs/design/0063-translator-corpus-gaps-2.md decision 5,
// Masterminds/semver's constraintOps[op](v, c), or f := ops[k]; f(x))
// reads the variable: it is rejected only by 0013's rule on function
// types in package-level variables, not as "modified after initialization" (which also kept
// semver's init from becoming the initializer of its other variables).
package main

import "fmt"

func less(a, b int) bool    { return a < b }
func greater(a, b int) bool { return a > b }

var ops = map[string]func(a, b int) bool{ // CANNOT "package-level variable ops has a function type (map[string]*func(int, int) bool): calling a closure needs exclusive access"
	"<": less,
	">": greater,
}

var table = []func(a, b int) bool{less, greater} // CANNOT "package-level variable table has a function type ([]*func(int, int) bool)"

type config struct {
	name string
	cmp  func(a, b int) bool
}

var cfg = config{name: "lt", cmp: less} // CANNOT "package-level variable cfg has a function type (config)"

func check(k string, a, b int) bool {
	f := ops[k]
	return f(a, b) || ops[k](a, b) || table[0](a, b) || cfg.cmp(a, b)
}

func main() {
	fmt.Println(check("<", 1, 2), check(">", 1, 2))
}
