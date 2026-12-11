// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"io"
	"net/url"
	"reflect"
	texttemplate "text/template"
)

// GBC (M81): text/template's HTMLEscaper, JSEscaper, URLQueryEscaper and
// IsTrue, which Go's html/template forwards to (GBC's text/template does
// not provide them); their arguments are formatted as Go's evalArgs does
// (escapeArg with _eval_args_).

// textEvalArgs formats the arguments as text/template's evalArgs.
func textEvalArgs(args []any) string {
	var st escState
	for i := range args {
		escapeArg(escEvalArgs, args[i], i, len(args), &st)
	}
	return st.out
}

// HTMLEscaper returns the escaped HTML equivalent of the textual
// representation of its arguments.
func HTMLEscaper(args ...any) string {
	return HTMLEscapeString(textEvalArgs(args))
}

// JSEscaper returns the escaped JavaScript equivalent of the textual
// representation of its arguments.
func JSEscaper(args ...any) string {
	return JSEscapeString(textEvalArgs(args))
}

// URLQueryEscaper returns the escaped value of the textual representation of
// its arguments in a form suitable for embedding in a URL query.
func URLQueryEscaper(args ...any) string {
	return url.QueryEscape(textEvalArgs(args))
}

// GBC (M81): a complex value has no truth value (GBC's reflect has no
// Value.Complex; Go: != 0).

// IsTrue reports whether the value is 'true', in the sense of not the zero of its type,
// and whether the value has a meaningful truth value. This is the definition of
// truth used by if and other such actions.
//
//gbc:param val=ref
func IsTrue(val any) (truth, ok bool) {
	return isTrueValue(reflect.ValueOf(val))
}

func isTrueValue(val reflect.Value) (truth, ok bool) {
	if !val.IsValid() {
		// Something like var x interface{}, never set. It's a form of nil.
		return false, true
	}
	switch val.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		truth = val.Len() > 0
	case reflect.Bool:
		truth = val.Bool()
	case reflect.Chan, reflect.Func, reflect.Pointer, reflect.Interface:
		truth = !val.IsNil()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		truth = val.Int() != 0
	case reflect.Float32, reflect.Float64:
		truth = val.Float() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		truth = val.Uint() != 0
	case reflect.Struct:
		truth = true // Struct values are always true.
	default:
		return
	}
	return truth, true
}

// HTMLEscape writes to w the escaped HTML equivalent of the plain text data b.
func HTMLEscape(w io.Writer, b []byte) {
	w.Write([]byte(texttemplate.HTMLEscapeString(string(b))))
}

// HTMLEscapeString returns the escaped HTML equivalent of the plain text data s.
func HTMLEscapeString(s string) string {
	return texttemplate.HTMLEscapeString(s)
}

// JSEscape writes to w the escaped JavaScript equivalent of the plain text data b.
func JSEscape(w io.Writer, b []byte) {
	w.Write([]byte(texttemplate.JSEscapeString(string(b))))
}

// JSEscapeString returns the escaped JavaScript equivalent of the plain text data s.
func JSEscapeString(s string) string {
	return texttemplate.JSEscapeString(s)
}
