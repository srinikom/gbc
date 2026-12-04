//go:build !gbc

package embed

// Sys completes Go's fs.FileInfo, which has a Sys method; GBC's io/fs
// FileInfo does not, so GBC compiles the package without it.
func (fi *fileInfo) Sys() any { return nil }
