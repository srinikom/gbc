// Package utf8: GBC standard library (docs/design/0014-stdlib.md).
// Strings are borrowed (ref[string]), byte slices are views; behavior
// matches Go's unicode/utf8.
package utf8

const (
	RuneError = '\uFFFD'     // the "error" Rune or "Unicode replacement character"
	RuneSelf  = 0x80         // characters below RuneSelf are represented as themselves in a single byte
	MaxRune   = '\U0010FFFF' // maximum valid Unicode code point
	UTFMax    = 4            // maximum number of bytes of a UTF-8 encoded Unicode character
)

const (
	surrogateMin = 0xD800
	surrogateMax = 0xDFFF

	tx = 0x80
	t2 = 0xC0
	t3 = 0xE0
	t4 = 0xF0

	maskx = 0x3F
	mask2 = 0x1F
	mask3 = 0x0F
	mask4 = 0x07

	rune1Max = 1<<7 - 1
	rune2Max = 1<<11 - 1
	rune3Max = 1<<16 - 1

	locb = 0x80
	hicb = 0xBF
)

// lead returns the encoding length of a sequence starting with c0 and the
// accepted range of its second byte (1 for ASCII or an invalid byte).
func lead(c0 byte) (int, byte, byte) {
	switch {
	case c0 >= 0xC2 && c0 <= 0xDF:
		return 2, locb, hicb
	case c0 == 0xE0:
		return 3, 0xA0, hicb
	case c0 >= 0xE1 && c0 <= 0xEC || c0 == 0xEE || c0 == 0xEF:
		return 3, locb, hicb
	case c0 == 0xED:
		return 3, locb, 0x9F
	case c0 == 0xF0:
		return 4, 0x90, hicb
	case c0 >= 0xF1 && c0 <= 0xF3:
		return 4, locb, hicb
	case c0 == 0xF4:
		return 4, locb, 0x8F
	}
	return 1, locb, hicb
}

// decode decodes the rune starting with bytes c0..c3, of which n are
// available (the others are 0).
func decode(n int, c0, c1, c2, c3 byte) (rune, int) {
	if n < 1 {
		return RuneError, 0
	}
	if c0 < RuneSelf {
		return rune(c0), 1
	}
	sz, lo, hi := lead(c0)
	if sz == 1 {
		return RuneError, 1
	}
	if n < sz {
		return RuneError, 1
	}
	if c1 < lo || hi < c1 {
		return RuneError, 1
	}
	if sz == 2 {
		return rune(c0&mask2)<<6 | rune(c1&maskx), 2
	}
	if c2 < locb || hicb < c2 {
		return RuneError, 1
	}
	if sz == 3 {
		return rune(c0&mask3)<<12 | rune(c1&maskx)<<6 | rune(c2&maskx), 3
	}
	if c3 < locb || hicb < c3 {
		return RuneError, 1
	}
	return rune(c0&mask4)<<18 | rune(c1&maskx)<<12 | rune(c2&maskx)<<6 | rune(c3&maskx), 4
}

func sat(s ref[string], i, end int) byte {
	if i < end {
		return (*s)[i]
	}
	return 0
}

func bat(p view[byte], i, end int) byte {
	if i < end {
		return p[i]
	}
	return 0
}

// decodeString decodes the rune of (*s)[i:end].
func decodeString(s ref[string], i, end int) (rune, int) {
	return decode(end-i, sat(s, i, end), sat(s, i+1, end), sat(s, i+2, end), sat(s, i+3, end))
}

func decodeBytes(p view[byte], i, end int) (rune, int) {
	return decode(end-i, bat(p, i, end), bat(p, i+1, end), bat(p, i+2, end), bat(p, i+3, end))
}

// RuneStart reports whether the byte could be the first byte of an
// encoded, possibly invalid rune.
func RuneStart(b byte) bool { return b&0xC0 != 0x80 }

// DecodeRuneInString unpacks the first UTF-8 encoding in *s and returns
// the rune and its width in bytes (RuneError, 1 for an invalid encoding;
// RuneError, 0 for an empty string).
func DecodeRuneInString(s ref[string]) (rune, int) { return decodeString(s, 0, len(*s)) }

// DecodeRune is DecodeRuneInString for a byte view.
func DecodeRune(p view[byte]) (rune, int) { return decodeBytes(p, 0, len(p)) }

// DecodeRuneInStringAt is DecodeRuneInString((*s)[i:]) without copying
// (a GBC addition: string slicing copies). i must be in [0, len(*s)].
func DecodeRuneInStringAt(s ref[string], i int) (rune, int) {
	if i < 0 || i > len(*s) {
		panic("utf8.DecodeRuneInStringAt: index out of range")
	}
	return decodeString(s, i, len(*s))
}

// DecodeLastRuneInString unpacks the last UTF-8 encoding in *s.
func DecodeLastRuneInString(s ref[string]) (rune, int) { return DecodeLastRuneInStringAt(s, len(*s)) }

// DecodeLastRuneInStringAt is DecodeLastRuneInString((*s)[:end]) without
// copying (a GBC addition). end must be in [0, len(*s)].
func DecodeLastRuneInStringAt(s ref[string], end int) (rune, int) {
	if end < 0 || end > len(*s) {
		panic("utf8.DecodeLastRuneInStringAt: index out of range")
	}
	if end == 0 {
		return RuneError, 0
	}
	start := end - 1
	if (*s)[start] < RuneSelf {
		return rune((*s)[start]), 1
	}
	lim := end - UTFMax
	if lim < 0 {
		lim = 0
	}
	for start--; start >= lim; start-- {
		if RuneStart((*s)[start]) {
			break
		}
	}
	if start < 0 {
		start = 0
	}
	r, size := decodeString(s, start, end)
	if start+size != end {
		return RuneError, 1
	}
	return r, size
}

