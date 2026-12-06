package driver_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// TestStdDifferentialBinary: encoding/binary without reflection (M70
// T3), lowered from Go's source. ByteOrder and AppendByteOrder of
// LittleEndian, BigEndian and NativeEndian (String and GoString too);
// Uvarint, Varint, Put*, Append* and Read* over boundary values and
// malformed input (truncated, overflowing); Read, Write, Size, Encode,
// Decode and Append of every fixed-size basic type, pointer and slice
// in both byte orders, with short input, a short buffer and the errors
// for values that are not fixed-size.
func TestStdDifferentialBinary(t *testing.T) {
	goDiffRun(t, binaryProg)
}

const binaryProg = `package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

func orders() {
	b := make([]byte, 8)
	for _, o := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian, binary.NativeEndian} {
		o.PutUint16(b, 0x0102)
		fmt.Println(o, b[:2], o.Uint16(b))
		o.PutUint32(b, 0x01020304)
		fmt.Println(b[:4], o.Uint32(b))
		o.PutUint64(b, 0x0102030405060708)
		fmt.Println(b, o.Uint64(b))
	}
	for _, o := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian, binary.NativeEndian} {
		a := o.AppendUint16([]byte{9}, 0xabcd)
		a = o.AppendUint32(a, 0xdeadbeef)
		a = o.AppendUint64(a, 0x1122334455667788)
		fmt.Println(o, a)
	}
	fmt.Printf("%v %v %#v %#v\n", binary.LittleEndian, binary.BigEndian, binary.LittleEndian, binary.BigEndian)
}

func varints() {
	us := []uint64{0, 1, 127, 128, 255, 256, 16383, 16384, 1<<32 - 1, 1 << 32, 1<<63 - 1, 1 << 63, math.MaxUint64}
	for _, u := range us {
		buf := make([]byte, binary.MaxVarintLen64)
		n := binary.PutUvarint(buf, u)
		x, m := binary.Uvarint(buf[:n])
		a := binary.AppendUvarint([]byte{7}, u)
		r, err := binary.ReadUvarint(bytes.NewReader(buf[:n]))
		fmt.Println(u, n, buf[:n], x, m, a, r, err)
	}
	is := []int64{0, 1, -1, 63, -64, 64, -65, math.MaxInt64, math.MinInt64}
	for _, i := range is {
		buf := make([]byte, binary.MaxVarintLen64)
		n := binary.PutVarint(buf, i)
		x, m := binary.Varint(buf[:n])
		a := binary.AppendVarint(nil, i)
		r, err := binary.ReadVarint(bytes.NewReader(buf[:n]))
		fmt.Println(i, n, buf[:n], x, m, a, r, err)
	}
	bad := [][]byte{{}, {0x80}, {0xff, 0xff}, {0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01},
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}, {0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}}
	for _, b := range bad {
		x, n := binary.Uvarint(b)
		y, m := binary.Varint(b)
		_, err := binary.ReadUvarint(bytes.NewReader(b))
		_, err2 := binary.ReadVarint(bytes.NewReader(b))
		fmt.Println(b, x, n, y, m, err, err2)
	}
	fmt.Println(binary.MaxVarintLen16, binary.MaxVarintLen32, binary.MaxVarintLen64)
	br := bufio.NewReader(strings.NewReader("\x96\x01\x03\xff"))
	fmt.Println(binary.ReadUvarint(br))
	fmt.Println(binary.ReadVarint(br))
	fmt.Println(binary.ReadVarint(br))
	fmt.Println(binary.ReadUvarint(strings.NewReader("\x80\x01")))
}

func fixed() {
	var buf bytes.Buffer
	for _, o := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		buf.Reset()
		fmt.Println(binary.Write(&buf, o, true), binary.Write(&buf, o, int8(-2)), binary.Write(&buf, o, uint8(200)))
		fmt.Println(binary.Write(&buf, o, int16(-300)), binary.Write(&buf, o, uint16(60000)))
		fmt.Println(binary.Write(&buf, o, int32(-70000)), binary.Write(&buf, o, uint32(4000000000)))
		fmt.Println(binary.Write(&buf, o, int64(-5)), binary.Write(&buf, o, uint64(1<<60)))
		fmt.Println(binary.Write(&buf, o, float32(1.5)), binary.Write(&buf, o, math.Pi))
		fmt.Println(binary.Write(&buf, o, []int16{1, -2, 3}), binary.Write(&buf, o, []float64{0.25, -1}))
		fmt.Println(binary.Write(&buf, o, []bool{true, false}), binary.Write(&buf, o, []uint8{1, 2}), binary.Write(&buf, o, []int8{-1}))
		fmt.Println(binary.Write(&buf, o, []uint16{7}), binary.Write(&buf, o, []int32{-9}), binary.Write(&buf, o, []uint32{9}))
		fmt.Println(binary.Write(&buf, o, []int64{-10}), binary.Write(&buf, o, []uint64{10}), binary.Write(&buf, o, []float32{2.5}))
		fmt.Println(buf.Len(), buf.Bytes())
		data := buf.Bytes()
		r := bytes.NewReader(data)
		var b bool
		var i8 int8
		var u8 uint8
		var i16 int16
		var u16 uint16
		var i32 int32
		var u32 uint32
		var i64 int64
		var u64 uint64
		var f32 float32
		var f64 float64
		fmt.Println(binary.Read(r, o, &b), binary.Read(r, o, &i8), binary.Read(r, o, &u8), binary.Read(r, o, &i16), binary.Read(r, o, &u16))
		fmt.Println(binary.Read(r, o, &i32), binary.Read(r, o, &u32), binary.Read(r, o, &i64), binary.Read(r, o, &u64), binary.Read(r, o, &f32), binary.Read(r, o, &f64))
		fmt.Println(b, i8, u8, i16, u16, i32, u32, i64, u64, f32, f64)
		s16 := make([]int16, 3)
		sf := make([]float64, 2)
		sb := make([]bool, 2)
		su8 := make([]uint8, 2)
		fmt.Println(binary.Read(r, o, s16), binary.Read(r, o, sf), binary.Read(r, o, sb), binary.Read(r, o, su8), s16, sf, sb, su8)
		var x int32
		fmt.Println(binary.Read(r, o, &x), x)
		fmt.Println(binary.Read(bytes.NewReader([]byte{1}), o, &x))
		fmt.Println(binary.Size(int32(0)), binary.Size([]int64{1, 2}), binary.Size(true), binary.Size(&x), binary.Size("x"), binary.Size([]string{}))
		enc := make([]byte, 16)
		n, err := binary.Encode(enc, o, uint32(0xa1b2c3d4))
		fmt.Println(n, err, enc[:n])
		n, err = binary.Encode(enc[:2], o, uint32(1))
		fmt.Println(n, err)
		n, err = binary.Encode(enc, o, []uint16{1, 2, 3})
		fmt.Println(n, err, enc[:n])
		var y uint32
		n, err = binary.Decode(enc, o, &y)
		fmt.Println(n, err, y)
		n, err = binary.Decode(enc[:1], o, &y)
		fmt.Println(n, err)
		ys := make([]uint16, 3)
		n, err = binary.Decode(enc, o, ys)
		fmt.Println(n, err, ys)
		a, err := binary.Append([]byte{0xee}, o, int64(-2))
		fmt.Println(a, err)
		a, err = binary.Append(nil, o, []float32{1, -1})
		fmt.Println(a, err)
		fmt.Println(binary.Write(&buf, o, "string"))
		_, err = binary.Append(nil, o, 3)
		fmt.Println(err)
	}
}

func main() {
	orders()
	varints()
	fixed()
}
`

