// Package unicode: GBC standard library (docs/design/0014-stdlib.md),
// written in Go and lowered by go run ./stdlib/lower (M53 T3).
// Classification and case mapping agree with Go's unicode package for
// every rune: the tables in tables.go are generated from it.
package unicode

const (
	MaxRune         = '\U0010FFFF' // maximum valid Unicode code point
	ReplacementChar = '�'          // represents invalid code points
	MaxASCII        = '\u007F'     // maximum ASCII value
	MaxLatin1       = 'ÿ'          // maximum Latin-1 value
)

func u24(t string, i int) int {
	return int(t[i])<<16 | int(t[i+1])<<8 | int(t[i+2])
}

// in reports whether r is in the range table t (9-byte entries).
func in(t string, r rune) bool {
	if r < 0 || r > MaxRune {
		return false
	}
	x := int(r)
	lo, hi := 0, len(t)/9
	for lo < hi { // first range with hi >= x
		m := int(uint(lo+hi) >> 1)
		if u24(t, m*9+3) < x {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo == len(t)/9 {
		return false
	}
	start := u24(t, lo*9)
	return start <= x && (x-start)%u24(t, lo*9+6) == 0
}

// mapCase applies the case table t (13-byte entries) to r.
func mapCase(t string, r rune) rune {
	if r < 0 || r > MaxRune {
		return r
	}
	x := int(r)
	lo, hi := 0, len(t)/13
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if u24(t, m*13+3) < x {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo == len(t)/13 {
		return r
	}
	e := lo * 13
	start := u24(t, e)
	if start > x || (x-start)%u24(t, e+6) != 0 {
		return r
	}
	d := int(t[e+9])<<24 | int(t[e+10])<<16 | int(t[e+11])<<8 | int(t[e+12])
	return rune(x + d - 1<<31)
}

func IsLetter(r rune) bool {
	if r < 0x80 {
		return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
	}
	return in(letterTable, r)
}

func IsDigit(r rune) bool {
	if r < 0x80 {
		return '0' <= r && r <= '9'
	}
	return in(digitTable, r)
}

func IsNumber(r rune) bool {
	if r < 0x80 {
		return '0' <= r && r <= '9'
	}
	return in(numberTable, r)
}

func IsSpace(r rune) bool {
	if r < 0x80 {
		return r == ' ' || '\t' <= r && r <= '\r'
	}
	return in(spaceTable, r)
}

func IsUpper(r rune) bool {
	if r < 0x80 {
		return 'A' <= r && r <= 'Z'
	}
	return in(upperTable, r)
}

func IsLower(r rune) bool {
	if r < 0x80 {
		return 'a' <= r && r <= 'z'
	}
	return in(lowerTable, r)
}

func IsTitle(r rune) bool {
	if 0 <= r && r < 0x80 {
		return asciiTable[r]&(1<<6) != 0
	}
	return in(titleTable, r)
}

func IsPunct(r rune) bool {
	if 0 <= r && r < 0x80 {
		return asciiTable[r]&(1<<7) != 0
	}
	return in(punctTable, r)
}

func IsControl(r rune) bool {
	if 0 <= r && r < 0x80 {
		return ascii2Table[r]&(1<<0) != 0
	}
	return in(controlTable, r)
}

func IsPrint(r rune) bool {
	if 0 <= r && r < 0x80 {
		return ascii2Table[r]&(1<<1) != 0
	}
	return in(printTable, r)
}

func IsGraphic(r rune) bool {
	if 0 <= r && r < 0x80 {
		return ascii2Table[r]&(1<<2) != 0
	}
	return in(graphicTable, r)
}

func IsSymbol(r rune) bool {
	if 0 <= r && r < 0x80 {
		return ascii2Table[r]&(1<<3) != 0
	}
	return in(symbolTable, r)
}

func IsMark(r rune) bool {
	if 0 <= r && r < 0x80 {
		return false
	}
	return in(markTable, r)
}

func ToUpper(r rune) rune {
	if r < 0x80 {
		if 'a' <= r && r <= 'z' {
			r -= 'a' - 'A'
		}
		return r
	}
	return mapCase(toupperTable, r)
}

func ToLower(r rune) rune {
	if r < 0x80 {
		if 'A' <= r && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}
	return mapCase(tolowerTable, r)
}

func ToTitle(r rune) rune { return mapCase(totitleTable, r) }

// SimpleFold iterates over Unicode code points equivalent under simple
// case folding: the smallest rune > r if one exists, else the smallest
// rune >= 0.
func SimpleFold(r rune) rune {
	if r < 0 || r > MaxRune {
		return r
	}
	lo, hi := 0, len(foldTable)/6
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if u24(foldTable, m*6) < int(r) {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(foldTable)/6 && u24(foldTable, lo*6) == int(r) {
		return rune(u24(foldTable, lo*6+3))
	}
	if l := ToLower(r); l != r {
		return l
	}
	return ToUpper(r)
}
