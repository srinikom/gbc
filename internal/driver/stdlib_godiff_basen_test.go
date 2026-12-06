package driver_test

import "testing"

// TestStdDifferentialBaseN: encoding/base32, encoding/ascii85 and
// encoding/pem (M70 T4), lowered from Go's source. base32: the standard
// and hex alphabets, without padding, with a custom padding and a
// custom alphabet, Encode/EncodeToString/Decode/DecodeString/
// AppendEncode/AppendDecode, and corrupt input (bad padding, short
// input, invalid symbols, newlines, data after padding); ascii85:
// Encode with the 'z' abbreviation, Decode with and without flush over
// malformed input; pem: Encode/EncodeToMemory with sorted headers and
// Proc-Type first, an invalid header key, Decode of consecutive blocks
// with junk between them and of malformed blocks (mismatched END,
// bad base64, CRLF, missing END, empty blocks).
func TestStdDifferentialBaseN(t *testing.T) {
	src := `package main

import (
	"bytes"
	"encoding/ascii85"
	"encoding/base32"
	"encoding/pem"
	"fmt"
	"strings"
)

func b32enc(i int, e *base32.Encoding) {
	ins := []string{"", "f", "fo", "foo", "foob", "fooba", "foobar", "\x00\xff\x10 hello, world \x80"}
	for _, s := range ins {
		enc := e.EncodeToString([]byte(s))
		dst := make([]byte, e.EncodedLen(len(s)))
		e.Encode(dst, []byte(s))
		dec, err := e.DecodeString(enc)
		buf := make([]byte, e.DecodedLen(len(enc)))
		n, err2 := e.Decode(buf, []byte(enc))
		fmt.Printf("%d %q %s %v %q %v %d %q %v\n", i, s, enc, string(dst) == enc, dec, err, n, buf[:n], err2)
	}
	fmt.Println(e.AppendEncode([]byte("x:"), []byte("hi")))
	a, err := e.AppendDecode([]byte("y:"), []byte(e.EncodeToString([]byte("hey"))))
	fmt.Println(a, err)
}

func b32bad(e *base32.Encoding) {
	bad := []string{"MZXW6===", "MZXW6YQ=", "MZXW6YTB", "MZXW6YT", "MZ======", "M=======", "MZXW6=Y=", "MZXW\n6YTB\r\nOI======", "!!!!!!!!", "MZXW6YTBOI======MZXW6YTBOI======", "MZXW6YTBOI=====", "========"}
	for _, s := range bad {
		d, err := e.DecodeString(s)
		fmt.Printf("%q %q %v\n", s, d, err)
	}
}

func b32() {
	b32enc(0, base32.StdEncoding)
	b32enc(1, base32.HexEncoding)
	b32enc(2, base32.StdEncoding.WithPadding(base32.NoPadding))
	b32enc(3, base32.HexEncoding.WithPadding('*'))
	b32enc(4, base32.NewEncoding("ybndrfg8ejkmcpqxot1uwisza345h769"))
	b32bad(base32.StdEncoding)
	b32bad(base32.HexEncoding)
	b32bad(base32.StdEncoding.WithPadding(base32.NoPadding))
	fmt.Println(base32.CorruptInputError(5).Error())
}

func a85() {
	ins := []string{"", "\x00", "\x00\x00\x00\x00", "\x00\x00\x00\x00\x00", "Man ", "Man is", "hello, world", strings.Repeat("\xff", 9), "    "}
	for _, s := range ins {
		dst := make([]byte, ascii85.MaxEncodedLen(len(s)))
		n := ascii85.Encode(dst, []byte(s))
		out := make([]byte, len(s)+8)
		nd, ns, err := ascii85.Decode(out, dst[:n], true)
		fmt.Printf("%q %q %d %d %q %v\n", s, dst[:n], nd, ns, out[:nd], err)
	}
	bad := []string{"9jqo^", "9jqo", "9jqo^B", "z", "!!!!z", "s8W-\"", "s8W-#", "uuuuu", "9j qo\n^", "abc~>", "9jqo^Bl", "\x7f"}
	for _, s := range bad {
		out := make([]byte, 32)
		nd, ns, err := ascii85.Decode(out, []byte(s), true)
		nd2, ns2, err2 := ascii85.Decode(out, []byte(s), false)
		fmt.Printf("%q %d %d %v | %d %d %v\n", s, nd, ns, err, nd2, ns2, err2)
	}
}

func pems() {
	blocks := []*pem.Block{
		{Type: "TEST", Bytes: []byte("hello")},
		{Type: "CERTIFICATE", Bytes: bytes.Repeat([]byte{0, 1, 2, 250, 251}, 30)},
		{Type: "RSA PRIVATE KEY", Headers: map[string]string{"Proc-Type": "4,ENCRYPTED", "DEK-Info": "DES-EDE3-CBC,ABC", "Zed": "z", "Alpha": "a"}, Bytes: bytes.Repeat([]byte("k"), 48)},
		{Type: "EMPTY"},
		{Type: "BAD", Headers: map[string]string{"a:b": "c"}},
	}
	var all []byte
	for _, b := range blocks {
		m := pem.EncodeToMemory(b)
		fmt.Printf("%q\n", m)
		var w bytes.Buffer
		fmt.Println(pem.Encode(&w, b), bytes.Equal(w.Bytes(), m))
		all = append(all, m...)
		all = append(all, "junk between\n"...)
	}
	rest := all
	for {
		p, r := pem.Decode(rest)
		if p == nil {
			fmt.Printf("rest %q\n", r)
			break
		}
		fmt.Printf("%s %v %d %x\n", p.Type, p.Headers, len(p.Bytes), p.Bytes[:min(8, len(p.Bytes))])
		rest = r
	}
	odd := []string{
		"-----BEGIN X-----\nAAAA\n-----END X-----\n",
		"-----BEGIN X-----\nAAAA\n-----END Y-----\n",
		"-----BEGIN X-----\nAA!A\n-----END X-----\n",
		"-----BEGIN X-----\nK: v\n\nAAAA\n-----END X-----",
		"-----BEGIN X-----\r\nK: v\r\n continued\r\n\r\nAA AA\t\r\n-----END X-----\r\n",
		"-----BEGIN X-----\nAAAA",
		"no pem here",
		"-----BEGIN X----\nAAAA\n-----END X-----\n",
		"x\n-----BEGIN A-----\n-----END A-----\n-----BEGIN B-----\nQkI=\n-----END B-----\ntail",
	}
	for _, s := range odd {
		p, r := pem.Decode([]byte(s))
		if p == nil {
			fmt.Printf("nil %q\n", r)
			continue
		}
		fmt.Printf("%s %v %q %q\n", p.Type, p.Headers, p.Bytes, r)
	}
}

func main() {
	b32()
	a85()
	pems()
}
`
	goDiffRun(t, src)
}