// varintProg answers one hex-encoded input per line: the varint
// decoders over it, and the encoders of its first eight bytes read as
// a little-endian uint64 (and int64).
const varintProg = `package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
)

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println(err)
			fmt.Println(".")
			continue
		}
		x, n := binary.Uvarint(data)
		y, m := binary.Varint(data)
		rx, err1 := binary.ReadUvarint(bytes.NewReader(data))
		ry, err2 := binary.ReadVarint(bytes.NewReader(data))
		fmt.Println(x, n, y, m, rx, err1, ry, err2)
		var b [8]byte
		copy(b[:], data)
		u := binary.LittleEndian.Uint64(b[:])
		buf := make([]byte, 2*binary.MaxVarintLen64)
		k := binary.PutUvarint(buf, u)
		j := binary.PutVarint(buf[k:], int64(u))
		fmt.Println(u, buf[:k+j], binary.AppendUvarint(nil, u), binary.AppendVarint(nil, int64(u)))
		fmt.Println(".")
	}
}
`

func goVarintAnswer(data []byte) string {
	var s strings.Builder
	x, n := binary.Uvarint(data)
	y, m := binary.Varint(data)
	rx, err1 := binary.ReadUvarint(bytes.NewReader(data))
	ry, err2 := binary.ReadVarint(bytes.NewReader(data))
	fmt.Fprintln(&s, x, n, y, m, rx, err1, ry, err2)
	var b [8]byte
	copy(b[:], data)
	u := binary.LittleEndian.Uint64(b[:])
	buf := make([]byte, 2*binary.MaxVarintLen64)
	k := binary.PutUvarint(buf, u)
	j := binary.PutVarint(buf[k:], int64(u))
	fmt.Fprintln(&s, u, buf[:k+j], binary.AppendUvarint(nil, u), binary.AppendVarint(nil, int64(u)))
	return s.String()
}

