//go:build gbc

package template

import (
	"encoding/json"
	"reflect"
)

// marshalValue is json.Marshal of the value v holds (GBC (M81): the
// translator cannot pass reflect.Value.Interface's borrow to Marshal).
func marshalValue(v ref[reflect.Value]) ([]byte, error) {
	return json.Marshal(v.Interface())
}
