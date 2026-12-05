//go:build gbc

package json

import (
	"io"
	"reflect"
)

// An Encoder writes JSON values to a borrowed output stream. Unlike Go's,
// a write error is returned by the Encode that met it, not by every later
// call.
type Encoder[a lifetime] struct {
	w          ref[io.Writer, a]
	escapeHTML bool
	prefix     string
	indent     string
}

// NewEncoder returns a new encoder that writes to w.
func NewEncoder[a lifetime](w ref[io.Writer, a]) Encoder[a] {
	return Encoder[a]{w: w, escapeHTML: true}
}

// Encode writes the JSON encoding of v to the stream, followed by a
// newline character.
func (enc mut[Encoder[a]]) Encode(v ref[any]) error {
	e := encodeState{escapeHTML: enc.escapeHTML}
	if err := e.value(reflect.ValueOf(v), false); err != nil {
		return err
	}
	// Terminate each value with a newline.
	e.b = append(e.b, '\n')
	if len(enc.prefix) > 0 || len(enc.indent) > 0 {
		b, err := indentJSON(e.b[:], &enc.prefix, &enc.indent)
		if err != nil {
			return err
		}
		_, err2 := enc.w.Write(b[:])
		return err2
	}
	_, err := enc.w.Write(e.b[:])
	return err
}

// SetIndent instructs the encoder to format each subsequent encoded
// value as if indented by the package-level function Indent(dst, src,
// prefix, indent). Calling SetIndent("", "") disables indentation.
func (enc mut[Encoder[a]]) SetIndent(prefix ref[string], indent ref[string]) {
	enc.prefix = clone(*prefix)
	enc.indent = clone(*indent)
}

// SetEscapeHTML specifies whether problematic HTML characters should be
// escaped inside JSON quoted strings (the default is true).
func (enc mut[Encoder[a]]) SetEscapeHTML(on bool) {
	enc.escapeHTML = on
}
