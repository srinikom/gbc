//go:build gbc

// Package alias implements memory aliasing tests.
//
// GBC (M72): Go's version compares addresses through package unsafe;
// here the comparisons are externs (runtime/gbc_std.h) that read the
// slices' addresses and lengths only, never their elements. GBC's
// borrow checker already keeps a mutable slice and a shared one from
// the same owner apart, so in safe code these report false; the
// library keeps Go's checks (and panics) all the same.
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
