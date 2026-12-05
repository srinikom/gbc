// Invalid func specs (M58, docs/design/0048-func-type-directives.md
// decision 1): //gbc:param f=SPEC on a parameter that is not a function,
// with the wrong number of positions, or a mode the position's type
// cannot take. Malformed spellings: func_specs_syntax.go.
package main

//gbc:param n=func(ref) // CANNOT "//gbc:param n=func(ref): n (int) is not a function; a func spec applies to parameters of function type"
func notFunc(n int) {}

//gbc:param f=func(ref,ref) // CANNOT "f takes 1 parameter(s), the spec gives 2"
func arity(f func(x *int)) {}

//gbc:param f=func(ref) // CANNOT "x (int) is passed by value in GBC; only _ or own applies"
func onInt(f func(x int)) {}

//gbc:param f=func(view) // CANNOT "x is not a slice: view and mutview apply to slices"
func viewOnPtr(f func(x *int)) {}

//gbc:param f=func(ref) // CANNOT "xs is a slice: use view or mutview (or _)"
func refOnSlice(f func(xs []int)) {}

//gbc:param f=func(_,ref) // CANNOT "rest is variadic; only _ applies"
func variadic(f func(a *int, rest ...int)) {}

//gbc:param f=func(_)ref // CANNOT "the result (int) is passed by value in GBC; only _ or own applies"
func result(f func(x *int) int) {}

//gbc:param f=func(_)(_,_) // CANNOT "f has 1 result(s), the spec gives 2"
func results(f func(x *int) int) {}

//gbc:param f=func(mut) // CANNOT "byValue is used as a function value, so its parameters keep Go's modes"
func byValue(f func(x *int)) {}

var hook = byValue

func main() {
	notFunc(1)
	arity(nil)
	onInt(nil)
	viewOnPtr(nil)
	refOnSlice(nil)
	variadic(nil)
	result(nil)
	results(nil)
	hook(nil)
}
