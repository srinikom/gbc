//go:build !gbc

package bytes

// Go version of clone_gbc.go's Clone (GBC compiles clone_gbc.go
// instead).

// Clone returns a copy of b[:len(b)]. Clone(nil) returns nil.
func Clone(b []byte) []byte {
	if b == nil {
		return nil
	}
	return append([]byte{}, b...)
}
