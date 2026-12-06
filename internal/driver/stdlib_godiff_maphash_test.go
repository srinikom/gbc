package driver_test

import "testing"

// TestStdDifferentialMaphash: hash/maphash and io/ioutil (M70 T8),
// lowered from Go's source. maphash values depend on random seeds (and
// Go's oracle uses the runtime's hash, not purego's), so properties
// are compared: Bytes, String, Hash.WriteString, chunked Write and
// WriteByte agree under one seed for 8 inputs around the 128-byte
// buffer; Reset, Sum, Seed/SetSeed, a zero Hash's own seed, Clone,
// use through hash.Hash64, Comparable/WriteComparable of booleans,
// numbers and strings, the uninitialized-seed panic. ioutil: TempDir,
// WriteFile, ReadFile (and a missing file), ReadDir (sorted, a missing
// directory), ReadAll, NopCloser, Discard, TempFile.
func TestStdDifferentialMaphash(t *testing.T) {
	goDiffRun(t, maphashDiffProg)
}

const maphashDiffProg = `package main

import (
	"bytes"
	"fmt"
	"hash"
	"hash/maphash"
	"io"
	"io/ioutil"
	"math"
	"os"
	"path/filepath"
	"strings"
)

func maphashes() {
	seed := maphash.MakeSeed()
	other := maphash.MakeSeed()
	fmt.Println(seed != other)
	ins := []string{"", "a", "abc", "hello, world", strings.Repeat("x", 127), strings.Repeat("y", 128), strings.Repeat("z", 129), strings.Repeat("0123456789", 100)}
	for i := range ins {
		s := ins[i]
		b := maphash.Bytes(seed, []byte(s))
		st := maphash.String(seed, s)
		var h maphash.Hash
		h.SetSeed(seed)
		h.WriteString(s)
		hs := h.Sum64()
		var h2 maphash.Hash
		h2.SetSeed(seed)
		for k := 0; k < len(s); k += 7 {
			end := k + 7
			if end > len(s) {
				end = len(s)
			}
			h2.Write([]byte(s[k:end]))
		}
		var h3 maphash.Hash
		h3.SetSeed(seed)
		for k := 0; k < len(s); k++ {
			h3.WriteByte(s[k])
		}
		h.Reset()
		h.WriteString(s)
		after := h.Sum64()
		sum := h.Sum([]byte("pre"))
		x := uint64(0)
		for k := 0; k < 8; k++ {
			x |= uint64(sum[3+k]) << (8 * k)
		}
		fmt.Println(len(s), b == st, st == hs, hs == h2.Sum64(), hs == h3.Sum64(), after == hs, len(sum), x == hs, h.Seed() == seed, maphash.String(other, s) != st || len(s) == 0)
	}
	var z maphash.Hash
	z.WriteString("abc")
	zs := z.Seed()
	fmt.Println(z.Sum64() == maphash.String(zs, "abc"), z.Size(), z.BlockSize())
	c, err := z.Clone()
	fmt.Println(err)
	z.WriteString("def")
	ch := c.(hash.Hash64)
	ch.Write([]byte("def"))
	fmt.Println(ch.Sum64() == z.Sum64(), z.Sum64() == maphash.String(zs, "abcdef"))
	var hh hash.Hash64 = new(maphash.Hash)
	hh.Write([]byte("via interface"))
	fmt.Println(hh.Sum64() != 0)
	fmt.Println(maphash.Comparable(seed, 42) == maphash.Comparable(seed, 42), maphash.Comparable(seed, "s") == maphash.Comparable(seed, "s"), maphash.Comparable(seed, 1) != maphash.Comparable(seed, 2))
	fmt.Println(maphash.Comparable(seed, 0.0) == maphash.Comparable(seed, math.Copysign(0, -1)),
		maphash.Comparable(seed, complex(1, 2)) == maphash.Comparable(seed, complex(1, 2)), maphash.Comparable(seed, complex(1, 2)) != maphash.Comparable(seed, complex(2, 1)),
		maphash.Comparable(seed, true) != maphash.Comparable(seed, false), maphash.Comparable(seed, 1.5) == maphash.Comparable(seed, 1.5))
	var w1, w2 maphash.Hash
	w1.SetSeed(seed)
	w2.SetSeed(seed)
	maphash.WriteComparable(&w1, 7)
	maphash.WriteComparable(&w2, 7)
	fmt.Println(w1.Sum64() == w2.Sum64())
	defer func() { fmt.Println("recovered:", recover()) }()
	maphash.String(maphash.Seed{}, "x")
}

func ioutils() {
	dir, err := ioutil.TempDir("", "gbc-ioutil-*")
	fmt.Println(err, strings.HasPrefix(filepath.Base(dir), "gbc-ioutil-"))
	defer os.RemoveAll(dir)
	for _, n := range []string{"b.txt", "a.txt", "c.txt"} {
		err := ioutil.WriteFile(filepath.Join(dir, n), []byte("data of "+n), 0o644)
		fmt.Println(n, err)
	}
	data, err := ioutil.ReadFile(filepath.Join(dir, "a.txt"))
	fmt.Printf("%q %v\n", data, err)
	_, err = ioutil.ReadFile(filepath.Join(dir, "missing"))
	fmt.Println(err != nil, os.IsNotExist(err))
	list, err := ioutil.ReadDir(dir)
	fmt.Println(len(list), err)
	for i := range list {
		fmt.Println(list[i].Name(), list[i].Size(), list[i].IsDir(), list[i].Mode().IsRegular())
	}
	_, err = ioutil.ReadDir(filepath.Join(dir, "nodir"))
	fmt.Println(err != nil)
	b, err := ioutil.ReadAll(strings.NewReader("read all of this"))
	fmt.Printf("%q %v\n", b, err)
	rc := ioutil.NopCloser(strings.NewReader("nop"))
	b, err = io.ReadAll(rc)
	fmt.Printf("%q %v %v\n", b, err, rc.Close())
	n, err := ioutil.Discard.Write([]byte("gone"))
	fmt.Println(n, err)
	n2, err := fmt.Fprintf(ioutil.Discard, "%d", 12345)
	fmt.Println(n2, err)
	n3, err := io.Copy(io.Discard, bytes.NewReader(make([]byte, 10000)))
	fmt.Println(n3, err)
	f, err := ioutil.TempFile(dir, "tmp*.log")
	fmt.Println(err, strings.HasPrefix(filepath.Base(f.Name()), "tmp"), strings.HasSuffix(f.Name(), ".log"))
	f.WriteString("temp")
	f.Close()
	data, err = ioutil.ReadFile(f.Name())
	fmt.Printf("%q %v\n", data, err)
}

func main() {
	ioutils()
	maphashes()
}
`
