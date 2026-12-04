//go:build !gbc

package path

import "unicode/utf8"

// Go version of decode_gbc.go's decodeAt (GBC compiles decode_gbc.go
// instead).

func decodeAt(s string, i int) (rune, int) { return utf8.DecodeRuneInString(s[i:]) }
