//go:build !gbc

package expvar

// Go's spelling of map_gbc.go, which GBC compiles instead.

// Init removes all keys from the map.
func (v *Map) Init() *Map {
	v.keysMu.Lock()
	defer v.keysMu.Unlock()
	v.keys = v.keys[:0]
	v.m.Clear()
	return v
}
