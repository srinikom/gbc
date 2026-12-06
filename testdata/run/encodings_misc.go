// gocompat
package main

// Everyday encodings (M70): a fixed-size record header written and read
// back with encoding/binary (struct, both byte orders, varints), CSV
// parsed from a string and written back, a PEM block around base32 and
// ascii85 text, and UTF-16 code units of a string with a surrogate pair.

import (
	"bytes"
	"encoding/ascii85"
	"encoding/base32"
	"encoding/binary"
	"encoding/csv"
	"encoding/pem"
	"fmt"
	"strings"
	"unicode/utf16"
)

type Header struct {
	Magic   [4]byte
	Version uint16
	Flags   uint16
	Length  uint32
	Scale   float32
	_       [4]byte
}

func pemRoundTrip(note, b32 string) {
	block := pem.Block{Type: "NOTE", Headers: map[string]string{"Base32": b32}, Bytes: []byte(note)}
	text := pem.EncodeToMemory(&block)
	fmt.Print(string(text))
	p, rest := pem.Decode(text)
	fmt.Println(p.Type, len(p.Headers["Base32"]), string(p.Bytes), len(rest))
}

func main() {
	h := Header{Magic: [4]byte{'G', 'B', 'C', '1'}, Version: 3, Flags: 0x8001, Length: 1 << 20, Scale: 0.75}
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.BigEndian, h); err != nil {
		fmt.Println("write:", err)
	}
	fmt.Printf("header %d bytes: %x\n", binary.Size(h), buf.Bytes())
	var back Header
	if err := binary.Read(bytes.NewReader(buf.Bytes()), binary.BigEndian, &back); err != nil {
		fmt.Println("read:", err)
	}
	fmt.Println(back == h, string(back.Magic[:]), back.Version, back.Length, back.Scale)
	le, _ := binary.Append(nil, binary.LittleEndian, h)
	fmt.Printf("little endian: %x\n", le)
	var vb []byte
	for _, x := range []int64{0, 1, -1, 300, -70000, 1 << 40} {
		vb = binary.AppendVarint(vb, x)
	}
	fmt.Printf("varints: %x\n", vb)
	for len(vb) > 0 {
		x, n := binary.Varint(vb)
		fmt.Print(x, " ")
		vb = vb[n:]
	}
	fmt.Println()

	in := "name,qty,note\n\"Widget, large\",3,\"says \"\"hi\"\"\"\nGadget,10,\n"
	r := csv.NewReader(strings.NewReader(in))
	records, err := r.ReadAll()
	fmt.Println(len(records), err)
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	for i := range records {
		fmt.Printf("%q\n", records[i])
		records[i] = append(records[i], fmt.Sprint(i))
	}
	w.WriteAll(records)
	fmt.Print(out.String())

	secret := []byte("GBC keeps its memory without a GC")
	b32 := base32.StdEncoding.EncodeToString(secret)
	a85 := make([]byte, ascii85.MaxEncodedLen(len(secret)))
	a85 = a85[:ascii85.Encode(a85, secret)]
	dec, err := base32.StdEncoding.DecodeString(b32)
	fmt.Println(string(dec), err)
	plain := make([]byte, len(secret))
	n, _, err := ascii85.Decode(plain, a85, true)
	fmt.Println(string(a85), string(plain[:n]), err)
	pemRoundTrip(string(secret), b32)

	units := utf16.Encode([]rune("héllo 🙂"))
	fmt.Println(units, string(utf16.Decode(units)), utf16.IsSurrogate(rune(units[len(units)-1])))
}
