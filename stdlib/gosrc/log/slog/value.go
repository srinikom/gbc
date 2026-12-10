// Package slog: GBC standard library (docs/design/0037-utility-packages.md,
// M41 T10), structured logging after Go's log/slog.
//
// Values are plain data (value.go, lowered from Go): a Value holds its
// kind and the scalar, time or group it carries; a value of another
// type is formatted when the attribute is made (%+v, or Error() for an
// error), so no Value owns an interface. The handlers (handler_gbc.go)
// borrow their writer, as log.Logger does; there is no Handler
// interface, and a Logger holds a text or JSON handler.
package slog

import (
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"
)

// A Level is the importance or severity of a log event.
type Level int

// Names for common levels.
const (
	LevelDebug Level = -4
	LevelInfo  Level = 0
	LevelWarn  Level = 4
	LevelError Level = 8
)

// String returns a name for the level, with an offset from the level
// below when it is not one of the named ones ("INFO+2").
func (l Level) String() string {
	str := func(base string, val Level) string {
		if val == 0 {
			return base
		}
		if val > 0 {
			return base + "+" + strconv.Itoa(int(val))
		}
		return base + strconv.Itoa(int(val))
	}
	switch {
	case l < LevelInfo:
		return str("DEBUG", l-LevelDebug)
	case l < LevelWarn:
		return str("INFO", l-LevelInfo)
	case l < LevelError:
		return str("WARN", l-LevelWarn)
	default:
		return str("ERROR", l-LevelError)
	}
}

// Level returns the receiver (Level implements Leveler).
func (l Level) Level() Level { return l }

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

// A Value is the value of an Attr. For KindAny, s is the value as
// text: %+v, or the error's message; js, if set, is its JSON encoding
// (json.Marshal without HTML escaping, or an "!ERROR:" string), which the
// JSON handler writes (an error is written as its message).
type Value struct {
	kind  Kind
	s     string
	js    string
	tq    string // KindAny of a []byte: the text handler's form, strconv.Quote of its bytes
	n     int64
	u     uint64
	f     float64
	t     time.Time
	group []Attr
}

// An Attr is a key-value pair.
type Attr struct {
	Key   string
	Value Value
}

// Kind returns v's Kind.
func (v Value) Kind() Kind { return v.kind }

// StringValue returns a Value for a string.
func StringValue(value string) Value { return Value{kind: KindString, s: value} }

// IntValue returns a Value for an int.
func IntValue(v int) Value { return Value{kind: KindInt64, n: int64(v)} }

// Int64Value returns a Value for an int64.
func Int64Value(v int64) Value { return Value{kind: KindInt64, n: v} }

// Uint64Value returns a Value for a uint64.
func Uint64Value(v uint64) Value { return Value{kind: KindUint64, u: v} }

// Float64Value returns a Value for a floating-point number.
func Float64Value(v float64) Value { return Value{kind: KindFloat64, f: v} }

// BoolValue returns a Value for a bool.
func BoolValue(v bool) Value {
	n := int64(0)
	if v {
		n = 1
	}
	return Value{kind: KindBool, n: n}
}

// DurationValue returns a Value for a time.Duration.
func DurationValue(v time.Duration) Value { return Value{kind: KindDuration, n: int64(v)} }

// TimeValue returns a Value for a time.Time.
func TimeValue(v time.Time) Value { return Value{kind: KindTime, t: v} }

// String returns a string Attr.
func String(key, value string) Attr { return Attr{key, StringValue(value)} }

// Int64 returns an Attr for an int64.
func Int64(key string, value int64) Attr { return Attr{key, Int64Value(value)} }

// Int converts an int to an int64 and returns an Attr with that value.
func Int(key string, value int) Attr { return Attr{key, IntValue(value)} }

// Uint64 returns an Attr for a uint64.
func Uint64(key string, v uint64) Attr { return Attr{key, Uint64Value(v)} }

// Float64 returns an Attr for a floating-point number.
func Float64(key string, v float64) Attr { return Attr{key, Float64Value(v)} }

// Bool returns an Attr for a bool.
func Bool(key string, v bool) Attr { return Attr{key, BoolValue(v)} }

// Time returns an Attr for a time.Time.
func Time(key string, v time.Time) Attr { return Attr{key, TimeValue(v)} }

// Duration returns an Attr for a time.Duration.
func Duration(key string, v time.Duration) Attr { return Attr{key, DurationValue(v)} }

// String returns the value as text, as Go's Value.String does.
func (v Value) String() string {
	if v.kind == KindString || v.kind == KindAny {
		return v.s
	}
	return string(v.appendText(nil))
}

func (a Attr) isEmpty() bool {
	return a.Key == "" && a.Value.kind == KindAny && a.Value.s == ""
}

// appendText appends v as Go's text handler and Value.String do.
func (v Value) appendText(buf []byte) []byte {
	switch v.kind {
	case KindString, KindAny:
		return appendStr(buf, v.s)
	case KindInt64:
		return appendStr(buf, strconv.FormatInt(v.n, 10))
	case KindUint64:
		return appendStr(buf, strconv.FormatUint(v.u, 10))
	case KindFloat64:
		return appendStr(buf, strconv.FormatFloat(v.f, 'g', -1, 64))
	case KindBool:
		return appendStr(buf, strconv.FormatBool(v.n != 0))
	case KindDuration:
		return appendStr(buf, time.Duration(v.n).String())
	case KindTime:
		return appendStr(buf, v.t.String())
	case KindGroup:
		buf = append(buf, '[')
		for i, a := range v.group {
			if i > 0 {
				buf = append(buf, ' ')
			}
			buf = appendStr(buf, a.Key)
			buf = append(buf, '=')
			buf = a.Value.appendText(buf)
		}
		return append(buf, ']')
	}
	return buf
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

// appendTextValue appends v as Go's text handler does.
func appendTextValue(buf []byte, v Value) []byte {
	switch v.kind {
	case KindAny:
		if v.tq != "" {
			return appendStr(buf, v.tq)
		}
		return appendTextString(buf, v.s)
	case KindString:
		return appendTextString(buf, v.s)
	case KindTime:
		return appendRFC3339Millis(buf, v.t)
	}
	return v.appendText(buf)
}

const hex = "0123456789abcdef"

// appendJSONString appends s quoted as Go's JSON handler does (no HTML
// escaping; invalid UTF-8 as �).
func appendJSONString(buf []byte, s string) []byte {
	buf = append(buf, '"')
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
	return append(buf, '"')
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

// appendJSONValue appends v as Go's JSON handler does.
func appendJSONValue(buf []byte, v Value) []byte {
	switch v.kind {
	case KindString, KindAny:
		if v.kind == KindAny && v.js != "" {
			return appendStr(buf, v.js)
		}
		return appendJSONString(buf, v.s)
	case KindInt64:
		return appendStr(buf, strconv.FormatInt(v.n, 10))
	case KindUint64:
		return appendStr(buf, strconv.FormatUint(v.u, 10))
	case KindFloat64:
		return appendJSONFloat(buf, v.f)
	case KindBool:
		return appendStr(buf, strconv.FormatBool(v.n != 0))
	case KindDuration:
		return appendStr(buf, strconv.FormatInt(v.n, 10))
	case KindTime:
		buf = append(buf, '"')
		buf = appendStr(buf, v.t.Format(time.RFC3339Nano))
		return append(buf, '"')
	}
	return buf
}
