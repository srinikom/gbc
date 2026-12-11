// Package slog: GBC standard library (docs/design/0037-utility-packages.md,
// M41 T10), structured logging after Go's log/slog.
//
// level.go is Go's (Level and LevelVar, a //gbc:shared arc handle). This
// file holds the kinds and the text and JSON quoting the handlers use.
// Values own what they hold (value_gbc.go, docs/design/0078-os-net-
// http-slog-coverage.md decision 7): a KindAny or KindLogValuer value
// keeps its any in an arc, shared by the copies Go would make, and the
// handlers (handler_gbc.go) format it, and resolve LogValuers, when they
// handle a record. The handlers borrow their writer, as log.Logger does;
// there is no Handler interface yet, and a Logger holds a text or JSON
// handler.
package slog

import (
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"
)

// Kind is the kind of a Value.
type Kind int

// The kinds of Value.
const (
	KindAny Kind = iota
	KindBool
	KindDuration
	KindFloat64
	KindInt64
	KindString
	KindTime
	KindUint64
	KindGroup
	KindLogValuer
)

var kindStrings = []string{"Any", "Bool", "Duration", "Float64", "Int64", "String", "Time", "Uint64", "Group", "LogValuer"}

func (k Kind) String() string {
	if k >= 0 && int(k) < len(kindStrings) {
		return kindStrings[k]
	}
	return "<unknown slog.Kind>"
}

func appendStr(buf []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		buf = append(buf, s[i])
	}
	return buf
}

// needsQuoting reports whether the text handler quotes s.
func needsQuoting(s string) bool {
	if len(s) == 0 {
		return true
	}
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if b == ' ' || b == '=' || b == '"' || b < 0x20 || b == 0x7f {
				return true
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError || unicode.IsSpace(r) || !unicode.IsPrint(r) {
			return true
		}
		i += size
	}
	return false
}

func appendTextString(buf []byte, s string) []byte {
	if needsQuoting(s) {
		return appendStr(buf, strconv.Quote(s))
	}
	return appendStr(buf, s)
}

// appendRFC3339Millis: time.RFC3339 with milliseconds, as Go's text
// handler writes times.
func appendRFC3339Millis(buf []byte, t time.Time) []byte {
	return appendStr(buf, t.Format("2006-01-02T15:04:05.000Z07:00"))
}

const hex = "0123456789abcdef"

// appendJSONString appends s quoted as Go's JSON handler does (no HTML
// escaping; invalid UTF-8 as �).
func appendJSONString(buf []byte, s string) []byte {
	buf = append(buf, '"')
	buf = appendEscapedJSONString(buf, s)
	return append(buf, '"')
}

// appendEscapedJSONString appends s escaped as Go's JSON handler does,
// without the quotes.
func appendEscapedJSONString(buf []byte, s string) []byte {
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			switch {
			case b == '"' || b == '\\':
				buf = append(buf, '\\', b)
			case b == '\n':
				buf = append(buf, '\\', 'n')
			case b == '\r':
				buf = append(buf, '\\', 'r')
			case b == '\t':
				buf = append(buf, '\\', 't')
			case b < 0x20:
				buf = append(buf, '\\', 'u', '0', '0', hex[b>>4], hex[b&0xF])
			default:
				buf = append(buf, b)
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			buf = appendStr(buf, `�`)
			i++
			continue
		}
		if r == ' ' || r == ' ' {
			buf = appendStr(buf, `\u202`)
			buf = append(buf, hex[r&0xF])
			i += size
			continue
		}
		for k := 0; k < size; k++ {
			buf = append(buf, s[i+k])
		}
		i += size
	}
	return buf
}

// appendJSONFloat formats f as encoding/json does.
func appendJSONFloat(buf []byte, f float64) []byte {
	abs := f
	if abs < 0 {
		abs = -abs
	}
	fmtc := byte('f')
	if abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		fmtc = 'e'
	}
	b := []byte(strconv.FormatFloat(f, fmtc, -1, 64))
	if fmtc == 'e' {
		// clean up e-09 to e-9
		n := len(b)
		if n >= 4 && b[n-4] == 'e' && b[n-3] == '-' && b[n-2] == '0' {
			b[n-2] = b[n-1]
			b = b[:n-1]
		}
	}
	for _, c := range b {
		buf = append(buf, c)
	}
	return buf
}
