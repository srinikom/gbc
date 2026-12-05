// Package bytes: GBC standard library (docs/design/0037-utility-packages.md,
// amendment 2026-12-05), written in Go and lowered by go run ./stdlib/lower
// (M41 T1). Adapted from Go's bytes package (Copyright 2009 The Go
// Authors; BSD license, see Go's LICENSE).
//
// Byte slices that are only read are borrowed (views); every []byte or
// [][]byte result is a fresh owned copy where Go's may alias the
// argument (Fields, Split, Trim*, Cut*, ...): the bytes are the same,
// but a write through a result does not change the argument.
package bytes

import (
	"unicode"
	"unicode/utf8"
)

// MinRead is the minimum slice size passed to a Read call by
// Buffer.ReadFrom.
const MinRead = 512

// dup returns a fresh copy of b (nil for an empty b).
func dup(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	return append([]byte(nil), b...)
}

// Clone returns a copy of b[:len(b)]. (GBC's empty slices are nil, so
// the result is nil for an empty b.)
func Clone(b []byte) []byte { return dup(b) }

// equalAt reports whether p occurs in s at index at.
func equalAt(s, p []byte, at int) bool {
	if at < 0 || at+len(p) > len(s) {
		return false
	}
	for i := 0; i < len(p); i++ {
		if s[at+i] != p[i] {
			return false
		}
	}
	return true
}

// indexAt returns the index of the first instance of sep in s at or
// after from, or -1.
func indexAt(s, sep []byte, from int) int {
	for i := from; i+len(sep) <= len(s); i++ {
		if equalAt(s, sep, i) {
			return i
		}
	}
	return -1
}

// Equal reports whether a and b are the same length and contain the
// same bytes. A nil argument is equivalent to an empty slice.
func Equal(a, b []byte) bool { return len(a) == len(b) && equalAt(a, b, 0) }

// Compare returns an integer comparing two byte slices
// lexicographically: 0 if a == b, -1 if a < b, +1 if a > b.
func Compare(a, b []byte) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
}

// Index returns the index of the first instance of sep in s, or -1.
func Index(s, sep []byte) int { return indexAt(s, sep, 0) }

// LastIndex returns the index of the last instance of sep in s, or -1.
func LastIndex(s, sep []byte) int {
	for i := len(s) - len(sep); i >= 0; i-- {
		if equalAt(s, sep, i) {
			return i
		}
	}
	return -1
}

