package strconv

import "math"

// FormatComplex and ParseComplex (M69, docs/design/0053-complex-numbers.md
// decision 10): Go's ctoa.go and atoc.go, over GBC's FormatFloat and
// ParseFloat. The float scanner is Go's special and readFloat, which
// find the float at the start of a string.

// FormatComplex converts the complex number c to a string of the form
// (a+bi) where a and b are the real and imaginary parts, formatted
// according to the format fmt and precision prec (see FormatFloat),
// assuming the original was obtained from a complex value of bitSize
// bits: 64 for complex64 (float32 parts), 128 for complex128.
func FormatComplex(c complex128, fmt byte, prec, bitSize int) string {
	if bitSize != 64 && bitSize != 128 {
		panic("invalid bitSize")
	}
	bitSize >>= 1 // complex64 uses float32 internally
	im := FormatFloat(imag(c), fmt, prec, bitSize)
	if len(im) == 0 || im[0] != '+' && im[0] != '-' {
		im = "+" + im
	}
	return "(" + FormatFloat(real(c), fmt, prec, bitSize) + im + "i)"
}

// ParseComplex converts s to a complex number with the precision of
// bitSize: 64 for complex64 (float32 parts, held in a complex128), or
// 128. s has the form N, Ni or N±Ni, possibly in parentheses, where N
// is a number ParseFloat accepts. Errors are *NumError values with Func
// "ParseComplex" and Num s: ErrSyntax, or ErrRange with ±Inf parts.
func ParseComplex(s string, bitSize int) (complex128, error) {
	size := 64
	if bitSize == 64 {
		size = 32 // complex64 uses float32 parts
	}
	lo, hi := 0, len(s)
	if len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' {
		lo, hi = 1, len(s)-1
	}
	pending := false // a range error

	// the real part (or the imaginary part, if followed by 'i')
	re, n, code := floatPrefix(s, lo, hi, size)
	if code == errSyntax {
		return 0, numError("ParseComplex", s, errSyntax, 0)
	}
	pending = code == errRange
	lo += n
	if lo == hi {
		return complexResult(re, 0, pending, s)
	}
	switch s[lo] {
	case '+':
		// consume the '+' to accept "+NaNi", but not in "++"
		if hi-lo > 1 && s[lo+1] != '+' {
			lo++
		}
	case '-':
	case 'i':
		if hi-lo == 1 {
			return complexResult(0, re, pending, s)
		}
		return 0, numError("ParseComplex", s, errSyntax, 0)
	default:
		return 0, numError("ParseComplex", s, errSyntax, 0)
	}

	// the imaginary part
	im, n2, code2 := floatPrefix(s, lo, hi, size)
	if code2 == errSyntax {
		return 0, numError("ParseComplex", s, errSyntax, 0)
	}
	if code2 == errRange {
		pending = true
	}
	lo += n2
	if hi-lo != 1 || s[lo] != 'i' {
		return 0, numError("ParseComplex", s, errSyntax, 0)
	}
	return complexResult(re, im, pending, s)
}

// complexResult is complex(re, im), with a range error if pending.
func complexResult(re, im float64, pending bool, s string) (complex128, error) {
	if pending {
		return complex(re, im), numError("ParseComplex", s, errRange, 0)
	}
	return complex(re, im), nil
}

// floatPrefix parses the float at the start of s[lo:hi] (Go's
// parseFloatPrefix): its value, its length, and errNone, errRange
// (±Inf) or errSyntax.
func floatPrefix(s string, lo, hi, bitSize int) (float64, int, int) {
	n := specialPrefix(s, lo, hi)
	if n == 0 {
		var ok bool
		n, ok = readFloatPrefix(s, lo, hi)
		if !ok {
			return 0, n, errSyntax
		}
	}
	f, err := ParseFloat(s[lo:lo+n], bitSize)
	if err != nil {
		if math.IsInf(f, 0) { // ParseFloat's range error
			return f, n, errRange
		}
		return 0, n, errSyntax
	}
	return f, n, errNone
}

// specialPrefix is the length of the infinity or NaN at the start of
// s[lo:hi] (Go's special), or 0.
func specialPrefix(s string, lo, hi int) int {
	if lo >= hi {
		return 0
	}
	i := lo
	switch s[i] {
	case '+', '-', 'i', 'I':
		if s[i] == '+' || s[i] == '-' {
			i++
		}
		k := 0
		for k < 8 && i+k < hi && lower(s[i+k]) == "infinity"[k] {
			k++
		}
		// anything longer than "inf" is ok, but if it is not
		// "infinity", only "inf" is consumed
		if 3 < k && k < 8 {
			k = 3
		}
		if k == 3 || k == 8 {
			return i - lo + k
		}
	case 'n', 'N':
		if hi-i >= 3 && lower(s[i+1]) == 'a' && lower(s[i+2]) == 'n' {
			return 3
		}
	}
	return 0
}

// readFloatPrefix is the length of the decimal or hexadecimal float at
// the start of s[lo:hi] (Go's readFloat), and whether there is one.
func readFloatPrefix(s string, lo, hi int) (int, bool) {
	underscores := false
	i := lo
	if i >= hi {
		return 0, false
	}
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	hex := false
	expChar := byte('e')
	if i+2 < hi && s[i] == '0' && lower(s[i+1]) == 'x' {
		hex = true
		expChar = 'p'
		i += 2
	}
	sawdot, sawdigits := false, false
	for ; i < hi; i++ {
		c := s[i]
		if c == '_' {
			underscores = true
			continue
		}
		if c == '.' {
			if sawdot {
				break
			}
			sawdot = true
			continue
		}
		if '0' <= c && c <= '9' || hex && 'a' <= lower(c) && lower(c) <= 'f' {
			sawdigits = true
			continue
		}
		break
	}
	if !sawdigits {
		return i - lo, false
	}
	if i < hi && lower(s[i]) == expChar {
		i++
		if i >= hi {
			return i - lo, false
		}
		if s[i] == '+' || s[i] == '-' {
			i++
		}
		if i >= hi || s[i] < '0' || s[i] > '9' {
			return i - lo, false
		}
		for ; i < hi && ('0' <= s[i] && s[i] <= '9' || s[i] == '_'); i++ {
			if s[i] == '_' {
				underscores = true
			}
		}
	} else if hex {
		return i - lo, false // a hexadecimal mantissa needs a 'p' exponent
	}
	if underscores && !underscoreOK(s[lo:i]) {
		return i - lo, false
	}
	return i - lo, true
}
