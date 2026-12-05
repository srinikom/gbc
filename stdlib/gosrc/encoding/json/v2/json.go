// Package json is the core of Go's encoding/json/v2 (GOEXPERIMENT=jsonv2)
// over GBC's encoding/json (M42 T6, docs/design/0038-type-descriptors.md
// decision 4): Marshal, MarshalWrite, Unmarshal and UnmarshalRead
// without options. Of v2's defaults only the output without escapes
// for HTML and U+2028/U+2029 differs from v1 here; the others
// (case-sensitive names, nil slices and maps as [] and {}, v2's
// omitempty, invalid UTF-8 and duplicate names as errors, v2's error
// texts) follow v1 (docs/limitations.md).
package json

import (
	"bytes"
	jsonv1 "encoding/json"
	"io"
)

// Marshal returns the JSON encoding of in.
func Marshal(in any) ([]byte, error) {
	var b bytes.Buffer
	enc := jsonv1.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(in); err != nil {
		return nil, err
	}
	out := b.Bytes()
	return unescapeJS(out[:len(out)-1]), nil // without Encode's newline
}

// unescapeJS writes U+2028 and U+2029 as themselves (v2 does not escape
// them for JavaScript); a backslash in the output always starts an
// escape.
func unescapeJS(b []byte) []byte {
	var out []byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c != '\\' || i+1 >= len(b) {
			out = append(out, c)
			continue
		}
		if i+5 < len(b) && string(b[i+1:i+5]) == "u202" && (b[i+5] == '8' || b[i+5] == '9') {
			out = append(out, 0xe2, 0x80, 0xa8+(b[i+5]-'8'))
			i += 5
			continue
		}
		out = append(out, c, b[i+1])
		i++
	}
	return out
}

// MarshalWrite writes the JSON encoding of in to out.
func MarshalWrite(out io.Writer, in any) error {
	b, err := Marshal(in)
	if err != nil {
		return err
	}
	_, err = out.Write(b)
	return err
}

// Unmarshal decodes the JSON value in into out, which must be a
// pointer (in GBC: the value lent with &x).
func Unmarshal(in []byte, out any) error {
	return jsonv1.Unmarshal(in, out)
}

// UnmarshalRead decodes the JSON value read from in (to its end) into
// out.
func UnmarshalRead(in io.Reader, out any) error {
	b, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	return Unmarshal(b, out)
}
