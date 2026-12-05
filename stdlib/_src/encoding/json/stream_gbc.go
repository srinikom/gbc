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

// A Decoder reads and decodes JSON values from a borrowed input stream.
// Unlike Go's, it has no Token API and no Buffered, and a read error is
// returned by the Decode that met it, not remembered for later calls.
type Decoder[a lifetime] struct {
	r  ref[io.Reader, a]
	st decoderState
}

// NewDecoder returns a new decoder that reads from r. The decoder
// introduces its own buffering and may read data from r beyond the JSON
// values requested.
func NewDecoder[a lifetime](r ref[io.Reader, a]) Decoder[a] {
	return Decoder[a]{r: r}
}

// UseNumber causes the Decoder to unmarshal a number into an any as a
// Number instead of as a float64.
func (dec mut[Decoder[a]]) UseNumber() { dec.st.d.useNumber = true }

// DisallowUnknownFields causes the Decoder to return an error when the
// destination is a struct and the input contains object keys which do
// not match any non-ignored, exported fields in the destination.
func (dec mut[Decoder[a]]) DisallowUnknownFields() { dec.st.d.disallowUnknownFields = true }

// read reads more input into the buffer.
func (dec mut[Decoder[a]]) read() error {
	dec.st.compact()
	tmp := make([]byte, 512+len(dec.st.buf))
	n, err := dec.r.Read(mut(tmp[:]))
	dec.st.add(tmp[:n])
	return err
}

// Decode reads the next JSON-encoded value from its input and stores it
// in the value v borrows (Go input: dec.Decode(&x) lends x mutably).
func (dec mut[Decoder[a]]) Decode(v mut[any]) error {
	dec.st.startValue()
	var pending error
	n := 0
	for {
		m, done, err := dec.st.scanBuffered()
		if err != nil {
			return err
		}
		if done {
			n = m
			break
		}
		if pending != nil {
			if pending != io.EOF {
				return pending
			}
			m2, err2 := dec.st.atEOF()
			if err2 != nil {
				return err2
			}
			n = m2
			break
		}
		pending = dec.read()
	}
	dec.st.load(n)
	return dec.st.d.unmarshal(v)
}

// More reports whether there is another element in the current array or
// object being parsed (or another value in the stream).
func (dec mut[Decoder[a]]) More() bool {
	for {
		c, ok := dec.st.skipSpace()
		if ok {
			return c != ']' && c != '}'
		}
		if err := dec.read(); err != nil {
			_, ok2 := dec.st.skipSpace()
			return ok2
		}
	}
}

// InputOffset returns the input stream byte offset of the current
// decoder position.
func (dec ref[Decoder[a]]) InputOffset() int64 {
	return dec.st.scanned + int64(dec.st.scanp)
}
