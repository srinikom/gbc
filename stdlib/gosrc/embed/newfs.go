//go:build !gbc

package embed

// newFS is newfs_gbc.go's, which moves the strings in (GBC compiles
// that file instead).
//
//gbc:param names=own data=own
func newFS(names []string, data []string) FS {
	var fsys FS
	for i := range names {
		fsys.files = append(fsys.files, file{name: names[i], data: data[i]})
	}
	return fsys
}
