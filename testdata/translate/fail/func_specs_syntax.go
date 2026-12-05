// Malformed func specs (M58, docs/design/0048-func-type-directives.md
// decision 1): errors at the directive's line. Specs that do not fit
// the parameter's type: func_specs_bad.go.
package main

//gbc:param f=func(func(ref)bool) // CANNOT "//gbc:param: a func spec cannot describe the parameters of a nested function type yet"
func nested(f func(yield func(*int) bool)) {}

//gbc:param f=func(ref, // CANNOT "//gbc:param: func spec: missing )"
func open(f func(x *int)) {}

//gbc:param f=func(borrow) // CANNOT "//gbc:param: func spec mode \"borrow\": want _, own, ref, mut, view or mutview"
func badMode(f func(x *int)) {}

//gbc:param f=fn(ref) // CANNOT "//gbc:param: mode \"fn(ref)\""
func badWord(f func(x *int)) {}

func main() {
	nested(nil)
	open(nil)
	badMode(nil)
	badWord(nil)
}
