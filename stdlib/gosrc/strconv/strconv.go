// Package strconv: GBC standard library (docs/design/0014-stdlib.md),
// written in Go and lowered by go run ./stdlib/lower (M53 T3).
//
// Parsed strings are borrowed (string); formatted strings are owned.
// Errors are boxed *NumError values like Go's; errors.Is(&err,
// &strconv.ErrSyntax) works through NumError's Is method.
package strconv

import (
	"errors"
	"math"
	"unicode/utf8"
)

const IntSize = 64

// ErrRange indicates that a value is out of range for the target type.
var ErrRange = errors.New("value out of range")

// ErrSyntax indicates that a value does not have the right syntax.
var ErrSyntax = errors.New("invalid syntax")

// A NumError records a failed conversion.
type NumError struct {
	Func string // the failing function (ParseBool, ParseInt, ParseUint, ParseFloat, Atoi)
	Num  string // the input
	Err  error  // the reason the conversion failed (e.g. ErrRange, ErrSyntax)
}

func (e *NumError) Error() string {
	return "strconv." + e.Func + ": parsing " + Quote(e.Num) + ": " + e.Err.Error()
}

// Unwrap returns the reason (ErrRange, ErrSyntax): errors.Is reaches it
// through the chain (docs/design/0028-error-wrapping.md).
func (e *NumError) Unwrap() error { return e.Err }

// numError borrows fn and s and copies them into the error.
//
//gbc:param fn=ref s=ref
func numError(fn string, s string, code int, arg int) error {
	var err error
	switch code {
	case errSyntax:
		err = ErrSyntax
	case errRange:
		err = ErrRange
	case errBase:
		err = errors.New("invalid base " + Itoa(arg))
	default:
		err = errors.New("invalid bit size " + Itoa(arg))
	}
	return &NumError{Func: fn, Num: s, Err: err}
}

const (
	errNone = iota
	errSyntax
	errRange
	errBase
	errBitSize
)

// The externs (formatFloat, parseFloat, Quote, QuoteRune, float32bits)
// and decodeAt are in extern_gbc.go; extern.go has Go versions.

func lower(c byte) byte { return c | ('x' - 'X') }

// underscoreOK reports whether the underscores in *s are allowed: only
// between digits, or between a base prefix and a digit.
func underscoreOK(s string) bool {
	saw := '^'
	i := 0
	if len(s) >= 1 && (s[0] == '-' || s[0] == '+') {
		i++
	}
	hex := false
	if len(s)-i >= 2 && s[i] == '0' && (lower(s[i+1]) == 'b' || lower(s[i+1]) == 'o' || lower(s[i+1]) == 'x') {
		hex = lower(s[i+1]) == 'x'
		i += 2
		saw = '0'
	}
	for ; i < len(s); i++ {
		c := s[i]
		if '0' <= c && c <= '9' || hex && 'a' <= lower(c) && lower(c) <= 'f' {
			saw = '0'
			continue
		}
		if c == '_' {
			if saw != '0' {
				return false
			}
			saw = '_'
			continue
		}
		if saw == '_' {
			return false
		}
		saw = '!'
	}
	return saw != '_'
}

// parseUint parses (*s)[start:] (Go's ParseUint) and returns the value and
// an error code.
func parseUint(s string, start, base, bitSize int) (uint64, int) {
	if start >= len(s) {
		return 0, errSyntax
	}
	base0 := base == 0
	i := start
	switch {
	case 2 <= base && base <= 36:
	case base == 0:
		base = 10
		if s[i] == '0' {
			switch {
			case len(s)-i >= 3 && lower(s[i+1]) == 'b':
				base, i = 2, i+2
			case len(s)-i >= 3 && lower(s[i+1]) == 'o':
				base, i = 8, i+2
			case len(s)-i >= 3 && lower(s[i+1]) == 'x':
				base, i = 16, i+2
			default:
				base, i = 8, i+1
			}
		}
	default:
		return 0, errBase
	}
	if bitSize == 0 {
		bitSize = IntSize
	} else if bitSize < 0 || bitSize > 64 {
		return 0, errBitSize
	}
	cutoff := math.MaxUint64/uint64(base) + 1
	maxVal := uint64(1)<<uint(bitSize) - 1
	underscores := false
	var n uint64
	for ; i < len(s); i++ {
		c := s[i]
		var d byte
		switch {
		case c == '_' && base0:
			underscores = true
			continue
		case '0' <= c && c <= '9':
			d = c - '0'
		case 'a' <= lower(c) && lower(c) <= 'z':
			d = lower(c) - 'a' + 10
		default:
			return 0, errSyntax
		}
		if d >= byte(base) {
			return 0, errSyntax
		}
		if n >= cutoff {
			return maxVal, errRange
		}
		n *= uint64(base)
		n1 := n + uint64(d)
		if n1 < n || n1 > maxVal {
			return maxVal, errRange
		}
		n = n1
	}
	if underscores && !underscoreOK(s) {
		return 0, errSyntax
	}
	return n, errNone
}

