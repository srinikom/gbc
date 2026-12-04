//go:build gbc

package path

import "unicode/utf8"

// decodeAt is utf8.DecodeRuneInString(s[i:]) without copying s[i:].
func decodeAt(s ref[string], i int) (rune, int) { return utf8.DecodeRuneInStringAt(s, i) }
