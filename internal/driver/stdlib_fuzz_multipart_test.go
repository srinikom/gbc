package driver_test

import (
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"sort"
	"strings"
	"testing"
)

// multipartAnswer reads s as a multipart body with boundary "b", part
// by part (NextPart, then NextRawPart) and as a form, printing what
// each returns (the fuzz program's answer, computed by Go).
func multipartAnswer(s string) string {
	var b strings.Builder
	for raw := 0; raw < 2; raw++ {
		mr := multipart.NewReader(strings.NewReader(s), "b")
		for i := 0; i < 20; i++ {
			var p *multipart.Part
			var err error
			if raw == 1 {
				p, err = mr.NextRawPart()
			} else {
				p, err = mr.NextPart()
			}
			if err != nil {
				fmt.Fprintln(&b, "next:", err)
				break
			}
			keys := make([]string, 0, len(p.Header))
			for k := range p.Header {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Fprintf(&b, "%q=%q ", k, p.Header[k])
			}
			data, err := io.ReadAll(p)
			fmt.Fprintf(&b, "\nname=%q file=%q data=%q err=%v\n", p.FormName(), p.FileName(), data, err)
		}
	}
	mr := multipart.NewReader(strings.NewReader(s), "b")
	f, err := mr.ReadForm(8)
	if err != nil {
		fmt.Fprintln(&b, "form:", err)
		return b.String()
	}
	keys := make([]string, 0, len(f.Value))
	for k := range f.Value {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "value %q=%q\n", k, f.Value[k])
	}
	fkeys := make([]string, 0, len(f.File))
	for k := range f.File {
		fkeys = append(fkeys, k)
	}
	sort.Strings(fkeys)
	for _, k := range fkeys {
		for i := range f.File[k] {
			fh := f.File[k][i]
			file, err := fh.Open()
			if err != nil {
				fmt.Fprintln(&b, "open:", err)
				continue
			}
			data, err := io.ReadAll(file)
			file.Close()
			fmt.Fprintf(&b, "file %q %q %d %q %v\n", k, fh.Filename, fh.Size, data, err)
		}
	}
	f.RemoveAll()
	return b.String()
}

// FuzzMultipart: mime/multipart reads arbitrary bodies part by part
// and as a form to Go's headers, bytes and errors (M75 T4). Run with
// go test ./internal/driver -run '^$' -fuzz FuzzMultipart.
func FuzzMultipart(f *testing.F) {
	for _, s := range []string{
		"--b\r\nContent-Disposition: form-data; name=\"a\"\r\n\r\nvalue\r\n--b--\r\n",
		"pre\r\n--b\r\nContent-Disposition: form-data; name=\"f\"; filename=\"x.txt\"\r\n\r\nfile data\r\n--b\r\n\r\nnameless\r\n--b--",
		"--b\nA: 1\n\nlf\n--b--\n",
		"--b\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nq=3D=\r\n--b--",
		"--b\r\n\r\n--bb\r\n--b-\r\n--b",
		"",
	} {
		f.Add(s)
	}
	c := startCoproc(f, "multipart", multipartFuzzProg)
	f.Fuzz(func(t *testing.T, s string) {
		got := c.ask(t, hex.EncodeToString([]byte(s)))
		if want := multipartAnswer(s); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", s, got, want)
		}
	})
}

const multipartFuzzProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"sort"
	"strings"
)

func parts(b *strings.Builder, s string, raw bool) {
	sr := strings.NewReader(s)
	mr := multipart.NewReader(sr, "b")
	for i := 0; i < 20; i++ {
		var p *multipart.Part
		var err error
		if raw {
			p, err = mr.NextRawPart()
		} else {
			p, err = mr.NextPart()
		}
		if err != nil {
			fmt.Fprintln(b, "next:", err)
			break
		}
		keys := make([]string, 0, len(p.Header))
		for k := range p.Header {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(b, "%q=%q ", k, p.Header[k])
		}
		data, err := io.ReadAll(p)
		fmt.Fprintf(b, "\nname=%q file=%q data=%q err=%v\n", p.FormName(), p.FileName(), data, err)
	}
}

func file(b *strings.Builder, k string, fh *multipart.FileHeader) {
	f, err := fh.Open()
	if err != nil {
		fmt.Fprintln(b, "open:", err)
		return
	}
	data, err := io.ReadAll(f)
	f.Close()
	fmt.Fprintf(b, "file %q %q %d %q %v\n", k, fh.Filename, fh.Size, data, err)
}

func form(b *strings.Builder, s string) {
	sr := strings.NewReader(s)
	mr := multipart.NewReader(sr, "b")
	f, err := mr.ReadForm(8)
	if err != nil {
		fmt.Fprintln(b, "form:", err)
		return
	}
	keys := make([]string, 0, len(f.Value))
	for k := range f.Value {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(b, "value %q=%q\n", k, f.Value[k])
	}
	fkeys := make([]string, 0, len(f.File))
	for k := range f.File {
		fkeys = append(fkeys, k)
	}
	sort.Strings(fkeys)
	for _, k := range fkeys {
		for i := range f.File[k] {
			file(b, k, f.File[k][i])
		}
	}
	f.RemoveAll()
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		var b strings.Builder
		parts(&b, string(data), false)
		parts(&b, string(data), true)
		form(&b, string(data))
		fmt.Print(b.String())
		fmt.Println(".")
	}
}
`
