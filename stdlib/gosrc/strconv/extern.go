//go:build !gbc

package strconv

import (
	"math"
	"unicode/utf8"
)

// Go stand-ins for extern_gbc.go, which GBC compiles instead: the
// externs are implemented by the GBC runtime (runtime/gbc_std.h), so
// these only let go vet check the package.

func formatFloat(f float64, fmt byte, prec, bitSize int) string {
	panic("strconv: formatFloat is implemented by the GBC runtime")
}

func parseFloat(s string, bitSize int) float64 {
	panic("strconv: parseFloat is implemented by the GBC runtime: " + s)
}

// Quote returns a double-quoted Go string literal representing s.
func Quote(s string) string {
	panic("strconv: Quote is implemented by the GBC runtime: " + s)
}

// QuoteRune returns a single-quoted Go character literal representing r.
func QuoteRune(r rune) string {
	panic("strconv: QuoteRune is implemented by the GBC runtime")
}

func float32bits(f float64) uint32 { return math.Float32bits(float32(f)) }

func decodeAt(s string, i int) (rune, int) { return utf8.DecodeRuneInString(s[i:]) }