// IndexByte returns the index of the first instance of c in b, or -1.
func IndexByte(b []byte, c byte) int {
	for i := 0; i < len(b); i++ {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// LastIndexByte returns the index of the last instance of c in s, or -1.
func LastIndexByte(s []byte, c byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// IndexRune returns the index of the first instance of r in s, or -1.
// For utf8.RuneError it finds the first invalid byte or U+FFFD.
func IndexRune(s []byte, r rune) int {
	switch {
	case 0 <= r && r < utf8.RuneSelf:
		return IndexByte(s, byte(r))
	case r == utf8.RuneError:
		for i := 0; i < len(s); {
			r1, n := utf8.DecodeRune(s[i:])
			if r1 == utf8.RuneError {
				return i
			}
			i += n
		}
		return -1
	case !utf8.ValidRune(r):
		return -1
	}
	var enc [utf8.UTFMax]byte
	n := utf8.EncodeRune(enc[:], r)
	return indexAt(s, enc[:n], 0)
}

// IndexFunc returns the index of the first rune of s satisfying f, or -1.
func IndexFunc(s []byte, f func(r rune) bool) int { return indexFunc(s, f, true) }

// LastIndexFunc returns the index of the last rune of s satisfying f, or
// -1.
func LastIndexFunc(s []byte, f func(r rune) bool) int { return lastIndexFunc(s, f, true) }

func indexFunc(s []byte, f func(r rune) bool, truth bool) int {
	for i := 0; i < len(s); {
		r, n := rune(s[i]), 1
		if r >= utf8.RuneSelf {
			r, n = utf8.DecodeRune(s[i:])
		}
		if f(r) == truth {
			return i
		}
		i += n
	}
	return -1
}

func lastIndexFunc(s []byte, f func(r rune) bool, truth bool) int {
	for i := len(s); i > 0; {
		r, size := rune(s[i-1]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeLastRune(s[:i])
		}
		i -= size
		if f(r) == truth {
			return i
		}
	}
	return -1
}

// IndexAny returns the index of the first rune of s that is in chars.
func IndexAny(s []byte, chars string) int {
	if len(chars) == 0 {
		return -1
	}
	for i := 0; i < len(s); {
		r, n := rune(s[i]), 1
		if r >= utf8.RuneSelf {
			r, n = utf8.DecodeRune(s[i:])
		}
		if containsRune(chars, r) {
			return i
		}
		i += n
	}
	return -1
}

// LastIndexAny returns the index of the last rune of s that is in chars.
func LastIndexAny(s []byte, chars string) int {
	if len(chars) == 0 {
		return -1
	}
	for i := len(s); i > 0; {
		r, size := utf8.DecodeLastRune(s[:i])
		i -= size
		if containsRune(chars, r) {
			return i
		}
	}
	return -1
}

// containsRune reports whether chars contains r (utf8.RuneError matches
// an invalid byte too, as in strings.IndexRune).
func containsRune(chars string, r rune) bool {
	for _, c := range chars {
		if c == r {
			return true
		}
	}
	return false
}

// Contains reports whether subslice is within b.
func Contains(b, subslice []byte) bool { return indexAt(b, subslice, 0) >= 0 }

// ContainsAny reports whether any of the runes in chars are within b.
func ContainsAny(b []byte, chars string) bool { return IndexAny(b, chars) >= 0 }

// ContainsRune reports whether r is within b.
func ContainsRune(b []byte, r rune) bool { return IndexRune(b, r) >= 0 }

// ContainsFunc reports whether any rune of b satisfies f.
func ContainsFunc(b []byte, f func(rune) bool) bool { return IndexFunc(b, f) >= 0 }

// HasPrefix reports whether s begins with prefix.
func HasPrefix(s, prefix []byte) bool { return equalAt(s, prefix, 0) }

// HasSuffix reports whether s ends with suffix.
func HasSuffix(s, suffix []byte) bool {
	return len(s) >= len(suffix) && equalAt(s, suffix, len(s)-len(suffix))
}

// Count counts the non-overlapping instances of sep in s (the number of
// runes plus one if sep is empty).
func Count(s, sep []byte) int {
	if len(sep) == 0 {
		return utf8.RuneCount(s) + 1
	}
	n := 0
	for i := indexAt(s, sep, 0); i >= 0; i = indexAt(s, sep, i+len(sep)) {
		n++
	}
	return n
}

// EqualFold reports whether s and t are equal under simple Unicode case
// folding.
func EqualFold(s, t []byte) bool {
	i, j := 0, 0
	for i < len(s) && j < len(t) {
		var sr, tr rune
		if s[i] < utf8.RuneSelf {
			sr, i = rune(s[i]), i+1
		} else {
			r, size := utf8.DecodeRune(s[i:])
			sr, i = r, i+size
		}
		if t[j] < utf8.RuneSelf {
			tr, j = rune(t[j]), j+1
		} else {
			r, size := utf8.DecodeRune(t[j:])
			tr, j = r, j+size
		}
		if tr == sr {
			continue
		}
		if tr < sr {
			tr, sr = sr, tr
		}
		if tr < utf8.RuneSelf {
			if 'A' <= sr && sr <= 'Z' && tr == sr+'a'-'A' {
				continue
			}
			return false
		}
		r := unicode.SimpleFold(sr)
		for r != sr && r < tr {
			r = unicode.SimpleFold(r)
		}
		if r == tr {
			continue
		}
		return false
	}
	return i == len(s) && j == len(t)
}

// explode splits s into UTF-8 sequences (invalid bytes on their own), at
// most n of them (n < 0: all).
func explode(s []byte, n int) [][]byte {
	if n <= 0 || n > len(s) {
		n = len(s)
	}
	a := make([][]byte, 0, n)
	start := 0
	for start < len(s) {
		size := 1
		if len(a) == n-1 {
			size = len(s) - start
		} else {
			_, size = utf8.DecodeRune(s[start:])
		}
		a = append(a, dup(s[start:start+size]))
		start += size
	}
	return a
}

func genSplit(s, sep []byte, sepSave, n int) [][]byte {
	if n == 0 {
		return nil
	}
	if len(sep) == 0 {
		return explode(s, n)
	}
	if n < 0 {
		n = Count(s, sep) + 1
	}
	if n > len(s)+1 {
		n = len(s) + 1
	}
	a := make([][]byte, 0, n)
	n--
	start := 0
	for i := 0; i < n; i++ {
		m := indexAt(s, sep, start)
		if m < 0 {
			break
		}
		a = append(a, dup(s[start:m+sepSave]))
		start = m + len(sep)
	}
	a = append(a, dup(s[start:]))
	return a
}

// Split slices s into all subslices separated by sep (copies).
func Split(s, sep []byte) [][]byte { return genSplit(s, sep, 0, -1) }

// SplitN slices s into at most n subslices separated by sep.
func SplitN(s, sep []byte, n int) [][]byte { return genSplit(s, sep, 0, n) }

// SplitAfter slices s into all subslices after each instance of sep.
func SplitAfter(s, sep []byte) [][]byte { return genSplit(s, sep, len(sep), -1) }

// SplitAfterN slices s into at most n subslices after each instance of
// sep.
func SplitAfterN(s, sep []byte, n int) [][]byte { return genSplit(s, sep, len(sep), n) }

// Fields splits s around runs of white space (unicode.IsSpace).
func Fields(s []byte) [][]byte { return FieldsFunc(s, unicode.IsSpace) }

// FieldsFunc splits s at each run of runes satisfying f.
func FieldsFunc(s []byte, f func(rune) bool) [][]byte {
	var a [][]byte
	start := -1
	for i := 0; i < len(s); {
		size := 1
		r := rune(s[i])
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeRune(s[i:])
		}
		if f(r) {
			if start >= 0 {
				a = append(a, dup(s[start:i]))
				start = -1
			}
		} else if start < 0 {
			start = i
		}
		i += size
	}
	if start >= 0 {
		a = append(a, dup(s[start:]))
	}
	return a
}

// Join concatenates the elements of s, placing sep between them.
func Join(s [][]byte, sep []byte) []byte {
	if len(s) == 0 {
		return []byte{}
	}
	n := len(sep) * (len(s) - 1)
	for i := range s {
		n += len(s[i])
	}
	b := make([]byte, 0, n)
	b = append(b, s[0]...)
	for i := 1; i < len(s); i++ {
		b = append(b, sep...)
		b = append(b, s[i]...)
	}
	return b
}

// Repeat returns count copies of b.
func Repeat(b []byte, count int) []byte {
	if count == 0 {
		return []byte{}
	}
	if count < 0 {
		panic("bytes: negative Repeat count")
	}
	if len(b) > (1<<63-1)/count {
		panic("bytes: Repeat output length overflow")
	}
	n := len(b) * count
	nb := make([]byte, 0, n)
	for i := 0; i < count; i++ {
		nb = append(nb, b...)
	}
	return nb
}

// Replace returns a copy of s with the first n non-overlapping instances
// of old replaced by new (n < 0: all).
func Replace(s, old, new []byte, n int) []byte {
	m := 0
	if n != 0 {
		m = Count(s, old)
	}
	if m == 0 {
		return append([]byte(nil), s...)
	}
	if n < 0 || m < n {
		n = m
	}
	t := make([]byte, 0, len(s)+n*(len(new)-len(old)))
	start := 0
	for i := 0; i < n; i++ {
		j := start
		if len(old) == 0 {
			if i > 0 {
				_, wid := utf8.DecodeRune(s[start:])
				j += wid
			}
		} else {
			j = indexAt(s, old, start)
		}
		t = append(t, s[start:j]...)
		t = append(t, new...)
		start = j + len(old)
	}
	t = append(t, s[start:]...)
	return t
}

// ReplaceAll returns a copy of s with all instances of old replaced by
// new.
func ReplaceAll(s, old, new []byte) []byte { return Replace(s, old, new, -1) }

// Map returns a copy of s with every rune replaced by mapping(r); runes
// mapped to a negative value are dropped. Invalid UTF-8 bytes become
// U+FFFD.
func Map(mapping func(r rune) rune, s []byte) []byte {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		wid := 1
		r := rune(s[i])
		if r >= utf8.RuneSelf {
			r, wid = utf8.DecodeRune(s[i:])
		}
		r = mapping(r)
		if r >= 0 {
			b = utf8.AppendRune(b, r)
		}
		i += wid
	}
	return b
}

func isASCII(s []byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// ToUpper returns a copy of s with all Unicode letters mapped to upper
// case.
func ToUpper(s []byte) []byte {
	if isASCII(s) {
		b := make([]byte, len(s))
		for i := 0; i < len(s); i++ {
			c := s[i]
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			b[i] = c
		}
		return b
	}
	return Map(unicode.ToUpper, s)
}

// ToLower returns a copy of s with all Unicode letters mapped to lower
// case.
func ToLower(s []byte) []byte {
	if isASCII(s) {
		b := make([]byte, len(s))
		for i := 0; i < len(s); i++ {
			c := s[i]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			b[i] = c
		}
		return b
	}
	return Map(unicode.ToLower, s)
}

// ToTitle returns a copy of s with all Unicode letters mapped to title
// case.
func ToTitle(s []byte) []byte { return Map(unicode.ToTitle, s) }

// leftIndex is the index of the first rune of s not satisfying f
// (len(s) if none).
func leftIndex(s []byte, f func(rune) bool) int {
	i := indexFunc(s, f, false)
	if i < 0 {
		return len(s)
	}
	return i
}

// rightEnd is the end of the last rune of s not satisfying f (0 if none).
func rightEnd(s []byte, f func(rune) bool) int {
	i := lastIndexFunc(s, f, false)
	if i >= 0 && s[i] >= utf8.RuneSelf {
		_, wid := utf8.DecodeRune(s[i:])
		return i + wid
	}
	return i + 1
}

// TrimLeftFunc returns a copy of s without the leading runes satisfying
// f.
func TrimLeftFunc(s []byte, f func(r rune) bool) []byte { return dup(s[leftIndex(s, f):]) }

// TrimRightFunc returns a copy of s without the trailing runes
// satisfying f.
func TrimRightFunc(s []byte, f func(r rune) bool) []byte { return dup(s[:rightEnd(s, f)]) }

// TrimFunc returns a copy of s without the leading and trailing runes
// satisfying f.
func TrimFunc(s []byte, f func(r rune) bool) []byte {
	i := leftIndex(s, f)
	if i == len(s) {
		return nil
	}
	return dup(s[i:rightEnd(s, f)])
}

// TrimSpace returns a copy of s without leading and trailing white
// space.
func TrimSpace(s []byte) []byte { return TrimFunc(s, unicode.IsSpace) }

// Trim returns a copy of s without the leading and trailing runes
// contained in cutset.
func Trim(s []byte, cutset string) []byte {
	if len(s) == 0 {
		return nil
	}
	if len(cutset) == 0 {
		return dup(s)
	}
	i := trimLeftIndex(s, cutset)
	if i == len(s) {
		return nil
	}
	return dup(s[i:trimRightEnd(s, cutset)])
}

// TrimLeft returns a copy of s without the leading runes contained in
// cutset.
func TrimLeft(s []byte, cutset string) []byte {
	if len(s) == 0 {
		return nil
	}
	if len(cutset) == 0 {
		return dup(s)
	}
	return dup(s[trimLeftIndex(s, cutset):])
}

// TrimRight returns a copy of s without the trailing runes contained in
// cutset.
func TrimRight(s []byte, cutset string) []byte {
	if len(s) == 0 || len(cutset) == 0 {
		return dup(s)
	}
	return dup(s[:trimRightEnd(s, cutset)])
}

func trimLeftIndex(s []byte, cutset string) int {
	i := 0
	for i < len(s) {
		r, n := rune(s[i]), 1
		if r >= utf8.RuneSelf {
			r, n = utf8.DecodeRune(s[i:])
		}
		if !containsRune(cutset, r) {
			break
		}
		i += n
	}
	return i
}

func trimRightEnd(s []byte, cutset string) int {
	end := len(s)
	for end > 0 {
		r, size := rune(s[end-1]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeLastRune(s[:end])
		}
		if !containsRune(cutset, r) {
			break
		}
		end -= size
	}
	return end
}

// TrimPrefix returns a copy of s without the leading prefix.
func TrimPrefix(s, prefix []byte) []byte {
	if HasPrefix(s, prefix) {
		return dup(s[len(prefix):])
	}
	return dup(s)
}

// TrimSuffix returns a copy of s without the trailing suffix.
func TrimSuffix(s, suffix []byte) []byte {
	if HasSuffix(s, suffix) {
		return dup(s[:len(s)-len(suffix)])
	}
	return dup(s)
}

// Cut slices s around the first instance of sep (copies), returning the
// text before and after it and whether sep was found.
func Cut(s, sep []byte) ([]byte, []byte, bool) {
	if i := indexAt(s, sep, 0); i >= 0 {
		return dup(s[:i]), dup(s[i+len(sep):]), true
	}
	return dup(s), nil, false
}

// CutPrefix returns a copy of s without the leading prefix and reports
// whether it found the prefix.
func CutPrefix(s, prefix []byte) ([]byte, bool) {
	if !HasPrefix(s, prefix) {
		return dup(s), false
	}
	return dup(s[len(prefix):]), true
}

// CutSuffix returns a copy of s without the trailing suffix and reports
// whether it found the suffix.
func CutSuffix(s, suffix []byte) ([]byte, bool) {
	if !HasSuffix(s, suffix) {
		return dup(s), false
	}
	return dup(s[:len(s)-len(suffix)]), true
}

// Runes interprets s as UTF-8 and returns its runes.
func Runes(s []byte) []rune {
	t := make([]rune, 0, utf8.RuneCount(s))
	for i := 0; i < len(s); {
		r, l := utf8.DecodeRune(s[i:])
		t = append(t, r)
		i += l
	}
	return t
}

// ToValidUTF8 returns a copy of s with each run of invalid UTF-8 byte
// sequences replaced by replacement.
func ToValidUTF8(s, replacement []byte) []byte {
	b := make([]byte, 0, len(s)+len(replacement))
	invalid := false
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			invalid = false
			b = append(b, c)
			continue
		}
		_, wid := utf8.DecodeRune(s[i:])
		if wid == 1 {
			i++
			if !invalid {
				invalid = true
				b = append(b, replacement...)
			}
			continue
		}
		invalid = false
		b = append(b, s[i:i+wid]...)
		i += wid
	}
	return b
}
