package driver_test

import "testing"

// TestStdDifferentialMultipart: mime/multipart (M75 T4): Writer output
// (SetBoundary and its errors, fields, files, CreatePart headers,
// FormDataContentType, Close, writing to a finished part), Reader over
// Writer-made and hand-written bodies (quoted-printable parts,
// preamble and epilogue, LF line ends, malformed boundaries, truncated
// bodies, an empty boundary), NextRawPart, Part.FormName/FileName and
// ReadForm values and files (FileHeader.Open, Read/ReadAt/Seek, limits).
func TestStdDifferentialMultipart(t *testing.T) {
	goDiffRun(t, multipartProg)
}

const multipartProg = `package main

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/textproto"
	"sort"
	"strings"
)

func readAll(body, boundary string, raw bool) {
	fmt.Printf("read %q (boundary %q raw %v)\n", body, boundary, raw)
	sr := strings.NewReader(body)
	mr := multipart.NewReader(sr, boundary)
	for i := 0; i < 10; i++ {
		var p *multipart.Part
		var err error
		if raw {
			p, err = mr.NextRawPart()
		} else {
			p, err = mr.NextPart()
		}
		if err != nil {
			fmt.Println("  next:", err)
			return
		}
		keys := make([]string, 0, len(p.Header))
		for k := range p.Header {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("  %s=%q", k, p.Header[k])
		}
		data, err := io.ReadAll(p)
		fmt.Printf("\n  name=%q file=%q data=%q err=%v\n", p.FormName(), p.FileName(), data, err)
		n, err := p.Read(make([]byte, 4))
		fmt.Println("  again", n, err, p.Close())
	}
}

func form(body, boundary string, maxMemory int64) {
	fmt.Printf("form %q maxMemory %d\n", body, maxMemory)
	sr := strings.NewReader(body)
	mr := multipart.NewReader(sr, boundary)
	f, err := mr.ReadForm(maxMemory)
	if err != nil {
		fmt.Println("  error:", err)
		return
	}
	keys := make([]string, 0, len(f.Value))
	for k := range f.Value {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  value %s=%q\n", k, f.Value[k])
	}
	fkeys := make([]string, 0, len(f.File))
	for k := range f.File {
		fkeys = append(fkeys, k)
	}
	sort.Strings(fkeys)
	for _, k := range fkeys {
		for i := range f.File[k] {
			showFile(k, f.File[k][i])
		}
	}
	fmt.Println("  RemoveAll", f.RemoveAll())
}

func showFile(k string, fh *multipart.FileHeader) {
	{
		{
			fmt.Printf("  file %s: %q size %d type %q\n", k, fh.Filename, fh.Size, fh.Header.Get("Content-Type"))
			file, err := fh.Open()
			if err != nil {
				fmt.Println("  open:", err)
				return
			}
			data, err := io.ReadAll(file)
			fmt.Printf("    %q %v\n", data, err)
			buf := make([]byte, 3)
			n, err := file.ReadAt(buf, 2)
			fmt.Printf("    ReadAt %d %q %v\n", n, buf[:n], err)
			off, err := file.Seek(-2, io.SeekEnd)
			fmt.Println("    Seek", off, err)
			n, err = file.Read(buf)
			fmt.Printf("    Read %d %q %v\n", n, buf[:n], err)
			_, err = file.Seek(0, 9)
			fmt.Println("    bad whence", err != nil) // Go: an *os.File error when the file is on disk
			fmt.Println("    Close", file.Close())
		}
	}
}

func main() {
	// Writer
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fmt.Println(len(mw.Boundary()))
	for _, b := range []string{"", strings.Repeat("x", 71), "bad\x00", "trailing ", "a b", "ok-boundary_1"} {
		fmt.Printf("SetBoundary(%q): %v\n", b, mw.SetBoundary(b))
	}
	fmt.Println(mw.Boundary(), mw.FormDataContentType())
	fmt.Println(mw.SetBoundary("q(uote)d"), mw.FormDataContentType())
	fmt.Println(mw.SetBoundary("BOUNDARY"))
	fmt.Println(mw.WriteField("name", "value one"))
	fmt.Println(mw.WriteField("quote\"d\r\n", ""))
	w, err := mw.CreateFormFile("upload", "dir/file \"a\".txt")
	fmt.Println(err)
	w.Write([]byte("file "))
	w.Write([]byte("contents\r\n--BOUNDARY-not\r\n"))
	h := make(textproto.MIMEHeader)
	h.Set("Content-Type", "text/plain")
	h.Add("X-Multi", "1")
	h.Add("X-Multi", "2")
	h.Set("Content-Transfer-Encoding", "quoted-printable")
	w2, err := mw.CreatePart(h)
	fmt.Println(err)
	w2.Write([]byte("caf=C3=A9 soft=\r\nbreak"))
	n, err := w.Write([]byte("late"))
	fmt.Println("finished part:", n, err)
	fmt.Println(mw.SetBoundary("other"))
	fmt.Println(mw.Close())
	body := buf.String()
	fmt.Printf("%q\n", body)
	readAll(body, "BOUNDARY", false)
	readAll(body, "BOUNDARY", true)
	form(body, "BOUNDARY", 1<<20)
	form(body, "BOUNDARY", 0)
	form(body, "BOUNDARY", -1)
	fmt.Println(multipart.FileContentDisposition("f\"x", "a\\b"))

	var empty bytes.Buffer
	ew := multipart.NewWriter(&empty)
	ew.SetBoundary("E")
	fmt.Println(ew.Close())
	fmt.Printf("%q\n", empty.String())
	fp, _ := ew.CreateFormField("after")
	fp.Write([]byte("x"))
	ew.Close()
	fmt.Printf("%q\n", empty.String())

	for _, c := range []struct{ body, boundary string }{
		{"preamble\r\n--b\r\nA: 1\r\n\r\none\r\n--b\r\n\r\ntwo\r\n--b--\r\nepilogue", "b"},
		{"--b\nA: 1\n\nlf body\n--b--\n", "b"},
		{"--b  \r\nA: x\r\n\r\nspaces after boundary\r\n--b--  \r\n", "b"},
		{"--b\r\n\r\nno end", "b"},
		{"--b\r\n\r\nalmost\r\n--b", "b"},
		{"--b\r\n\r\nalmost\r\n--b-", "b"},
		{"--b\r\n\r\ndata\r\n--bb\r\nmore\r\n--b--", "b"},
		{"--b\r\nbad header\r\n\r\nx\r\n--b--", "b"},
		{"--b\r\n x: folded first\r\n\r\nx\r\n--b--", "b"},
		{"--b\r\n\r\none\r\n--b--", ""},
		{"no boundary at all", "b"},
		{"", "b"},
		{"--b--", "b"},
		{"--b\r\n\r\nx\r\n--b\r\njunk", "b"},
		{"--b\r\n\r\n--b--", "b"},
		{"--b\r\n\r\nx\r\n--b\r\n\r\ny\r\n--b--garbage", "b"},
		{"--b\r\nContent-Transfer-Encoding: Quoted-Printable\r\n\r\na=3Db=\r\nc=ZZ\r\n--b--", "b"},
		{"--b\r\nContent-Disposition: form-data; name=\"f\"; filename=\"C:\\\\dir\\\\x.txt\"\r\n\r\nwin\r\n--b--", "b"},
		{"--b\r\nContent-Disposition: attachment; name=\"n\"\r\n\r\nnot form\r\n--b--", "b"},
		{"--b\r\nContent-Disposition: form-data; name\r\n\r\nbad disposition\r\n--b--", "b"},
		{"--b\r\n\r\n" + strings.Repeat("y", 5000) + "\r\n--b--", "b"},
		{"--b\r\n\r\n" + strings.Repeat("z\r\n-", 2000) + "\r\n--b--", "b"},
	} {
		readAll(c.body, c.boundary, false)
	}

	form("--b\r\nContent-Disposition: form-data; name=\"a\"\r\n\r\n1\r\n--b\r\nContent-Disposition: form-data; name=\"a\"\r\n\r\n2\r\n--b\r\nContent-Disposition: form-data\r\n\r\nnameless\r\n--b\r\nContent-Disposition: form-data; name=\"f\"; filename=\"f.bin\"\r\nContent-Type: application/x\r\n\r\n0123456789\r\n--b--\r\n", "b", 4)
	form("--b\r\nContent-Disposition: form-data; name=\"big\"\r\n\r\n"+strings.Repeat("v", 100)+"\r\n--b--", "b", -(10<<20)+50)
	form("--b\r\nContent-Disposition: form-data; name=\"x\"\r\n\r\nv\r\n--b\r\n\r\nbroken", "b", 100)
	many := ""
	for i := 0; i < 1001; i++ {
		many += "--b\r\n\r\n.\r\n"
	}
	form(many+"--b--", "b", 100)
	fmt.Println(multipart.ErrMessageTooLarge)
}
`
