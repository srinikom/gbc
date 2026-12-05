//go:build gbc

package regexp

import "unicode/utf8"

// String slicing copies in GBC, so the matchers decode the text in
// place (at.go has the Go versions).

// decodeAt is utf8.DecodeRuneInString((*s)[i:]) without copying.
func decodeAt(s ref[string], i int) (rune, int) { return utf8.DecodeRuneInStringAt(s, i) }

// decodeLastAt is utf8.DecodeLastRuneInString((*s)[:i]) without copying.
func decodeLastAt(s ref[string], i int) (rune, int) {
	return utf8.DecodeLastRuneInStringAt(s, i)
}
