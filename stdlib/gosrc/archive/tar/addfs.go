// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tar

import (
	"errors"
	"io"
	"io/fs"
)

// headerWriter is what AddFS uses of a Writer (GBC: the Writer is
// declared in GBC syntax, writer_gbc.go).
type headerWriter interface {
	io.Writer
	//gbc:param hdr=ref
	WriteHeader(hdr *Header) error
}

// addFS is Go's Writer.AddFS. GBC's io/fs has no ReadLink: a symbolic
// link fails as Go's fs.ReadLink does on a file system without one.
//
//gbc:param tw=ref fsys=ref
func addFS(tw headerWriter, fsys fs.FS) error {
	return fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		linkTarget := ""
		if typ := d.Type(); typ == fs.ModeSymlink {
			return &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
		} else if !typ.IsRegular() && typ != fs.ModeDir {
			return errors.New("tar: cannot add non-regular file")
		}
		h, err := FileInfoHeader(info, linkTarget)
		if err != nil {
			return err
		}
		h.Name = name
		if d.IsDir() {
			h.Name += "/"
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}

		if !d.Type().IsRegular() {
			return nil
		}
		f, err := fsys.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	})
}
