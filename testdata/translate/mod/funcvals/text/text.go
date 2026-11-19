// Package text exports functions that main uses as function values: they
// keep Go's owned parameter modes so their GBC signatures match the func
// type (0029, 0031 decision 1).
package text

import "strings"

func Shout(s string) string { return strings.ToUpper(s) + "!" }

func Whisper(s string) string { return strings.ToLower(s) + "..." }

// Twice is called directly, never used as a value: it borrows.
func Twice(s string) string { return s + s }

// Apply calls f on each element.
func Apply(xs []string, f func(string) string) []string {
	var out []string
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}
