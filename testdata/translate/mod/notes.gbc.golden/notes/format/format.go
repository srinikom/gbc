// Package format is imported by notes (a chain of local packages:
// main -> notes -> notes/format).
package format

import "strings"

// Indent prefixes every line of s with n spaces.
func Indent(s ref[string], n int) string {
	pad := strings.Repeat(&" ", n)
	lines := strings.Split(s, &"\n")
	for i := range lines {
		lines[i] = pad + lines[i]
	}
	return strings.Join(lines[:], &"\n")
}

// Bullet formats one list item.
func Bullet(s ref[string]) string { return "- " + (*s) }
