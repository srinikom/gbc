// gocompat
package main

// An upload form (M75): fields and a file written with
// mime/multipart into a buffer, read back part by part, then parsed
// again with ReadForm.

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strings"
)

func main() {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.SetBoundary("upload-boundary-42")
	mw.WriteField("title", "Holiday photos")
	mw.WriteField("tags", "beach")
	mw.WriteField("tags", "sun")
	fw, _ := mw.CreateFormFile("file", "notes.txt")
	io.WriteString(fw, "line one\nline two\n")
	h := make(textproto.MIMEHeader)
	h.Set("Content-Type", "application/json")
	h.Set("Content-Disposition", `form-data; name="meta"`)
	pw, _ := mw.CreatePart(h)
	pw.Write([]byte(`{"n":1}`))
	ct := mw.FormDataContentType()
	mw.Close()
	fmt.Println(ct, buf.Len())

	_, params, _ := mime.ParseMediaType(ct)
	data := buf.Bytes()
	mr := multipart.NewReader(bytes.NewReader(data), params["boundary"])
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Println("error:", err)
			break
		}
		b, _ := io.ReadAll(p)
		fmt.Printf("part %s file=%q type=%q %q\n", p.FormName(), p.FileName(), p.Header.Get("Content-Type"), b)
	}

	form, err := multipart.NewReader(bytes.NewReader(data), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(form.Value["title"], form.Value["tags"], form.Value["meta"])
	fh := form.File["file"][0]
	f, _ := fh.Open()
	b, _ := io.ReadAll(f)
	f.Close()
	fmt.Println(fh.Filename, fh.Size, strings.Count(string(b), "\n"))
	form.RemoveAll()

	_, err = multipart.NewReader(strings.NewReader("--x\r\nbroken"), "x").NextPart()
	fmt.Println(err != nil)
}
