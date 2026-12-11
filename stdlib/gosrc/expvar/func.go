//go:build !gbc

package expvar

import "encoding/json"

// Go's spelling of func_gbc.go, which GBC compiles instead: GBC's Func
// is a static function value (func(static) any), which Go cannot say.

// Func implements [Var] by calling the function
// and formatting the returned value using JSON.
type Func func() any

func (f Func) Value() any {
	g := f // a copy, as GBC's static value is: calling it uses no receiver state
	return g()
}

func (f Func) String() string {
	g := f
	v, _ := json.Marshal(g())
	return string(v)
}
