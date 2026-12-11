//go:build gbc

package expvar

import "encoding/json"

// Func implements [Var] by calling the function
// and formatting the returned value using JSON.
//
// GBC (M81 T6, docs/design/0081-image.md "Amends 0013 and 0048"): Func
// is a static function value (func(static) any): a named function or a
// function literal that captures nothing, a code pointer with no
// environment, so a Func is Copy, Send and Sync and can be published and
// called from the goroutine serving /debug/vars. A literal with
// captures is rejected where it is converted to Func.
type Func func(static) any

func (f Func) Value() any {
	return f()
}

func (f Func) String() string {
	x := f()
	v, _ := json.Marshal(&x)
	return string(v)
}
