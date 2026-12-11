package main

// A map of pointers into one slice becomes a map of indexes only while
// the slice cannot change (docs/design/0072-translator-corpus-gaps-4.md
// decision 13 (A)): a slice re-sliced, or an element replaced, while the
// map lives keeps the map of pointers, and so its error.

import "fmt"

type File struct{ Name string }

type Archive struct{ Files []*File }

func lookup(a *Archive, name string) string {
	m := make(map[string]*File)
	for _, f := range a.Files { // ERROR move "cannot copy element of non-copyable type *File out of a.Files"
		m[f.Name] = f
	}
	a.Files = a.Files[:1]
	f := m[name]
	if f == nil {
		return "missing"
	}
	return f.Name
}

func replaced(a *Archive, name string) string {
	m := make(map[string]*File)
	for _, f := range a.Files { // ERROR move "cannot copy element of non-copyable type *File out of a.Files"
		m[f.Name] = f
	}
	a.Files[0] = &File{Name: "new"}
	f := m[name]
	if f == nil {
		return "missing"
	}
	return f.Name
}

func main() {
	a := &Archive{Files: []*File{{"x"}, {"y"}}}
	fmt.Println(lookup(a, "y"))
	fmt.Println(replaced(a, "x"))
}
