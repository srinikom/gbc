// Package gbcprobe is a test library package (M67,
// internal/driver/internalpkg_test.go): it is lowered as the library
// package "gbcprobe" and imports internal library packages with
// stdlib/gosrc's spelling, as a library package would.
package gbcprobe

import (
	"gbc/stdlib/gosrc/internal/byteorder"
	"gbc/stdlib/gosrc/internal/godebug"
	"gbc/stdlib/gosrc/internal/saferio"
	"strings"
)

var panicnil = godebug.New("panicnil")

// PanicNil is the panicnil setting, read through a package-level
// Setting as Go's packages declare them.
func PanicNil() string { return panicnil.Value() }

// Setting returns godebug's name=value form of a setting.
func Setting(name string) string {
	return godebug.New(name).String()
}

// Undocumented reports a setting's name and whether it is undocumented.
func Undocumented(name string) (string, bool) {
	s := godebug.New(name)
	return s.Name(), s.Undocumented()
}

// Swap32 writes v big-endian and reads it back little-endian.
func Swap32(v uint32) uint32 {
	b := make([]byte, 4)
	byteorder.BEPutUint32(b, v)
	return byteorder.LEUint32(b)
}

// Append64 appends v in both byte orders.
func Append64(v uint64) []byte {
	b := byteorder.BEAppendUint64(nil, v)
	return byteorder.LEAppendUint64(b, v)
}

// ReadData reads n bytes of s with saferio.ReadData.
func ReadData(s string, n uint64) (string, error) {
	data, err := saferio.ReadData(strings.NewReader(s), n)
	return string(data), err
}

// SliceCap is saferio.SliceCapWithSize.
func SliceCap(size, c uint64) int {
	return saferio.SliceCapWithSize(size, c)
}
