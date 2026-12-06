package driver_test

import (
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"hash/crc64"
	"strings"
	"testing"
)

// TestStdDifferentialHashes: hash/adler32, hash/crc32, hash/crc64 and
// hash/fnv (M70 T1), lowered from Go's source, on known vectors and
// pseudo-random inputs of lengths around the slicing-by-8 cutoffs,
// written in pseudo-random chunks and summed midway; every polynomial
// constant, a custom polynomial, Update chaining, the binary marshaling
// (state, append, resume, errors), Clone, and the hashes as io.Writers
// for fmt.Fprintf and io.Copy.
func TestStdDifferentialHashes(t *testing.T) {
	src := `package main

import (
	"bytes"
	"encoding"
	"fmt"
	"hash"
	"hash/adler32"
	"hash/crc32"
	"hash/crc64"
	"hash/fnv"
	"io"
	"strings"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

var vectors = []string{"", "a", "ab", "abc", "message digest", "abcdefghijklmnopqrstuvwxyz",
	"The quick brown fox jumps over the lazy dog",
	"12345678901234567890123456789012345678901234567890123456789012345678901234567890"}

func feed(h hash.Hash, data []byte, r *rng) {
	for len(data) > 0 {
		n := int(r.next()%70) + 1
		if n > len(data) {
			n = len(data)
		}
		h.Write(data[:n])
		data = data[n:]
		if r.next()%7 == 0 {
			fmt.Printf("  mid %x\n", h.Sum(nil))
		}
	}
}

func marshal(h hash.Hash, data []byte) {
	m, ok := h.(encoding.BinaryMarshaler)
	a, ok2 := h.(encoding.BinaryAppender)
	u, ok3 := h.(encoding.BinaryUnmarshaler)
	if !ok || !ok2 || !ok3 {
		fmt.Println("  no marshal")
		return
	}
	h.Write(data[:len(data)/2])
	st, err := m.MarshalBinary()
	fmt.Printf("  state %x %v\n", st, err)
	st2, err := a.AppendBinary([]byte("pre"))
	fmt.Printf("  append %x %v\n", st2, err)
	h.Write(data[len(data)/2:])
	full := h.Sum(nil)
	h.Reset()
	fmt.Println("  unmarshal", u.UnmarshalBinary(st))
	h.Write(data[len(data)/2:])
	fmt.Printf("  resumed %x %x\n", full, h.Sum(nil))
	fmt.Println("  bad id", u.UnmarshalBinary([]byte("xyz\x01aaaa")))
	fmt.Println("  bad size", u.UnmarshalBinary(st[:len(st)-1]))
	fmt.Println("  short", u.UnmarshalBinary([]byte{}))
	if c, ok := h.(hash.Cloner); ok {
		c2, err := c.Clone()
		fmt.Println("  clone err", err)
		h.Write([]byte("more"))
		fmt.Printf("  clone %x %x\n", c2.Sum(nil), h.Sum(nil))
		c2.Write([]byte("more"))
		fmt.Printf("  clone2 %x\n", c2.Sum(nil))
	}
}

func mk(i int) hash.Hash {
	switch i {
	case 0:
		return adler32.New()
	case 1:
		return crc32.NewIEEE()
	case 2:
		return crc32.New(crc32.MakeTable(crc32.Castagnoli))
	case 3:
		return crc32.New(crc32.MakeTable(crc32.Koopman))
	case 4:
		return crc64.New(crc64.MakeTable(crc64.ISO))
	case 5:
		return crc64.New(crc64.MakeTable(crc64.ECMA))
	case 6:
		return crc64.New(crc64.MakeTable(0x42F0E1EBA9EA3693))
	case 7:
		return fnv.New32()
	case 8:
		return fnv.New32a()
	case 9:
		return fnv.New64()
	case 10:
		return fnv.New64a()
	case 11:
		return fnv.New128()
	case 12:
		return fnv.New128a()
	}
	return nil
}

func main() {
	tabs := []*crc32.Table{crc32.MakeTable(crc32.IEEE), crc32.MakeTable(crc32.Castagnoli), crc32.MakeTable(crc32.Koopman), crc32.MakeTable(0x12345678)}
	tabs64 := []*crc64.Table{crc64.MakeTable(crc64.ISO), crc64.MakeTable(crc64.ECMA), crc64.MakeTable(0x42F0E1EBA9EA3693)}
	for _, v := range vectors {
		b := []byte(v)
		fmt.Printf("%q adler=%08x ieee=%08x %08x", v, adler32.Checksum(b), crc32.ChecksumIEEE(b), crc32.Checksum(b, crc32.IEEETable))
		for _, t := range tabs {
			fmt.Printf(" %08x", crc32.Checksum(b, t))
		}
		for _, t := range tabs64 {
			fmt.Printf(" %016x", crc64.Checksum(b, t))
		}
		fmt.Println()
	}
	fmt.Println(crc32.Size, crc64.Size, adler32.Size, crc32.IEEE, crc32.Castagnoli, crc32.Koopman, uint64(crc64.ISO), uint64(crc64.ECMA))
	fmt.Println(crc32.IEEETable[1], crc32.IEEETable[255], crc32.MakeTable(crc32.Castagnoli)[7], crc64.MakeTable(crc64.ECMA)[9])
	r := rng{88172645463325252}
	for i := 0; i < 13; i++ {
		h := mk(i)
		fmt.Println("hash", i, h.Size(), h.BlockSize())
		for _, n := range []int{0, 1, 7, 8, 15, 16, 17, 63, 64, 65, 100, 1000, 2047, 2048, 2049, 5000, 6000} {
			data := make([]byte, n)
			for j := range data {
				data[j] = byte(r.next())
			}
			h.Reset()
			feed(h, data, &r)
			fmt.Printf(" %d %x %x\n", n, h.Sum([]byte("p")), h.Sum(nil))
			switch hh := h.(type) {
			case hash.Hash32:
				fmt.Printf("  sum32 %08x\n", hh.Sum32())
			case hash.Hash64:
				fmt.Printf("  sum64 %016x\n", hh.Sum64())
			}
			if n == 100 || n == 6000 {
				h.Reset()
				marshal(h, data)
			}
		}
		h.Reset()
		fmt.Fprintf(h, "%d bottles", 99)
		fmt.Printf(" fprintf %x\n", h.Sum(nil))
		h.Reset()
		k, err := io.Copy(h, bytes.NewReader(bytes.Repeat([]byte("xyz"), 5000)))
		fmt.Printf(" copy %d %v %x\n", k, err, h.Sum(nil))
	}
	// Update chaining and big inputs
	big := []byte(strings.Repeat("0123456789abcdef", 4096))
	c := crc32.Update(0, crc32.IEEETable, big[:1000])
	c = crc32.Update(c, crc32.IEEETable, big[1000:])
	fmt.Printf("%08x %08x\n", c, crc32.ChecksumIEEE(big))
	t := crc64.MakeTable(crc64.ISO)
	c6 := crc64.Update(0, t, big[:3])
	c6 = crc64.Update(c6, t, big[3:])
	fmt.Printf("%016x %016x\n", c6, crc64.Checksum(big, t))
	// crc32 state of a different table cannot be unmarshaled
	h1 := crc32.NewIEEE()
	st, _ := h1.(encoding.BinaryMarshaler).MarshalBinary()
	h2 := crc32.New(crc32.MakeTable(crc32.Castagnoli))
	fmt.Println(h2.(encoding.BinaryUnmarshaler).UnmarshalBinary(st))
	h3 := crc64.New(crc64.MakeTable(crc64.ISO))
	st3, _ := h3.(encoding.BinaryMarshaler).MarshalBinary()
	h4 := crc64.New(crc64.MakeTable(crc64.ECMA))
	fmt.Println(h4.(encoding.BinaryUnmarshaler).UnmarshalBinary(st3))
	f := fnv.New32()
	sf, _ := f.(encoding.BinaryMarshaler).MarshalBinary()
	fmt.Println(fnv.New64().(encoding.BinaryUnmarshaler).UnmarshalBinary(sf))
}
`
	goDiffRun(t, src)
}

const crcProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"hash/crc64"
	"os"
)

func main() {
	t32 := []*crc32.Table{crc32.MakeTable(crc32.IEEE), crc32.MakeTable(crc32.Castagnoli), crc32.MakeTable(crc32.Koopman)}
	t64 := []*crc64.Table{crc64.MakeTable(crc64.ISO), crc64.MakeTable(crc64.ECMA)}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println(err)
			fmt.Println(".")
			continue
		}
		fmt.Printf("%08x", crc32.ChecksumIEEE(data))
		for _, t := range t32 {
			h := crc32.New(t)
			h.Write(data[:len(data)/3])
			h.Write(data[len(data)/3:])
			fmt.Printf(" %08x %08x", crc32.Checksum(data, t), h.Sum32())
		}
		for _, t := range t64 {
			h := crc64.New(t)
			h.Write(data[:len(data)/3])
			h.Write(data[len(data)/3:])
			fmt.Printf(" %016x %016x", crc64.Checksum(data, t), h.Sum64())
		}
		fmt.Println()
		fmt.Println(".")
	}
}
`

func goCRCAnswer(data []byte) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%08x", crc32.ChecksumIEEE(data))
	for _, p := range []uint32{crc32.IEEE, crc32.Castagnoli, crc32.Koopman} {
		v := crc32.Checksum(data, crc32.MakeTable(p))
		fmt.Fprintf(&b, " %08x %08x", v, v)
	}
	for _, p := range []uint64{crc64.ISO, crc64.ECMA} {
		v := crc64.Checksum(data, crc64.MakeTable(p))
		fmt.Fprintf(&b, " %016x %016x", v, v)
	}
	b.WriteString("\n")
	return b.String()
}

// FuzzCRC: hash/crc32 (IEEE, Castagnoli, Koopman) and hash/crc64 (ISO,
// ECMA) checksums of arbitrary bytes, one call and a digest written in
// two parts, equal Go's (M70 T1). Run with go test ./internal/driver
// -run '^$' -fuzz FuzzCRC.
func FuzzCRC(f *testing.F) {
	for _, s := range []string{"", "a", "123456789", strings.Repeat("x", 15), strings.Repeat("y", 16), strings.Repeat("z", 64), strings.Repeat("w", 2100)} {
		f.Add([]byte(s))
	}
	c := startCoproc(f, "crc", crcProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		got := c.ask(t, hex.EncodeToString(data))
		if want := goCRCAnswer(data); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}
