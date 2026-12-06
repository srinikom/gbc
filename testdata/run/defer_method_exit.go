// gocompat
package main

// A deferred method call on a local pointer the function never changes
// borrows it only at exit (docs/design/0066-translator-corpus-gaps-3.md
// decision 8), so the function can use the value after the defer:
// x/mod/sumdb/dirhash's defer z.Close() and range over z.File.

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
)

type item struct{ name string }

type list struct{ items []*item }

type closer struct {
	list
	closed bool
}

func (c *closer) Close() error {
	c.closed = true
	fmt.Println("closed", len(c.items))
	return nil
}

func names() []string {
	c := &closer{list: list{items: []*item{{"a"}, {"b"}}}}
	defer c.Close()
	var out []string
	for _, it := range c.items {
		out = append(out, it.name)
	}
	return out
}

func zipNames(name string) ([]string, error) {
	z, err := zip.OpenReader(name)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var files []string
	for _, file := range z.File {
		files = append(files, file.Name)
	}
	return files, nil
}

func main() {
	fmt.Println(names())
	dir, err := os.MkdirTemp("", "gbc-defer")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	name := filepath.Join(dir, "x.zip")
	f, err := os.Create(name)
	if err != nil {
		panic(err)
	}
	w := zip.NewWriter(f)
	for _, n := range []string{"one.txt", "two.txt"} {
		x, _ := w.Create(n)
		x.Write([]byte(n))
	}
	w.Close()
	f.Close()
	fmt.Println(zipNames(name))
}
