//go:build gbc

// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package regexp

// GBC: the replacement callbacks borrow the match (Go's take a string or
// a []byte aliasing src), so strings.ToUpper, bytes.ToUpper and
// function literals can be passed as in Go.

// ReplaceAllStringFunc returns a copy of src in which all matches of the
// [Regexp] have been replaced by the return value of function repl applied
// to the matched substring. The replacement returned by repl is substituted
// directly, without using [Regexp.Expand].
func (re ref[Regexp]) ReplaceAllStringFunc(src ref[string], repl func(ref[string]) string) string {
	ms := re.replaceMatches(src, 2)
	var buf []byte
	last := 0
	for i := range ms {
		m := &ms[i]
		buf = append(buf, (*src)[last:m.a[0]]...)
		if m.insert {
			sub := (*src)[m.a[0]:m.a[1]]
			r := repl(&sub)
			buf = append(buf, r...)
		}
		last = m.a[1]
	}
	buf = append(buf, (*src)[last:]...)
	return string(buf)
}

// ReplaceAllFunc returns a copy of src in which all matches of the
// [Regexp] have been replaced by the return value of function repl applied
// to the matched byte slice. The replacement returned by repl is substituted
// directly, without using [Regexp.Expand].
func (re ref[Regexp]) ReplaceAllFunc(src view[byte], repl func(view[byte]) []byte) []byte {
	s := string(src)
	ms := re.replaceMatches(&s, 2)
	var buf []byte
	last := 0
	for i := range ms {
		m := &ms[i]
		buf = append(buf, src[last:m.a[0]]...)
		if m.insert {
			r := repl(src[m.a[0]:m.a[1]])
			buf = append(buf, r...)
		}
		last = m.a[1]
	}
	buf = append(buf, src[last:]...)
	return buf
}
