// Package strings: GBC standard library (docs/design/0014-stdlib.md),
// written in Go and lowered by go run ./stdlib/lower (M53 T3).
//
// Strings that are only read are borrowed (ref[string]); every string or
// []string result is a fresh owned copy (GBC strings are owned, so there
// are no shared substrings). Behavior matches Go's strings package,
// including the treatment of invalid UTF-8.
package strings

import (
	"iter"
	"unicode"
	"unicode/utf8"
)

// The externs (indexAt, lastIndex, indexByteAt, equalAt, appendRange,
// fromBytes) and the decoders at an index are in extern_gbc.go, with Go
// versions in extern.go.

// Index returns the index of the first instance of *substr in *s, or -1.
func Index(s, substr string) int { return indexAt(s, substr, 0) }

// LastIndex returns the index of the last instance of *substr in *s, or -1.
func LastIndex(s, substr string) int { return lastIndex(s, substr) }

func IndexByte(s string, c byte) int { return indexByteAt(s, c, 0) }

func LastIndexByte(s string, c byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// IndexRune returns the index of the first instance of r in *s, or -1.
// For utf8.RuneError it finds the first invalid byte or U+FFFD.
func IndexRune(s string, r rune) int {
	switch {
	case 0 <= r && r < utf8.RuneSelf:
		return indexByteAt(s, byte(r), 0)
	case r == utf8.RuneError:
		for i, c := range s {
			if c == utf8.RuneError {
				return i
			}
		}
		return -1
	case !utf8.ValidRune(r):
		return -1
	}
	rs := string(r)
	return indexAt(s, rs, 0)
}

func IndexFunc(s string, f func(rune) bool) int {
	for i, r := range s {
		if f(r) {
			return i
		}
	}
	return -1
}

func LastIndexFunc(s string, f func(rune) bool) int {
	for i := len(s); i > 0; {
		r, size := decodeLastAt(s, i)
		i -= size
		if f(r) {
			return i
		}
	}
	return -1
}

// IndexAny returns the index of the first rune of *s that is in *chars.
func IndexAny(s, chars string) int {
	if len(chars) == 0 {
		return -1
	}
	for i, c := range s {
		if IndexRune(chars, c) >= 0 {
			return i
		}
	}
	return -1
}

// LastIndexAny returns the index of the last rune of *s that is in *chars.
func LastIndexAny(s, chars string) int {
	if len(chars) == 0 {
		return -1
	}
	for i := len(s); i > 0; {
		r, size := decodeLastAt(s, i)
		i -= size
		if IndexRune(chars, r) >= 0 {
			return i
		}
	}
	return -1
}

func Contains(s, substr string) bool                { return indexAt(s, substr, 0) >= 0 }
func ContainsRune(s string, r rune) bool            { return IndexRune(s, r) >= 0 }
func ContainsAny(s, chars string) bool              { return IndexAny(s, chars) >= 0 }
func ContainsFunc(s string, f func(rune) bool) bool { return IndexFunc(s, f) >= 0 }

func HasPrefix(s, prefix string) bool { return equalAt(s, prefix, 0) }

func HasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && equalAt(s, suffix, len(s)-len(suffix))
}

// Count counts the non-overlapping instances of *substr in *s (the number
// of runes plus one if *substr is empty).
func Count(s, substr string) int {
	if len(substr) == 0 {
		return utf8.RuneCountInString(s) + 1
	}
	n := 0
	for i := indexAt(s, substr, 0); i >= 0; i = indexAt(s, substr, i+len(substr)) {
		n++
	}
	return n
}

func Compare(a, b string) int {
	if a == b {
		return 0
	}
	if a < b {
		return -1
	}
	return 1
}

