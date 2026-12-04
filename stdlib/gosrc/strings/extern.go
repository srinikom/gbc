//go:build !gbc

package strings

import "unicode/utf8"

// Go versions of extern_gbc.go's externs and decoders (GBC compiles
// extern_gbc.go instead).

func indexAt(s, sub string, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func lastIndex(s, sub string) int {
	for i := len(s) - len(sub); i >= 0; i-- {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func indexByteAt(s string, c byte, from int) int {
	for i := from; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func equalAt(s, p string, at int) bool {
	return at >= 0 && at+len(p) <= len(s) && s[at:at+len(p)] == p
}

func appendRange(b []byte, s string, i, j int) []byte { return append(b, s[i:j]...) }

// fromBytes takes b's bytes (the extern reuses them).
//
//gbc:param b=own
func fromBytes(b []byte) string { return string(b) }

func decodeAt(s string, i int) (rune, int) { return utf8.DecodeRuneInString(s[i:]) }

func decodeLastAt(s string, i int) (rune, int) { return utf8.DecodeLastRuneInString(s[:i]) }
