//go:build !gbc

package regexp

import "unicode/utf8"

// Go versions of at_gbc.go's decoders (GBC compiles at_gbc.go instead:
// string slicing copies in GBC, so the matchers never slice the text).

// decodeAt is utf8.DecodeRuneInString(s[i:]).
func decodeAt(s string, i int) (rune, int) { return utf8.DecodeRuneInString(s[i:]) }

// decodeLastAt is utf8.DecodeLastRuneInString(s[:i]).
func decodeLastAt(s string, i int) (rune, int) { return utf8.DecodeLastRuneInString(s[:i]) }
