//go:build !gbc

package expvar

// Go's spelling of var_gbc.go, which GBC compiles instead: GBC's Var is
// cloneable (0039), which Go cannot say.

// Var is an abstract type for all exported variables.
type Var interface {
	// String returns a valid JSON value for the variable.
	// Types with String methods that do not return valid JSON
	// (such as time.Time) must not be used as a Var.
	String() string
}

func clone(v Var) Var { return v }
