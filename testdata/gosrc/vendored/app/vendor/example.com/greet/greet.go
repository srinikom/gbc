// Package greet is a vendored copy (testdata/gosrc/vendored, M50 T2).
package greet

import (
	"strings"

	"example.com/greet/words"
)

// Book collects names.
type Book struct {
	names []string
}

// Add records a name, capitalised.
func (b *Book) Add(name string) { b.names = append(b.names, words.Title(name)) }

// Hello greets every name.
func (b *Book) Hello() string { return "hello, " + strings.Join(b.names, " and ") }

// Count counts the names longer than three letters.
func Count(names []string) int {
	n := 0
	for _, s := range names {
		if len(s) > 3 {
			n++
		}
	}
	return n
}