// EqualFold reports whether *s and *t are equal under simple Unicode
// case folding.
func EqualFold(s, t string) bool {
	i, j := 0, 0
	for i < len(s) && j < len(t) {
		var sr, tr rune
		if s[i] < utf8.RuneSelf {
			sr, i = rune(s[i]), i+1
		} else {
			r, size := decodeAt(s, i)
			sr, i = r, i+size
		}
		if t[j] < utf8.RuneSelf {
			tr, j = rune(t[j]), j+1
		} else {
			r, size := decodeAt(t, j)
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

// explode splits *s into UTF-8 sequences (invalid bytes on their own), at
// most n of them (n < 0: all).
func explode(s string, n int) []string {
	l := utf8.RuneCountInString(s)
	if n < 0 || n > l {
		n = l
	}
	a := make([]string, 0, n)
	start := 0
	for i := 0; i < n-1; i++ {
		_, size := decodeAt(s, start)
		a = append(a, s[start:start+size])
		start += size
	}
	if n > 0 {
		a = append(a, s[start:])
	}
	return a
}

func genSplit(s, sep string, sepSave, n int) []string {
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
	a := make([]string, 0, n)
	n--
	start := 0
	for i := 0; i < n; i++ {
		m := indexAt(s, sep, start)
		if m < 0 {
			break
		}
		a = append(a, s[start:m+sepSave])
		start = m + len(sep)
	}
	a = append(a, s[start:])
	return a
}

// Split slices *s into all substrings separated by *sep (copies).
func Split(s, sep string) []string { return genSplit(s, sep, 0, -1) }

func SplitN(s, sep string, n int) []string { return genSplit(s, sep, 0, n) }

func SplitAfter(s, sep string) []string { return genSplit(s, sep, len(sep), -1) }

func SplitAfterN(s, sep string, n int) []string { return genSplit(s, sep, len(sep), n) }

// Fields splits *s around runs of white space (unicode.IsSpace).
func Fields(s string) []string { return FieldsFunc(s, unicode.IsSpace) }

// FieldsFunc splits *s at each run of runes satisfying f.
func FieldsFunc(s string, f func(rune) bool) []string {
	var a []string
	start := -1
	for i, r := range s {
		if f(r) {
			if start >= 0 {
				a = append(a, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		a = append(a, s[start:])
	}
	return a
}

// Join concatenates the elements, placing *sep between them.
func Join(elems []string, sep string) string {
	switch len(elems) {
	case 0:
		return ""
	case 1:
		return elems[0]
	}
	n := len(sep) * (len(elems) - 1)
	for i := range elems {
		n += len(elems[i])
	}
	b := make([]byte, 0, n)
	b = append(b, elems[0]...)
	for i := 1; i < len(elems); i++ {
		b = append(b, sep...)
		b = append(b, elems[i]...)
	}
	return fromBytes(b)
}

// Repeat returns count copies of *s.
func Repeat(s string, count int) string {
	switch {
	case count == 0:
		return ""
	case count < 0:
		panic("strings: negative Repeat count")
	}
	if len(s) > (1<<63-1)/count {
		panic("strings: Repeat output length overflow")
	}
	n := len(s) * count
	if n == 0 {
		return ""
	}
	b := make([]byte, 0, n)
	b = append(b, s...)
	for len(b) < n {
		if len(b) <= n-len(b) {
			b = append(b, b...)
		} else {
			b = append(b, b[:n-len(b)]...)
		}
	}
	return fromBytes(b)
}

// Replace returns a copy of *s with the first n non-overlapping instances
// of *old replaced by *new (n < 0: all).
func Replace(s, old, new string, n int) string {
	if old == new || n == 0 {
		return s
	}
	if m := Count(s, old); m == 0 {
		return s
	} else if n < 0 || m < n {
		n = m
	}
	b := make([]byte, 0, len(s)+n*(len(new)-len(old)))
	start := 0
	for i := 0; i < n; i++ {
		j := start
		if len(old) == 0 {
			if i > 0 {
				_, wid := decodeAt(s, start)
				j += wid
			}
		} else {
			j = indexAt(s, old, start)
		}
		b = appendRange(b, s, start, j)
		b = append(b, new...)
		start = j + len(old)
	}
	b = appendRange(b, s, start, len(s))
	return fromBytes(b)
}

func ReplaceAll(s, old, new string) string { return Replace(s, old, new, -1) }

// Map returns a copy of *s with every rune replaced by mapping(r); runes
// mapped to a negative value are dropped. Invalid UTF-8 bytes become
// U+FFFD.
func Map(mapping func(rune) rune, s string) string {
	b := make([]byte, 0, len(s))
	for _, c := range s {
		r := mapping(c)
		if r < 0 {
			continue
		}
		if r < utf8.RuneSelf {
			b = append(b, byte(r))
		} else {
			b = utf8.AppendRune(b, r)
		}
	}
	return fromBytes(b)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func ToUpper(s string) string {
	if isASCII(s) {
		b := make([]byte, 0, len(s))
		for i := 0; i < len(s); i++ {
			c := s[i]
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			b = append(b, c)
		}
		return fromBytes(b)
	}
	return Map(unicode.ToUpper, s)
}

func ToLower(s string) string {
	if isASCII(s) {
		b := make([]byte, 0, len(s))
		for i := 0; i < len(s); i++ {
			c := s[i]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			b = append(b, c)
		}
		return fromBytes(b)
	}
	return Map(unicode.ToLower, s)
}

func ToTitle(s string) string { return Map(unicode.ToTitle, s) }

// leftIndex is the index of the first rune of *s not satisfying f
// (len(*s) if none).
func leftIndex(s string, f func(rune) bool) int {
	for i, r := range s {
		if !f(r) {
			return i
		}
	}
	return len(s)
}

// rightEnd is the end of the last rune of *s not satisfying f (0 if none).
func rightEnd(s string, f func(rune) bool) int {
	for i := len(s); i > 0; {
		r, size := decodeLastAt(s, i)
		if !f(r) {
			return i
		}
		i -= size
	}
	return 0
}

func TrimLeftFunc(s string, f func(rune) bool) string { return s[leftIndex(s, f):] }

func TrimRightFunc(s string, f func(rune) bool) string { return s[:rightEnd(s, f)] }

func TrimFunc(s string, f func(rune) bool) string {
	i := leftIndex(s, f)
	if i == len(s) {
		return ""
	}
	return s[i:rightEnd(s, f)]
}

// TrimSpace removes leading and trailing white space.
func TrimSpace(s string) string { return TrimFunc(s, unicode.IsSpace) }

// Trim removes the leading and trailing runes contained in *cutset.
func Trim(s, cutset string) string {
	if len(s) == 0 || len(cutset) == 0 {
		return s
	}
	i := trimLeftIndex(s, cutset)
	if i == len(s) {
		return ""
	}
	return s[i:trimRightEnd(s, cutset)]
}

func TrimLeft(s, cutset string) string {
	if len(s) == 0 || len(cutset) == 0 {
		return s
	}
	return s[trimLeftIndex(s, cutset):]
}

func TrimRight(s, cutset string) string {
	if len(s) == 0 || len(cutset) == 0 {
		return s
	}
	return s[:trimRightEnd(s, cutset)]
}

func trimLeftIndex(s, cutset string) int {
	i := 0
	for i < len(s) {
		r, n := rune(s[i]), 1
		if r >= utf8.RuneSelf {
			r, n = decodeAt(s, i)
		}
		if IndexRune(cutset, r) < 0 {
			break
		}
		i += n
	}
	return i
}

func trimRightEnd(s, cutset string) int {
	end := len(s)
	for end > 0 {
		r, size := rune(s[end-1]), 1
		if r >= utf8.RuneSelf {
			r, size = decodeLastAt(s, end)
		}
		if IndexRune(cutset, r) < 0 {
			break
		}
		end -= size
	}
	return end
}

func TrimPrefix(s, prefix string) string {
	if HasPrefix(s, prefix) {
		return s[len(prefix):]
	}
	return s
}

func TrimSuffix(s, suffix string) string {
	if HasSuffix(s, suffix) {
		return s[:len(s)-len(suffix)]
	}
	return s
}

// Cut slices *s around the first instance of *sep (copies).
func Cut(s, sep string) (string, string, bool) {
	if i := indexAt(s, sep, 0); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

func CutPrefix(s, prefix string) (string, bool) {
	if !HasPrefix(s, prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

func CutSuffix(s, suffix string) (string, bool) {
	if !HasSuffix(s, suffix) {
		return s, false
	}
	return s[:len(s)-len(suffix)], true
}

// A Builder builds a string with appends; String returns a copy.
type Builder struct {
	buf []byte
}

func (b *Builder) String() string { return string(b.buf) }

func (b *Builder) Len() int { return len(b.buf) }

func (b *Builder) Cap() int { return cap(b.buf) }

func (b *Builder) Reset() { b.buf = nil }

// Grow makes room for at least n more bytes.
func (b *Builder) Grow(n int) {
	if n < 0 {
		panic("strings.Builder.Grow: negative count")
	}
	if cap(b.buf)-len(b.buf) < n {
		nb := make([]byte, 0, 2*cap(b.buf)+n)
		nb = append(nb, b.buf...)
		b.buf = nb
	}
}

func (b *Builder) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *Builder) WriteString(s string) (int, error) {
	b.buf = append(b.buf, s...)
	return len(s), nil
}

func (b *Builder) WriteByte(c byte) error {
	b.buf = append(b.buf, c)
	return nil
}

func (b *Builder) WriteRune(r rune) (int, error) {
	n := len(b.buf)
	//gbc:take
	b.buf = utf8.AppendRune(b.buf, r)
	return len(b.buf) - n, nil
}

// Iterators (docs/design/0034-iterators.md decision 6): they borrow *s
// (and *sep) and yield fresh copies, the same strings as Split, Fields
// and Go's Lines.

// SplitSeq returns an iterator over the substrings of *s separated by
// *sep.
func SplitSeq(s, sep string) iter.Seq[string] {
	return func(yield func(string) bool) {
		parts := Split(s, sep)
		for i := range parts {
			//gbc:take
			if !yield(parts[i]) {
				return
			}
		}
	}
}

// FieldsSeq returns an iterator over the substrings of *s around runs of
// white space.
func FieldsSeq(s string) iter.Seq[string] {
	return func(yield func(string) bool) {
		parts := Fields(s)
		for i := range parts {
			//gbc:take
			if !yield(parts[i]) {
				return
			}
		}
	}
}

// Lines returns an iterator over the newline-terminated lines of *s,
// newlines included; a final line without a newline is yielded too.
func Lines(s string) iter.Seq[string] {
	return func(yield func(string) bool) {
		start := 0
		for start < len(s) {
			end := indexByteAt(s, '\n', start)
			if end < 0 {
				end = len(s)
			} else {
				end++
			}
			if !yield(s[start:end]) {
				return
			}
			start = end
		}
	}
}