// DecodeLastRune is DecodeLastRuneInString for a byte view.
func DecodeLastRune(p view[byte]) (rune, int) {
	end := len(p)
	if end == 0 {
		return RuneError, 0
	}
	start := end - 1
	if p[start] < RuneSelf {
		return rune(p[start]), 1
	}
	lim := end - UTFMax
	if lim < 0 {
		lim = 0
	}
	for start--; start >= lim; start-- {
		if RuneStart(p[start]) {
			break
		}
	}
	if start < 0 {
		start = 0
	}
	r, size := decodeBytes(p, start, end)
	if start+size != end {
		return RuneError, 1
	}
	return r, size
}

// RuneCountInString returns the number of runes in *s; invalid encodings
// count as one rune per byte.
func RuneCountInString(s ref[string]) int {
	n, i, end := 0, 0, len(*s)
	for i < end {
		if (*s)[i] < RuneSelf {
			i++
		} else {
			_, size := decodeString(s, i, end)
			i += size
		}
		n++
	}
	return n
}

// RuneCount is RuneCountInString for a byte view.
func RuneCount(p view[byte]) int {
	n, i, end := 0, 0, len(p)
	for i < end {
		if p[i] < RuneSelf {
			i++
		} else {
			_, size := decodeBytes(p, i, end)
			i += size
		}
		n++
	}
	return n
}

// ValidString reports whether *s consists entirely of valid UTF-8.
func ValidString(s ref[string]) bool {
	i, end := 0, len(*s)
	for i < end {
		if (*s)[i] < RuneSelf {
			i++
			continue
		}
		r, size := decodeString(s, i, end)
		if r == RuneError && size == 1 {
			return false
		}
		i += size
	}
	return true
}

// Valid is ValidString for a byte view.
func Valid(p view[byte]) bool {
	i, end := 0, len(p)
	for i < end {
		if p[i] < RuneSelf {
			i++
			continue
		}
		r, size := decodeBytes(p, i, end)
		if r == RuneError && size == 1 {
			return false
		}
		i += size
	}
	return true
}

// FullRuneInString reports whether *s begins with a full UTF-8 encoding
// of a rune (an invalid encoding counts as full: it decodes as an error
// rune of width 1).
func FullRuneInString(s ref[string]) bool {
	n := len(*s)
	if n == 0 {
		return false
	}
	need, lo, hi := lead((*s)[0])
	if n >= need {
		return true
	}
	if n > 1 && ((*s)[1] < lo || hi < (*s)[1]) {
		return true
	}
	if n > 2 && ((*s)[2] < locb || hicb < (*s)[2]) {
		return true
	}
	return false
}

// FullRune reports whether p begins with a full UTF-8 encoding of a
// rune (an invalid encoding counts as full).
func FullRune(p view[byte]) bool {
	n := len(p)
	if n == 0 {
		return false
	}
	need, lo, hi := lead(p[0])
	if n >= need {
		return true
	}
	if n > 1 && (p[1] < lo || hi < p[1]) {
		return true
	}
	if n > 2 && (p[2] < locb || hicb < p[2]) {
		return true
	}
	return false
}

// ValidRune reports whether r can be legally encoded as UTF-8.
func ValidRune(r rune) bool {
	switch {
	case 0 <= r && r < surrogateMin:
		return true
	case surrogateMax < r && r <= MaxRune:
		return true
	}
	return false
}

// RuneLen returns the number of bytes in the UTF-8 encoding of r, or -1
// if r is not a valid rune.
func RuneLen(r rune) int {
	switch {
	case r < 0:
		return -1
	case r <= rune1Max:
		return 1
	case r <= rune2Max:
		return 2
	case surrogateMin <= r && r <= surrogateMax:
		return -1
	case r <= rune3Max:
		return 3
	case r <= MaxRune:
		return 4
	}
	return -1
}

// EncodeRune writes the UTF-8 encoding of r into p (which must be large
// enough) and returns the number of bytes written. Invalid runes encode
// as RuneError.
func EncodeRune(p mutview[byte], r rune) int {
	n := RuneLen(r)
	if n < 0 {
		r, n = RuneError, 3
	}
	_ = p[n-1] // bounds check before writing
	switch n {
	case 1:
		p[0] = byte(r)
	case 2:
		p[0] = t2 | byte(r>>6)
		p[1] = tx | byte(r)&maskx
	case 3:
		p[0] = t3 | byte(r>>12)
		p[1] = tx | byte(r>>6)&maskx
		p[2] = tx | byte(r)&maskx
	default:
		p[0] = t4 | byte(r>>18)
		p[1] = tx | byte(r>>12)&maskx
		p[2] = tx | byte(r>>6)&maskx
		p[3] = tx | byte(r)&maskx
	}
	return n
}

// AppendRune appends the UTF-8 encoding of r to the end of p (which it
// consumes) and returns the extended buffer.
func AppendRune(p []byte, r rune) []byte {
	var buf [UTFMax]byte
	n := EncodeRune(mut(buf[:]), r)
	for i := 0; i < n; i++ {
		p = append(p, buf[i])
	}
	return p
}
