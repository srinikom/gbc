// gocompat
// archive/tar and archive/zip (M71); verified against Go by
// TestStdDifferentialTar and Zip. A release bundle of files written as a
// tar archive and a zip archive into buffers, listed and read back.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"time"
)

type file struct {
	name string
	body string
}

var files = []file{
	{"README.md", "# demo\n"},
	{"bin/tool", "#!/bin/sh\necho tool\n"},
	{"docs/notes.txt", "notes notes notes notes notes\n"},
}

var mtime = time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)

func readAll(r io.Reader) string {
	var b bytes.Buffer
	p := make([]byte, 16)
	for {
		n, err := r.Read(p)
		b.Write(p[:n])
		if err != nil {
			return b.String()
		}
	}
}

func writeTar() []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, f := range files {
		hdr := &tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), ModTime: mtime, Format: tar.FormatPAX}
		if err := tw.WriteHeader(hdr); err != nil {
			fmt.Println("tar header:", err)
		}
		tw.Write([]byte(f.body))
	}
	if err := tw.Close(); err != nil {
		fmt.Println("tar close:", err)
	}
	return buf.Bytes()
}

func listTar(data []byte) {
	var src io.Reader = bytes.NewReader(data)
	tr := tar.NewReader(src)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Println("tar:", err)
			return
		}
		fmt.Printf("tar %s %o %d %q\n", hdr.Name, hdr.Mode, hdr.Size, readAll(tr))
	}
}

func writeZip() []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, f := range files {
		method := zip.Deflate
		if i == 0 {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: method, Modified: mtime})
		if err != nil {
			fmt.Println("zip header:", err)
			continue
		}
		w.Write([]byte(f.body))
	}
	zw.SetComment("release 1.0")
	if err := zw.Close(); err != nil {
		fmt.Println("zip close:", err)
	}
	return buf.Bytes()
}

func listZip(data []byte) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		fmt.Println("zip:", err)
		return
	}
	fmt.Println("zip comment:", zr.Comment)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			fmt.Println("open:", err)
			continue
		}
		fmt.Printf("zip %s method %d %d->%d crc %08x %q\n", f.Name, f.Method, f.UncompressedSize64, f.CompressedSize64, f.CRC32, readAll(rc))
		rc.Close()
	}
}

func main() {
	t := writeTar()
	fmt.Println("tar bytes:", len(t))
	listTar(t)
	z := writeZip()
	fmt.Println("zip bytes:", len(z))
	listZip(z)
	_, err := zip.NewReader(bytes.NewReader(z[:20]), 20)
	fmt.Println("truncated:", err, err == zip.ErrFormat)
}
