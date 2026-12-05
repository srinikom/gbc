// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// HTMLEscapeString returns the escaped HTML equivalent of the plain text data s.
func HTMLEscapeString(s string) string {
	// Avoid allocation if we can.
	if !strings.ContainsAny(s, "'\"&<>\000") {
		return s
	}
	var b strings.Builder
	for _, c := range []byte(s) {
		switch c {
		case '\000':
			b.WriteString("�")
		case '"':
			b.WriteString("&#34;") // shorter than "&quot;"
		case '\'':
			b.WriteString("&#39;") // shorter than "&apos;" and apos was not in HTML until HTML5
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// JSEscapeString returns the escaped JavaScript equivalent of the plain text data s.
func JSEscapeString(s string) string {
	// Avoid allocation if we can.
	if strings.IndexFunc(s, jsIsSpecial) < 0 {
		return s
	}
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !jsIsSpecial(rune(c)) {
			b.WriteByte(c)
			continue
		}
		if c < utf8.RuneSelf {
			switch c {
			case '\\':
				b.WriteString(`\\`)
			case '\'':
				b.WriteString(`\'`)
			case '"':
				b.WriteString(`\"`)
			case '<':
				b.WriteString(`\u003C`)
			case '>':
				b.WriteString(`\u003E`)
			case '&':
				b.WriteString(`\u0026`)
			case '=':
				b.WriteString(`\u003D`)
			default:
				b.WriteString(`\u00`)
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&0x0f])
			}
			continue
		}
		// Unicode rune.
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsPrint(r) {
			b.WriteString(s[i : i+size])
		} else {
			h := strings.ToUpper(strconv.FormatInt(int64(r), 16))
			for len(h) < 4 {
				h = "0" + h
			}
			b.WriteString(`\u` + h)
		}
		i += size - 1
	}
	return b.String()
}

func jsIsSpecial(r rune) bool {
	switch r {
	case '\\', '\'', '"', '<', '>', '&', '=':
		return true
	}
	return r < ' ' || utf8.RuneSelf <= r
}

// queryEscape escapes s so it can be safely placed inside a URL query
// (net/url's QueryEscape).
func queryEscape(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

// printfChunks splits a printf format into pieces of literal text that
// each end with at most one verb, and the number of arguments each
// consumes (0 for none, 1 for a verb, 1 more per '*'); bad is set for
// explicit argument indexes, which are not supported.
func printfChunks(format string) (chunks []string, nargs []int, bad bool) {
	start := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		j := i + 1
		if j < len(format) && format[j] == '%' {
			i = j
			continue
		}
		n := 1
		for j < len(format) {
			c := format[j]
			if c == '[' {
				bad = true
			}
			if c == '*' {
				n++
			}
			if strings.IndexByte("+-# 0123456789.*[]", c) < 0 {
				break
			}
			j++
		}
		if j < len(format) {
			if format[j] == '%' {
				n-- // %% with flags: a percent sign, no operand
			}
			_, size := utf8.DecodeRuneInString(format[j:])
			j += size
		} else {
			n = 0 // %!(NOVERB)
		}
		chunks = append(chunks, format[start:j])
		nargs = append(nargs, n)
		start = j
		i = j - 1
	}
	if start < len(format) || len(chunks) == 0 {
		chunks = append(chunks, format[start:])
		nargs = append(nargs, 0)
	}
	return chunks, nargs, bad
}
