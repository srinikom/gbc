//go:build gbc

package expvar

// Var is an abstract type for all exported variables.
//
// GBC (M81 T5, docs/design/0080-html-template-expvar-suffixarray.md
// decisions 3 and 4): Var is cloneable (0039), so Get, Map.Get and Do
// hand out another Var of the stored one: for expvar's own variables
// (*Int, *Float, *String, *Map: //gbc:shared arc handles) and other
// handle types the same variable, for other types a copy. String is
// called through shared references (the registry is read by other
// goroutines), so a type whose String changes its receiver is not a
// Var.
type Var interface {
	cloneable
	// String returns a valid JSON value for the variable.
	// Types with String methods that do not return valid JSON
	// (such as time.Time) must not be used as a Var.
	String() string
}
