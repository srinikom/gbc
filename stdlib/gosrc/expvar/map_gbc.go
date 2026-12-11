//go:build gbc

package expvar

// Init removes all keys from the map.
//
// GBC: Init shares its receiver (the methods of a //gbc:shared arc type
// cannot hand out a new handle), so its result borrows the receiver:
// m.Init() and v := m.Init() work as in Go, new(Map).Init() as a value
// that outlives the statement does not (a new Map is already empty: use
// new(Map) or NewMap).
func (v ref[Map]) Init() ref[Map] {
	g := v.keysMu.Lock()
	g.keys = nil // GBC: Go keeps the capacity (keys[:0])
	v.m.Clear()
	return v
}
