// gocompat
package main

// Everyday mail and web text (M70): a Content-Type parsed and rebuilt
// with mime, file types by extension, an encoded Subject header, a
// quoted-printable body encoded and decoded, and HTML escaping.

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/quotedprintable"
	"sort"
	"strings"
)

func main() {
	mt, params, err := mime.ParseMediaType(`multipart/mixed; boundary="==b0und=="; charset=UTF-8`)
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println(mt, keys, params["boundary"], err)
	fmt.Println(mime.FormatMediaType("attachment", map[string]string{"filename": "report 2026.pdf"}))
	for _, f := range []string{"index.html", "logo.PNG", "data.json", "notes.unknownext"} {
		ext := f[strings.LastIndex(f, "."):]
		fmt.Printf("%s: %q\n", f, mime.TypeByExtension(ext))
	}

	subject := mime.QEncoding.Encode("utf-8", "Grüße aus Zürich")
	fmt.Println("Subject:", subject)
	dec := new(mime.WordDecoder)
	plain, err := dec.DecodeHeader("Subject: " + subject)
	fmt.Println(plain, err)

	var body bytes.Buffer
	qw := quotedprintable.NewWriter(&body)
	qw.Write([]byte("Price: 10€ = ten euros.\nA long line " + strings.Repeat("x", 80) + " end.\n"))
	qw.Close()
	fmt.Print(body.String())
	decoded, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body.String())))
	fmt.Printf("%q %v\n", decoded, err)

	esc := html.EscapeString(`<a href="x?a=1&b=2">Tom's & Jerry's</a>`)
	fmt.Println(esc)
	fmt.Println(html.UnescapeString(esc + " &eacute;&#233;&copy;"))
}