// ParseUint is like ParseInt but for unsigned numbers; a sign prefix is
// not permitted.
func ParseUint(s string, base int, bitSize int) (uint64, error) {
	n, code := parseUint(s, 0, base, bitSize)
	if code != errNone {
		arg := base
		if code == errBitSize {
			arg = bitSize
		}
		return n, numError("ParseUint", s, code, arg)
	}
	return n, nil
}

func parseInt(s string, base int, bitSize int) (int64, int) {
	if len(s) == 0 {
		return 0, errSyntax
	}
	start, neg := 0, false
	if s[0] == '+' {
		start = 1
	} else if s[0] == '-' {
		start, neg = 1, true
	}
	un, code := parseUint(s, start, base, bitSize)
	if code != errNone && code != errRange {
		return 0, code
	}
	if bitSize == 0 {
		bitSize = IntSize
	}
	cutoff := uint64(1) << uint(bitSize-1)
	if !neg && un >= cutoff {
		return int64(cutoff - 1), errRange
	}
	if neg && un > cutoff {
		return -int64(cutoff), errRange
	}
	n := int64(un)
	if neg {
		n = -n
	}
	return n, errNone
}

// ParseInt interprets *s in the given base (0, 2 to 36) and bit size (0
// to 64) and returns the corresponding value.
func ParseInt(s string, base int, bitSize int) (int64, error) {
	n, code := parseInt(s, base, bitSize)
	if code != errNone {
		arg := base
		if code == errBitSize {
			arg = bitSize
		}
		return n, numError("ParseInt", s, code, arg)
	}
	return n, nil
}

// Atoi is ParseInt(s, 10, 0), converted to int.
func Atoi(s string) (int, error) {
	n, code := parseInt(s, 10, 0)
	if code != errNone {
		return int(n), numError("Atoi", s, code, 10)
	}
	return int(n), nil
}

// ParseBool accepts 1, t, T, TRUE, true, True, 0, f, F, FALSE, false, False.
func ParseBool(str string) (bool, error) {
	switch str {
	case "1", "t", "T", "true", "TRUE", "True":
		return true, nil
	case "0", "f", "F", "false", "FALSE", "False":
		return false, nil
	}
	return false, numError("ParseBool", str, errSyntax, 0)
}

const digits = "0123456789abcdefghijklmnopqrstuvwxyz"

func formatBits(u uint64, base int, neg bool) string {
	if base < 2 || base > 36 {
		panic("strconv: illegal AppendInt/FormatInt base")
	}
	var a [65]byte
	i := len(a)
	b := uint64(base)
	for u >= b {
		i--
		a[i] = digits[u%b]
		u /= b
	}
	i--
	a[i] = digits[u]
	if neg {
		i--
		a[i] = '-'
	}
	return string(a[i:])
}

func FormatInt(i int64, base int) string {
	if i < 0 {
		return formatBits(-uint64(i), base, true)
	}
	return formatBits(uint64(i), base, false)
}

func FormatUint(i uint64, base int) string { return formatBits(i, base, false) }

func Itoa(i int) string { return FormatInt(int64(i), 10) }

// AppendInt appends the string form of the integer i, as generated by
// FormatInt, to dst and returns the extended buffer.
//
//gbc:param dst=own
func AppendInt(dst []byte, i int64, base int) []byte {
	return append(dst, FormatInt(i, base)...)
}

// AppendUint appends the string form of the unsigned integer i, as
// generated by FormatUint, to dst and returns the extended buffer.
//
//gbc:param dst=own
func AppendUint(dst []byte, i uint64, base int) []byte {
	return append(dst, FormatUint(i, base)...)
}

func FormatBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// FormatFloat converts f to a string in format 'b', 'e', 'E', 'f', 'g' or
// 'G' with precision prec (-1: the fewest digits that represent f
// exactly) for bitSize 32 or 64. The hexadecimal formats 'x' and 'X' are
// not supported (they panic).
func FormatFloat(f float64, fmt byte, prec, bitSize int) string {
	if bitSize != 32 && bitSize != 64 {
		panic("strconv: illegal AppendFloat/FormatFloat bitSize")
	}
	switch fmt {
	case 'e', 'E', 'f', 'g', 'G':
		return formatFloat(f, fmt, prec, bitSize)
	case 'b':
		return formatB(f, bitSize)
	case 'x', 'X':
		panic("strconv: FormatFloat: the 'x' and 'X' formats are not supported by GBC")
	}
	return "%" + string(rune(fmt))
}

