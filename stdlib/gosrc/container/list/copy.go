//go:build !gbc

package list

// copyValue copies a boolean, numeric or string value (Go copies the
// interface value; GBC cannot clone an any in general).
//
//gbc:param v=ref
func copyValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case bool:
		return x
	case int:
		return x
	case int8:
		return x
	case int16:
		return x
	case int32:
		return x
	case int64:
		return x
	case uint:
		return x
	case uint8:
		return x
	case uint16:
		return x
	case uint32:
		return x
	case uint64:
		return x
	case float32:
		return x
	case float64:
		return x
	case complex64:
		return x
	case complex128:
		return x
	case string:
		return x
	}
	panic("list: PushBackList and PushFrontList copy only booleans, numbers and strings")
}
