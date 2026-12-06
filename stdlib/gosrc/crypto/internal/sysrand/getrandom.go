//go:build !gbc

package sysrand

import (
	"io"
	"os"
)

// getrandom fills p from the kernel; 0, or a negative errno. (The Go-side
// body, for type checking; GBC's is the extern in getrandom_gbc.go.)
//
//gbc:param p=mutview
func getrandom(p []byte) int {
	f, err := os.Open("/dev/urandom")
	if err != nil {
		return -1
	}
	defer f.Close()
	if _, err := io.ReadFull(f, p); err != nil {
		return -1
	}
	return 0
}
