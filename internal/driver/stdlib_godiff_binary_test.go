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
