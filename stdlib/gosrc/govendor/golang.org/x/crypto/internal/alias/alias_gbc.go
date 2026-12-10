//go:build gbc

// Package alias implements memory aliasing tests.
//
// GBC (M76): golang.org/x/crypto/internal/alias from Go 1.26.2's vendor
// copy. Go's version compares addresses through package unsafe (or
// reflect with purego); here the comparisons are externs
// (runtime/gbc_std.h, the same as crypto/internal/fips140/alias's) that
// read the slices' addresses and lengths only, never their elements.
package alias

// AnyOverlap reports whether x and y share memory at any (not
// necessarily corresponding) index. The memory beyond the slice
// length is ignored.
func AnyOverlap(x, y view[byte]) bool

// InexactOverlap reports whether x and y share memory at any non-corresponding
// index. The memory beyond the slice length is ignored. Note that x and y can
// have different lengths and still not have any inexact overlap.
//
// InexactOverlap can be used to implement the requirements of the crypto/cipher
// AEAD, Block, BlockMode and Stream interfaces.
func InexactOverlap(x, y view[byte]) bool