// FuzzVarint: encoding/binary's varint decoders and encoders (M70 T3)
// against Go's, one GBC process for the whole run. go test
// ./internal/driver -run '^$' -fuzz FuzzVarint.
func FuzzVarint(f *testing.F) {
	for _, s := range []string{"", "00", "7f", "80", "8001", "ffffffffffffffff7f", "ffffffffffffffffff01", "ffffffffffffffffff02", "80808080808080808080", "0102030405060708"} {
		b, _ := hex.DecodeString(s)
		f.Add(b)
	}
	c := startCoproc(f, "varint", varintProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		got := c.ask(t, hex.EncodeToString(data))
		if want := goVarintAnswer(data); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// TestStdDifferentialBinaryReflect: encoding/binary's reflection
// fallbacks (M70 T9): structs with nested arrays, blank and complex
// fields, arrays and slices of structs through Size, Write, Encode,
// Append, Read and Decode in both byte orders, short buffers and input,
// and the not-fixed-sized / invalid-type errors.
func TestStdDifferentialBinaryReflect(t *testing.T) {
	goDiffRun(t, binaryReflectProg)
}

const binaryReflectProg = `package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

type Inner struct {
	A uint16
	B [3]int8
}

type Rec struct {
	Flag  bool
	_     [2]byte
	N     int32
	F     float64
	In    Inner
	Arr   [2]Inner
	U     uint64
	_     uint8
	Small float32
}

type Plain struct {
	X, Y int16
}

type Cplx struct {
	C  complex64
	D  complex128
	Ok bool
}

type Bad struct {
	S string
}

func enc(order binary.ByteOrder, name string) {
	r := Rec{Flag: true, N: -7, F: 3.25, In: Inner{A: 0xBEEF, B: [3]int8{-1, 2, -3}},
		Arr: [2]Inner{{A: 1, B: [3]int8{4, 5, 6}}, {A: 2}}, U: 1 << 60, Small: -0.5}
	fmt.Println(name, "Size", binary.Size(r), binary.Size(&r), binary.Size([]Rec{r, r}), binary.Size([4]Plain{}), binary.Size(Bad{}))
	var b bytes.Buffer
	err := binary.Write(&b, order, r)
	fmt.Printf("%v %x\n", err, b.Bytes())
	b.Reset()
	err = binary.Write(&b, order, &r)
	fmt.Printf("%v %x\n", err, b.Bytes())
	b.Reset()
	err = binary.Write(&b, order, []Plain{{1, 2}, {-3, 4}})
	fmt.Printf("%v %x\n", err, b.Bytes())
	b.Reset()
	err = binary.Write(&b, order, [2]Plain{{5, 6}, {7, 8}})
	fmt.Printf("%v %x\n", err, b.Bytes())
	err = binary.Write(&b, order, Bad{"x"})
	fmt.Println(err)

	buf := make([]byte, 80)
	n, err := binary.Encode(buf, order, r)
	fmt.Printf("%d %v %x\n", n, err, buf[:n])
	n, err = binary.Encode(buf[:10], order, r)
	fmt.Println(n, err)
	n, err = binary.Encode(buf, order, Bad{})
	fmt.Println(n, err)

	out, err := binary.Append([]byte("hdr"), order, Plain{9, -9})
	fmt.Printf("%x %v\n", out, err)
	out, err = binary.Append(nil, order, &r)
	fmt.Printf("%x %v\n", out, err)
	out, err = binary.Append(nil, order, []Bad{{}})
	fmt.Printf("%x %v\n", out, err)
}

func dec(order binary.ByteOrder, name string) {
	r := Rec{Flag: true, N: 123456, F: -1e10, In: Inner{A: 7, B: [3]int8{1, -2, 3}},
		Arr: [2]Inner{{A: 3}, {A: 4, B: [3]int8{9, 9, 9}}}, U: 42, Small: 1.5}
	data, _ := binary.Append(nil, order, r)
	var got Rec
	err := binary.Read(bytes.NewReader(data), order, &got)
	fmt.Println(name, err, got == r, got.N, got.F, got.In, got.Arr, got.U, got.Small)
	var got2 Rec
	n, err := binary.Decode(data, order, &got2)
	fmt.Println(n, err, got2 == r)
	n, err = binary.Decode(data[:5], order, &got2)
	fmt.Println(n, err)
	err = binary.Read(bytes.NewReader(data[:7]), order, &got2)
	fmt.Println(err)
	ps := make([]Plain, 3)
	err = binary.Read(bytes.NewReader([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}), order, ps)
	fmt.Println(err, ps)
	var arr [2]Plain
	n, err = binary.Decode([]byte{0xff, 0xfe, 0, 1, 2, 3, 4, 5}, order, &arr)
	fmt.Println(n, err, arr)
	var bad Bad
	err = binary.Read(bytes.NewReader(data), order, &bad)
	fmt.Println(err)
	n, err = binary.Decode(data, order, &bad)
	fmt.Println(n, err)
	bads := []Bad{{}}
	err = binary.Read(bytes.NewReader(data), order, bads)
	fmt.Println(err)
	c := Cplx{C: complex(1.5, -2), D: complex(-3.25, 4e100), Ok: true}
	cb, err := binary.Append(nil, order, c)
	fmt.Printf("%x %v %d\n", cb, err, binary.Size(c))
	var c2 Cplx
	n, err = binary.Decode(cb, order, &c2)
	fmt.Println(n, err, c2 == c, c2)
	// blank fields are skipped on decode: their bytes are ignored
	raw := make([]byte, binary.Size(Rec{}))
	for i := range raw {
		raw[i] = byte(i)
	}
	var rr Rec
	_, err = binary.Decode(raw, order, &rr)
	fmt.Println(err, rr.Flag, rr.N, rr.In, rr.U)
	back, _ := binary.Append(nil, order, rr)
	fmt.Printf("%x\n", back)
}

func main() {
	enc(binary.LittleEndian, "LE")
	enc(binary.BigEndian, "BE")
	dec(binary.LittleEndian, "LE")
	dec(binary.BigEndian, "BE")
}
`
