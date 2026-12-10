// Package kv exports aliases (docs/design/0072 decision 6): its
// importers name the targets, which are declared elsewhere.
package kv

import "example.com/aliases/units"

type Celsius = units.Temp       // an alias of another package's type
type List[T any] = units.Vec[T] // a generic alias
type Table = map[string]Celsius // an alias using an alias

// Hottest returns the highest reading of t.
func Hottest(t Table) (string, Celsius) {
	best, hi := "", Celsius(-273)
	for k, v := range t {
		if v > hi || v == hi && k < best {
			best, hi = k, v
		}
	}
	return best, hi
}