// AppendFloat appends the string form of the floating-point number f, as
// generated by FormatFloat, to dst and returns the extended buffer.
//
//gbc:param dst=own
func AppendFloat(dst []byte, f float64, fmt byte, prec, bitSize int) []byte {
	return append(dst, FormatFloat(f, fmt, prec, bitSize)...)
}

// formatB is the 'b' format: -ddddp±ddd, a decimal mantissa and a binary
// exponent.
func formatB(f float64, bitSize int) string {
	var mant uint64
	var exp int
	if bitSize == 32 {
		bits := float32bits(f)
		exp = int(bits>>23) & 0xFF
		mant = uint64(bits & (1<<23 - 1))
		if exp == 0xFF {
			return special(mant != 0, bits>>31 != 0)
		}
		if exp == 0 {
			exp++
		} else {
			mant |= 1 << 23
		}
		exp += -127 - 23
		if bits>>31 != 0 {
			return "-" + FormatUint(mant, 10) + expB(exp)
		}
		return FormatUint(mant, 10) + expB(exp)
	}
	bits := math.Float64bits(f)
	exp = int(bits>>52) & 0x7FF
	mant = bits & (1<<52 - 1)
	if exp == 0x7FF {
		return special(mant != 0, bits>>63 != 0)
	}
	if exp == 0 {
		exp++
	} else {
		mant |= 1 << 52
	}
	exp += -1023 - 52
	if bits>>63 != 0 {
		return "-" + FormatUint(mant, 10) + expB(exp)
	}
	return FormatUint(mant, 10) + expB(exp)
}

func special(nan, neg bool) string {
	switch {
	case nan:
		return "NaN"
	case neg:
		return "-Inf"
	}
	return "+Inf"
}

func expB(exp int) string {
	if exp >= 0 {
		return "p+" + Itoa(exp)
	}
	return "p" + Itoa(exp)
}

func prefixFold(s string, i int, word string) int {
	n := 0
	for n < len(word) && i+n < len(s) && lower(s[i+n]) == word[n] {
		n++
	}
	return n
}

// floatSyntax checks *s against Go's float syntax and returns the
// mantissa/exponent text with underscores removed ("" and special = 1/-1
// for ±Inf, 2 for NaN).
func floatSyntax(s string) (string, int, bool) {
	n := len(s)
	if n == 0 {
		return "", 0, false
	}
	i, sign := 0, 1
	if s[0] == '+' || s[0] == '-' {
		if s[0] == '-' {
			sign = -1
		}
		i = 1
	}
	if i < n && lower(s[i]) == 'i' {
		k := prefixFold(s, i, "infinity")
		if (k == 3 || k == 8) && i+k == n {
			return "", sign, true
		}
		return "", 0, false
	}
	if i == 0 && lower(s[0]) == 'n' {
		if prefixFold(s, 0, "nan") == 3 && n == 3 {
			return "", 2, true
		}
		return "", 0, false
	}
	b := make([]byte, 0, n)
	if sign < 0 {
		b = append(b, '-')
	}
	hex := false
	if n-i >= 2 && s[i] == '0' && lower(s[i+1]) == 'x' {
		hex = true
		b = append(b, '0', 'x')
		i += 2
	}
	sawDot, sawDigits, underscores := false, false, false
	for done := false; i < n && !done; {
		c := s[i]
		switch {
		case c == '_':
			underscores = true
		case c == '.':
			if sawDot {
				return "", 0, false
			}
			sawDot = true
			b = append(b, c)
		case '0' <= c && c <= '9' || hex && 'a' <= lower(c) && lower(c) <= 'f':
			sawDigits = true
			b = append(b, c)
		default:
			done = true
			continue
		}
		i++
	}
	if !sawDigits {
		return "", 0, false
	}
	if i < n && (!hex && lower(s[i]) == 'e' || hex && lower(s[i]) == 'p') {
		b = append(b, s[i])
		i++
		if i < n && (s[i] == '+' || s[i] == '-') {
			b = append(b, s[i])
			i++
		}
		expDigits := false
		for ; i < n; i++ {
			c := s[i]
			if c == '_' {
				underscores = true
				continue
			}
			if c < '0' || c > '9' {
				break
			}
			expDigits = true
			b = append(b, c)
		}
		if !expDigits {
			return "", 0, false
		}
	} else if hex {
		return "", 0, false // hexadecimal mantissa requires a 'p' exponent
	}
	if i != n || underscores && !underscoreOK(s) {
		return "", 0, false
	}
	return string(b), 0, true
}

