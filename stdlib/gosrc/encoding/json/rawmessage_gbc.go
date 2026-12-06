//go:build gbc

package json

import "bytes"

// MarshalJSON returns m as the JSON encoding of m: null for a nil m (an
// empty non-nil m is written as is, an error, as in Go;
// docs/design/0054-empty-slices.md). GBC syntax: Go input cannot compare
// a method's receiver with nil.
func (m ref[RawMessage] /*gbc:value*/) MarshalJSON() ([]byte, error) {
	if *m == nil {
		return []byte("null"), nil
	}
	return bytes.Clone((*m)[:]), nil
}
