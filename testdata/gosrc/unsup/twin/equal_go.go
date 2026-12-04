//go:build !gbc

package lib

import "reflect"

// Equal reports whether a and b hold the same values. Pinned: GBC would
// infer owned parameters from the conversions to any.
//
//gbc:param a=view b=view
func Equal(a, b []int) bool { return reflect.DeepEqual(a, b) }
