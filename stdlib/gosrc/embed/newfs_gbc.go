//go:build gbc

package embed

// newFS builds the FS of a //go:embed variable: names are slash paths,
// directories end in "/" (only called by compiler-generated code). The
// names and contents are moved in, not copied.
func newFS(names []string, data []string) FS {
	var fsys FS
	for i := range names {
		fsys.files = append(fsys.files, file{name: take(names[i]), data: take(data[i])})
	}
	return fsys
}
