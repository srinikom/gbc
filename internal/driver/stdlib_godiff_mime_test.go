package driver_test

import "testing"

// TestStdDifferentialMime: mime and mime/quotedprintable (M70 T7),
// lowered from Go's source. TypeByExtension over 28 extensions (case,
// non-ASCII, the machine's MIME database as Go reads it: both programs
// load the same files), ExtensionsByType, AddExtensionType (charset
// defaulting, errors, overriding a built-in); ParseMediaType over 21
// values (quoting, RFC 2231 continuations and charsets, duplicates,
// malformed input) and FormatMediaType; WordEncoder Q/B (splitting
// long words) and WordDecoder Decode/DecodeHeader (charsets, malformed
// words); quotedprintable Reader over 20 inputs (soft breaks, invalid
// escapes, lines past bufio's 4096 bytes) with plain, one-byte,
// data-with-EOF and timeout readers, Writer text and binary modes,
// chunked writes and failing writers.
func TestStdDifferentialMime(t *testing.T) {
	goDiffRun(t, mimeDiffProg)
}

const mimeDiffProg = `package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"sort"
	"strings"
	"testing/iotest"
)

func types() {
	exts := []string{".html", ".HTML", ".Html", ".png", ".PNG", ".jpg", ".js", ".json", ".css", ".txt", ".svg", ".wasm", ".pdf", ".zip", ".gz", ".xlsx", ".mp4", ".webp", ".nosuch", "", "html", ".É", ".tar", ".deb", ".py", ".go", ".c", ".md"}
	for i := range exts {
		fmt.Printf("%q => %q\n", exts[i], mime.TypeByExtension(exts[i]))
	}
	typs := []string{"text/html", "image/jpeg", "image/png", "application/json", "text/plain; charset=utf-8", "application/x-nosuch", "bad type", "", "TEXT/HTML", "audio/ogg"}
	for i := range typs {
		e, err := mime.ExtensionsByType(typs[i])
		fmt.Printf("%q => %q %v\n", typs[i], e, err)
	}
	adds := [][2]string{{".gbc", "text/x-gbc"}, {".GBX", "application/x-gbx"}, {"nodot", "text/plain"}, {".bad", "not a type"}, {".gbt", "text/x-gbc; charset=latin1"}, {".html", "text/x-mine"}}
	for i := range adds {
		err := mime.AddExtensionType(adds[i][0], adds[i][1])
		fmt.Println(adds[i][0], err)
	}
	for _, x := range []string{".gbc", ".GBC", ".gbx", ".GBX", ".gbt", ".html", ".HTML"} {
		fmt.Printf("%q => %q\n", x, mime.TypeByExtension(x))
	}
	for _, t := range []string{"text/x-gbc", "application/x-gbx", "text/x-mine", "text/html"} {
		e, err := mime.ExtensionsByType(t)
		fmt.Printf("%q => %q %v\n", t, e, err)
	}
}

func media() {
	vs := []string{
		"text/html",
		"text/html; charset=utf-8",
		"Text/HTML; Charset=\"UTF-8\"",
		"form-data; name=\"file\"; filename=\"a b.txt\"",
		"attachment; filename*=UTF-8''na%C3%AFve%20file.txt",
		"attachment; filename*0=\"foo.\"; filename*1=\"html\"",
		"attachment; filename*0*=us-ascii'en'This%20is%20even%20more%20; filename*1*=%2A%2A%2Afun%2A%2A%2A%20; filename*2=\"isn't it!\"",
		"text/plain; a=1; a=2",
		"text/plain; =x",
		"text/",
		"/plain",
		"",
		"inline",
		"text/plain;;",
		"text/plain; charset",
		"message/external-body; access-type=URL; URL=\"ftp://x/y\"",
		"text/plain; x=\"a\\\"b\"",
		"multipart/mixed; boundary=\"----=_Part_0\"",
		"application/x-stuff; title*=us-ascii'en-us'This%20is%20%2A%2A%2Afun%2A%2A%2A",
		"text/plain; param=\"unterminated",
		"text/plain; charset=\xff",
	}
	for i := range vs {
		mt, params, err := mime.ParseMediaType(vs[i])
		keys := make([]string, 0, len(params))
		for k := range params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var sb strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&sb, "%s=%q ", k, params[k])
		}
		fmt.Printf("%q: %q [%s] %v %v\n", vs[i], mt, sb.String(), err, errors.Is(err, mime.ErrInvalidMediaParameter))
	}
	fmts := []struct {
		t string
		p map[string]string
	}{
		{"text/html", nil},
		{"text/html", map[string]string{"charset": "utf-8"}},
		{"attachment", map[string]string{"filename": "a b.txt", "size": "10"}},
		{"attachment", map[string]string{"filename": "naïve.txt"}},
		{"Text/Plain", map[string]string{"Q": "a\"b\\c"}},
		{"bad type", nil},
		{"text/plain", map[string]string{"bad key": "x"}},
		{"text/plain", map[string]string{"empty": ""}},
		{"text/plain", map[string]string{"z": "1", "a": "2", "m": "3"}},
	}
	for i := range fmts {
		fmt.Printf("%q\n", mime.FormatMediaType(fmts[i].t, fmts[i].p))
	}
}

func words() {
	ins := []string{"", "hello", "héllo wörld", "=?x?=", strings.Repeat("ü", 40), "tab\there", "a_b c", "trailing ", strings.Repeat("ab", 50) + "é"}
	for i := range ins {
		fmt.Printf("%q %q %q\n", mime.QEncoding.Encode("utf-8", ins[i]), mime.BEncoding.Encode("UTF-8", ins[i]), mime.QEncoding.Encode("iso-8859-1", ins[i]))
	}
	var d mime.WordDecoder
	ws := []string{
		"=?UTF-8?Q?h=C3=A9llo_w=C3=B6rld?=",
		"=?utf-8?b?aMOpbGxv?=",
		"=?ISO-8859-1?Q?caf=E9?=",
		"=?US-ASCII?Q?a=FFb?=",
		"=?UTF-8?X?abc?=",
		"=?UTF-8?Q?bad=ZZ?=",
		"=?UTF-8?B?!!!?=",
		"=?windows-1252?Q?x?=",
		"not encoded",
		"=?UTF-8?Q??=",
		"=??Q?x?=",
	}
	for i := range ws {
		s, err := d.Decode(ws[i])
		fmt.Printf("%q %v\n", s, err)
	}
	hs := []string{
		"Subject: =?UTF-8?Q?h=C3=A9llo?= =?UTF-8?Q?_w=C3=B6rld?= tail",
		"=?ISO-8859-1?Q?a?= b =?ISO-8859-1?Q?c?=",
		"plain header",
		"=?UTF-8?Q?broken",
		"=?UTF-8?Q?a?==?UTF-8?Q?b?=",
		"=?unknown?Q?x?= after",
		"",
	}
	for i := range hs {
		s, err := d.DecodeHeader(hs[i])
		fmt.Printf("%q %v\n", s, err)
	}
}

func qpRead(in string, one bool) {
	sr := strings.NewReader(in)
	if one {
		ob := iotest.OneByteReader(sr)
		qr := quotedprintable.NewReader(ob)
		b, err := io.ReadAll(qr)
		fmt.Printf("%q %v\n", b, err)
		return
	}
	qr := quotedprintable.NewReader(sr)
	b, err := io.ReadAll(qr)
	fmt.Printf("%q %v\n", b, err)
}

func qp() {
	ins := []string{
		"",
		"foo bar",
		"foo bar=3D",
		"foo bar=\n",
		"foo bar=\r\nbaz",
		"foo=bar",
		"foo=4",
		"foo=4x",
		"foo=\n bar",
		"foo   \nbar\t\r\n",
		"foo=  \nbar",
		"foo=XYZ",
		"=\n=\n=",
		"caf\xe9 \x01",
		"a=4=1",
		"soft=  x\n",
		"line=\r\n" + strings.Repeat("x", 5000) + "\n",
		strings.Repeat("y", 4100),
		"tab\tend\t\n=41=42=43\n",
		"=E2=82=AC 100\n",
	}
	for i := range ins {
		qpRead(ins[i], false)
		qpRead(ins[i], true)
	}
	r := quotedprintable.NewReader(iotest.DataErrReader(strings.NewReader("ab=3Dc\nd")))
	buf := make([]byte, 3)
	for k := 0; k < 6; k++ {
		n, err := r.Read(buf)
		fmt.Printf("%d %q %v\n", n, buf[:n], err)
	}
	r2 := quotedprintable.NewReader(iotest.TimeoutReader(strings.NewReader("abc\ndef\n")))
	b2, err := io.ReadAll(r2)
	fmt.Printf("%q %v\n", b2, err)

	outs := []string{
		"",
		"foo bar",
		"foo bar=baz",
		"foo bar \nbaz\t",
		"crlf\r\nlf\nlone\rcr",
		"héllo wörld € 100",
		strings.Repeat("a", 200),
		strings.Repeat("é", 60),
		strings.Repeat("ab ", 40) + "\n" + strings.Repeat("=", 30),
		"\x00\x01\xff binary\n",
		"trailing space ",
		"trailing tab\t",
	}
	for i := range outs {
		for _, bin := range []bool{false, true} {
			var b bytes.Buffer
			w := quotedprintable.NewWriter(&b)
			w.Binary = bin
			n, err := w.Write([]byte(outs[i]))
			cerr := w.Close()
			fmt.Printf("%d %v %v %q\n", n, err, cerr, b.String())
		}
	}
	var b bytes.Buffer
	w := quotedprintable.NewWriter(&b)
	for _, c := range []string{"ab", "c ", "\n", strings.Repeat("x", 80), " ", "=", "\r", "\n", "end"} {
		w.Write([]byte(c))
	}
	w.Close()
	fmt.Printf("%q\n", b.String())
	for _, lim := range []int{0, 5, 80} {
		fw := failW{limit: lim}
		w := quotedprintable.NewWriter(&fw)
		n, err := w.Write([]byte(strings.Repeat("line of text\n", 10)))
		cerr := w.Close()
		fmt.Printf("%d %v %v %q\n", n, err, cerr, fw.got.String())
	}
}

// failW fails after limit bytes (a shared Write, as GBC's borrowed
// writers need).
type failW struct {
	limit int
	got   bytes.Buffer
}

func (f *failW) Write(p []byte) (int, error) {
	left := f.limit - f.got.Len()
	if len(p) > left {
		f.got.Write(p[:left])
		return left, errors.New("disk full")
	}
	f.got.Write(p)
	return len(p), nil
}

func main() {
	types()
	media()
	words()
	qp()
}
`
