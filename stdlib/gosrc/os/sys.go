//go:build !gbc

package os

// Sys completes Go's fs.FileInfo, which has a Sys method; GBC's io/fs
// FileInfo does not, so GBC compiles the package without it.
func (fs *fileStat) Sys() any { return nil }
