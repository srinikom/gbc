//go:build gbc

package strconv

import "unicode/utf8"

// Externs (runtime/gbc_std.h).

func formatFloat(f float64, fmt byte, prec, bitSize int) string
func parseFloat(s ref[string], bitSize int) float64
func Quote(s ref[string]) string
func QuoteRune(r rune) string
func float32bits(f float64) uint32 // bits of float32(f)

// decodeAt is utf8.DecodeRuneInString((*s)[i:]) without copying.
func decodeAt(s ref[string], i int) (rune, int) { return utf8.DecodeRuneInStringAt(s, i) }
