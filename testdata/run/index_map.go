// gocompat

// A local map of pointers into one slice becomes a map of indexes, and a
// local closure passed to a func(...) parameter of a defined function
// type borrows (docs/design/0072-translator-corpus-gaps-4.md decision
// 13 (A)): x/mod/sumdb/dirhash's HashZip over a zip written to a
// temporary file (zfiles lookups, a missing name's error, a duplicate
// name whose last entry wins) and HashDir's osOpen closure capturing dir
// and prefix, both through a Hash-typed parameter.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Hash func(files []string, open func(string) (io.ReadCloser, error)) (string, error)

func Hash1(files []string, open func(string) (io.ReadCloser, error)) (string, error) {
	h := sha256.New()
	files = append([]string(nil), files...)
	slices.Sort(files)
	for _, file := range files {
		if strings.Contains(file, "\n") {
			return "", errors.New("dirhash: filenames with newlines are not supported")
		}
		r, err := open(file)
		if err != nil {
			return "", err
		}
		hf := sha256.New()
		_, err = io.Copy(hf, r)
		r.Close()
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%x  %s\n", hf.Sum(nil), file)
	}
	return fmt.Sprintf("h1:%x", h.Sum(nil)), nil
}

// List prints what it opens: the names and contents.
func List(files []string, open func(string) (io.ReadCloser, error)) (string, error) {
	var b strings.Builder
	for _, file := range files {
		r, err := open(file)
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s=%q;", file, data)
	}
	return b.String(), nil
}

func HashDir(dir, prefix string, hash Hash) (string, error) {
	files := []string{prefix + "/a.txt", prefix + "/sub/b.txt"}
	osOpen := func(name string) (io.ReadCloser, error) {
		return os.Open(filepath.Join(dir, strings.TrimPrefix(name, prefix)))
	}
	return hash(files, osOpen)
}

func HashZip(zipfile string, hash Hash) (string, error) {
	z, err := zip.OpenReader(zipfile)
	if err != nil {
		return "", err
	}
	defer z.Close()
	var files []string
	zfiles := make(map[string]*zip.File)
	for _, file := range z.File {
		files = append(files, file.Name)
		zfiles[file.Name] = file
	}
	zipOpen := func(name string) (io.ReadCloser, error) {
		f := zfiles[name]
		if f == nil {
			return nil, fmt.Errorf("file %q not found in zip", name)
		}
		return f.Open()
	}
	return hash(files, zipOpen)
}

// Missing asks for a name the zip does not have.
func Missing(zipfile string) (string, error) {
	z, err := zip.OpenReader(zipfile)
	if err != nil {
		return "", err
	}
	defer z.Close()
	zfiles := map[string]*zip.File{}
	for i, file := range z.File {
		zfiles[file.Name] = file
		_ = i
	}
	open := func(name string) (io.ReadCloser, error) {
		f := zfiles[name]
		if f == nil {
			return nil, fmt.Errorf("file %q not found in zip", name)
		}
		return f.Open()
	}
	return List([]string{"a.txt", "nope.txt"}, open)
}

func writeZip(path string, entries [][2]string) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	w := zip.NewWriter(out)
	for _, e := range entries {
		f, err := w.Create(e[0])
		if err != nil {
			return err
		}
		if _, err := f.Write([]byte(e[1])); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	return out.Close()
}

func main() {
	dir, err := os.MkdirTemp("", "indexmap")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(dir)
	zipfile := filepath.Join(dir, "m.zip")
	err = writeZip(zipfile, [][2]string{{"a.txt", "alpha"}, {"sub/b.txt", "beta"}, {"a.txt", "again"}})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(HashZip(zipfile, Hash1))
	fmt.Println(HashZip(zipfile, List))
	fmt.Println(Missing(zipfile))
	_, err = HashZip(filepath.Join(dir, "none.zip"), List)
	fmt.Println(err != nil)

	tree := filepath.Join(dir, "tree")
	if err := os.MkdirAll(filepath.Join(tree, "sub"), 0o755); err != nil {
		fmt.Println(err)
		return
	}
	os.WriteFile(filepath.Join(tree, "a.txt"), []byte("alpha"), 0o644)
	os.WriteFile(filepath.Join(tree, "sub", "b.txt"), []byte("beta"), 0o644)
	fmt.Println(HashDir(tree, "mod@v1", Hash1))
	fmt.Println(HashDir(tree, "mod@v1", List))
	os.Remove(filepath.Join(tree, "sub", "b.txt"))
	_, err = HashDir(tree, "mod@v1", List)
	fmt.Println(err != nil)
}
