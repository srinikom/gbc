//go:build !gbc

package json

import "bytes"

// Go version of rawmessage_gbc.go's MarshalJSON (GBC compiles
// rawmessage_gbc.go instead).

// MarshalJSON returns m as the JSON encoding of m.
func (m RawMessage) MarshalJSON() ([]byte, error) { return marshalRaw(&m) }

// marshalRaw: the translator rejects comparing a receiver with nil.
func marshalRaw(m *RawMessage) ([]byte, error) {
	if *m == nil {
		return []byte("null"), nil
	}
	return bytes.Clone(*m), nil
}
