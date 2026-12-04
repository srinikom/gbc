//go:build gbc

package strings

import "unicode/utf8"

// Externs (runtime/gbc_std.h).

func indexAt(s, sub ref[string], from int) int
func lastIndex(s, sub ref[string]) int
func indexByteAt(s ref[string], c byte, from int) int
func equalAt(s, p ref[string], at int) bool
func appendRange(b []byte, s ref[string], i, j int) []byte
func fromBytes(b []byte) string

// decodeAt is utf8.DecodeRuneInString(s[i:]) without copying s[i:].
func decodeAt(s ref[string], i int) (rune, int) { return utf8.DecodeRuneInStringAt(s, i) }

// decodeLastAt is utf8.DecodeLastRuneInString(s[:i]) without copying.
func decodeLastAt(s ref[string], i int) (rune, int) {
	return utf8.DecodeLastRuneInStringAt(s, i)
}
