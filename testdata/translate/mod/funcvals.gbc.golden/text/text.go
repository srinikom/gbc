// Package text exports functions that main uses as function values: they
// keep Go's owned parameter modes so their GBC signatures match the func
// type (0029, 0031 decision 1).
package text

import "strings"

func Shout(s string) string { return strings.ToUpper(&s) + "!" }

func Whisper(s string) string { return strings.ToLower(&s) + "..." }

// Twice is called directly, never used as a value: it borrows.
func Twice(s ref[string]) string { return (*s) + (*s) }

// Apply calls f on each element.
func Apply(xs view[string], f func(string) string) []string {
	var out []string
	for _i := range xs {
		x := clone(xs[_i])
		out = append(out, f(x))
	}
	return out
}
