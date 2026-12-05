package driver_test

import "testing"

// TestStdDifferentialEncoding: encoding/base64 and encoding/hex (M41
// T3, Go's source) on pseudo-random inputs of every length up to 70,
// every encoding (standard, URL, raw, custom alphabet, custom padding,
// strict), and corrupt input (bad characters, bad padding, newlines,
// trailing bits, odd lengths), with Go's error texts.
func TestStdDifferentialEncoding(t *testing.T) {
	src := `package main

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

var corrupt = []string{"", "=", "==", "A", "AA", "AAA", "AAAA", "AA==", "AA=", "AA=A", "AAA=", "A===", "AB==", "AB=", "ABC=", "ABD=",
	"Zm9v", "Zm9vYg==", "Zm9vYg=", "Zm9vYmE=", "Zm9vYmFy", "Zm9vYmF", "Zm9v\nYmFy", "Zm9v\r\nYmFy\n", "Zm9v YmFy", "Zm9v!mFy",
	"Zm-vYm_y", "Zm+vYm/y", "////", "____", "Zm9vYg==Zm9v", "Zm9vYg==\n", "\n\n", "YQ", "YR==", "YWI", "YWJ", "YWI=", "*", "Zg**",
	"\xff\xfe", "AAAAAAAAAAAAAAAA", "AAAAAAAAAAAAAAA=", "AAAAAAAA=AAAAAAA"}

var hexIn = []string{"", "0", "00", "0g", "g0", "ff", "FF", "fF00", "abc", "abcd", "ABCDEFabcdef0123456789", "zz", "0x10", "1 2", "\xff\xff", "a\n"}

func run(e *base64.Encoding, inputs [][]byte) {
	for _, data := range inputs {
		n := len(data)
		s := e.EncodeToString(data)
		back, err := e.DecodeString(s)
		buf := make([]byte, e.EncodedLen(n))
		e.Encode(buf, data)
		dbuf := make([]byte, e.DecodedLen(len(buf)))
		k, err2 := e.Decode(dbuf, buf)
		app := e.AppendEncode([]byte("x:"), data)
		app2, err3 := e.AppendDecode([]byte("y:"), []byte(s))
		fmt.Println(s, string(buf), e.EncodedLen(n), e.DecodedLen(len(s)), hex.EncodeToString(back), err, k, hex.EncodeToString(dbuf[:k]), err2, string(app), hex.EncodeToString(app2), err3)
	}
	for _, c := range corrupt {
		back, err := e.DecodeString(c)
		fmt.Printf("%q %x %v\n", c, back, err)
	}
}

func main() {
	r := rng{88172645463325252}
	var inputs [][]byte
	for n := 0; n <= 70; n++ {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(r.next())
		}
		fmt.Println(hex.EncodeToString(data), hex.EncodedLen(n), hex.DecodedLen(n))
		if n%7 == 0 {
			fmt.Print(hex.Dump(data))
		}
		inputs = append(inputs, data)
	}
	run(base64.StdEncoding, inputs)
	run(base64.URLEncoding, inputs)
	run(base64.RawStdEncoding, inputs)
	run(base64.RawURLEncoding, inputs)
	custom := base64.NewEncoding("ZYXWVUTSRQPONMLKJIHGFEDCBAzyxwvutsrqponmlkjihgfedcba9876543210._")
	run(custom, inputs)
	run(custom.WithPadding('*'), inputs)
	run(base64.StdEncoding.Strict(), inputs)
	run(base64.RawURLEncoding.Strict(), inputs)
	run(base64.StdEncoding.WithPadding(base64.NoPadding), inputs)
	for _, h := range hexIn {
		back, err := hex.DecodeString(h)
		dst := make([]byte, hex.DecodedLen(len(h)))
		k, err2 := hex.Decode(dst, []byte(h))
		app, err3 := hex.AppendDecode([]byte("z"), []byte(h))
		fmt.Printf("%q %x %v %d %v %x %v %s\n", h, back, err, k, err2, app, err3, hex.AppendEncode([]byte("h:"), []byte(h)))
	}
	fmt.Print(hex.Dump([]byte("The quick brown fox jumps over the lazy dog.\x00\x01\x7f\x80")))
	fmt.Println(base64.CorruptInputError(7).Error(), hex.InvalidByteError('g').Error(), hex.ErrLength)
}
`
	goDiffRun(t, src)
}