// ParseFloat converts *s to a float64 (bitSize 64) or a value that fits
// float32 (bitSize 32), with Go's syntax (decimal and hexadecimal forms,
// underscores, Inf, Infinity and NaN in any case).
func ParseFloat(s string, bitSize int) (float64, error) {
	clean, special, ok := floatSyntax(s)
	if !ok {
		return 0, numError("ParseFloat", s, errSyntax, 0)
	}
	switch special {
	case 1:
		return math.Inf(1), nil
	case -1:
		return math.Inf(-1), nil
	case 2:
		return math.NaN(), nil
	}
	f := parseFloat(clean, bitSize)
	if math.IsInf(f, 0) {
		return f, numError("ParseFloat", s, errRange, 0)
	}
	return f, nil
}

func unhex(c byte) (rune, bool) {
	switch {
	case '0' <= c && c <= '9':
		return rune(c - '0'), true
	case 'a' <= c && c <= 'f':
		return rune(c - 'a' + 10), true
	case 'A' <= c && c <= 'F':
		return rune(c - 'A' + 10), true
	}
	return 0, false
}

// unquoteChar decodes the character or escape sequence at (*s)[i] in a
// string quoted with quote: the value, whether it is a multibyte rune,
// the index after it and whether it is valid (Go's UnquoteChar).
func unquoteChar(s string, i int, quote byte) (rune, bool, int, bool) {
	if i >= len(s) {
		return 0, false, i, false
	}
	c := s[i]
	switch {
	case c == quote && (quote == '\'' || quote == '"'):
		return 0, false, i, false
	case c >= utf8.RuneSelf:
		r, size := decodeAt(s, i)
		return r, true, i + size, true
	case c != '\\':
		return rune(c), false, i + 1, true
	}
	if i+1 >= len(s) {
		return 0, false, i, false
	}
	c = s[i+1]
	i += 2
	var value rune
	multibyte := false
	switch c {
	case 'a':
		value = '\a'
	case 'b':
		value = '\b'
	case 'f':
		value = '\f'
	case 'n':
		value = '\n'
	case 'r':
		value = '\r'
	case 't':
		value = '\t'
	case 'v':
		value = '\v'
	case 'x', 'u', 'U':
		n := 2
		if c == 'u' {
			n = 4
		} else if c == 'U' {
			n = 8
		}
		if len(s)-i < n {
			return 0, false, i, false
		}
		var v rune
		for j := 0; j < n; j++ {
			x, ok := unhex(s[i+j])
			if !ok {
				return 0, false, i, false
			}
			v = v<<4 | x
		}
		i += n
		if c != 'x' {
			if !utf8.ValidRune(v) {
				return 0, false, i, false
			}
			multibyte = true
		}
		value = v
	case '0', '1', '2', '3', '4', '5', '6', '7':
		v := rune(c) - '0'
		if len(s)-i < 2 {
			return 0, false, i, false
		}
		for j := 0; j < 2; j++ {
			x := rune(s[i+j]) - '0'
			if x < 0 || x > 7 {
				return 0, false, i, false
			}
			v = v<<3 | x
		}
		i += 2
		if v > 255 {
			return 0, false, i, false
		}
		value = v
	case '\\':
		value = '\\'
	case '\'', '"':
		if c != quote {
			return 0, false, i, false
		}
		value = rune(c)
	default:
		return 0, false, i, false
	}
	return value, multibyte, i, true
}

// Unquote interprets *s as a single-quoted, double-quoted or backquoted
// Go string literal and returns the string value it quotes (ErrSyntax if
// it is not one).
func Unquote(s string) (string, error) {
	n := len(s)
	if n < 2 {
		return "", ErrSyntax
	}
	quote := s[0]
	if quote == '`' {
		b := make([]byte, 0, n)
		for i := 1; i < n-1; i++ {
			c := s[i]
			if c == '`' {
				return "", ErrSyntax
			}
			if c != '\r' {
				b = append(b, c)
			}
		}
		if s[n-1] != '`' {
			return "", ErrSyntax
		}
		return string(b), nil
	}
	if quote != '"' && quote != '\'' {
		return "", ErrSyntax
	}
	b := make([]byte, 0, n)
	i := 1
	for i < n && s[i] != quote {
		if s[i] == '\n' {
			return "", ErrSyntax
		}
		r, multibyte, next, ok := unquoteChar(s, i, quote)
		if !ok {
			return "", ErrSyntax
		}
		i = next
		if r < utf8.RuneSelf || !multibyte {
			b = append(b, byte(r))
		} else {
			b = utf8.AppendRune(b, r)
		}
		if quote == '\'' {
			break
		}
	}
	if i != n-1 || s[i] != quote {
		return "", ErrSyntax
	}
	return string(b), nil
}
