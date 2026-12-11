package driver_test

import "testing"

// TestStdDifferentialSuffixarray: index/suffixarray (M81 T1,
// docs/design/0080-html-template-expvar-suffixarray.md decisions 1-2),
// lowered from Go 1.26.2: indexes over empty, nil, one-byte, small,
// repetitive, constant, random DNA, random binary and alternating
// inputs (the larger ones recurse in SA-IS); Lookup with n = -1 (every
// offset, sorted), 0 and 3 (offsets checked against the data);
// FindAllIndex with literal, non-literal, anchored, empty and
// non-matching expressions and n = -1, 2, 0; Write/Read round trips
// (the encoding's size and checksum, the data read back, rewritten
// equal); an index written by Go's suffixarray read back, searched and
// rewritten byte for byte; Read errors (truncated, empty, negative
// length). Output equal to Go's.
func TestStdDifferentialSuffixarray(t *testing.T) {
	goDiffRun(t, suffixarrayProg)
}

const suffixarrayProg = `package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"index/suffixarray"
	"math/rand"
	"regexp"
	"slices"
	"strings"
)

// goIndex is an index of "mississippi river, missing pieces" written
// by Go's index/suffixarray.
const goIndex = "420000000000000000006d697373697373697070692072697665722c206d697373696e672070696563657356000000000000000000121a0b111e1d0f1f190a1c17071404010d130018091b08100c201606031505020e"

func lookup(name string, idx *suffixarray.Index, s string, n int) {
	r := idx.Lookup([]byte(s), n)
	if n < 0 {
		slices.Sort(r) // unordered in Go too: compare sets
	}
	fmt.Println(name, "lookup", fmt.Sprintf("%q", s), n, "->", len(r), r == nil, sorted(r, n))
}

// sorted prints the full result for n < 0 and only its size and
// membership otherwise (Lookup with n >= 0 picks an unspecified subset).
func sorted(r []int, n int) string {
	if n < 0 {
		if len(r) > 20 {
			return fmt.Sprint(r[:20], "...")
		}
		return fmt.Sprint(r)
	}
	return ""
}

func check(name string, data []byte, idx *suffixarray.Index, s string, n int) {
	r := idx.Lookup([]byte(s), n)
	ok := true
	for _, off := range r {
		if !bytes.HasPrefix(data[off:], []byte(s)) {
			ok = false
		}
	}
	fmt.Println(name, "check", fmt.Sprintf("%q", s), n, len(r), ok)
}

func findAll(name string, idx *suffixarray.Index, expr string, n int) {
	re := regexp.MustCompile(expr)
	r := idx.FindAllIndex(re, n)
	if n >= 0 && len(r) > 0 {
		fmt.Println(name, "findall", fmt.Sprintf("%q", expr), n, len(r), r == nil)
		return
	}
	if len(r) > 12 {
		fmt.Println(name, "findall", fmt.Sprintf("%q", expr), n, len(r), r[:12], "...")
		return
	}
	fmt.Println(name, "findall", fmt.Sprintf("%q", expr), n, len(r), r == nil, r)
}

func roundTrip(name string, idx *suffixarray.Index) {
	var b bytes.Buffer
	if err := idx.Write(&b); err != nil {
		fmt.Println(name, "write error", err)
		return
	}
	enc := b.Bytes()
	sum := 0
	for _, c := range enc {
		sum = sum*31 + int(c)
		sum &= 0xffffff
	}
	fmt.Println(name, "written", len(enc), sum)
	var back suffixarray.Index
	if err := back.Read(bytes.NewReader(enc)); err != nil {
		fmt.Println(name, "read error", err)
		return
	}
	fmt.Println(name, "read back", bytes.Equal(back.Bytes(), idx.Bytes()), len(back.Bytes()))
	var again bytes.Buffer
	back.Write(&again)
	fmt.Println(name, "rewritten equal", bytes.Equal(again.Bytes(), enc))
}

func main() {
	inputs := []struct {
		name string
		data []byte
	}{
		{"empty", []byte{}},
		{"nil", nil},
		{"one", []byte("x")},
		{"small", []byte("banana bandana banana")},
		{"repetitive", []byte(strings.Repeat("ab", 500) + strings.Repeat("a", 300) + strings.Repeat("abc", 200))},
		{"same", bytes.Repeat([]byte{7}, 2000)},
	}
	r := rand.New(rand.NewSource(42))
	text := make([]byte, 20000)
	for i := range text {
		text[i] = "acgt"[r.Intn(4)]
	}
	inputs = append(inputs, struct {
		name string
		data []byte
	}{"dna", text})
	bin := make([]byte, 50000)
	for i := range bin {
		bin[i] = byte(r.Intn(256))
	}
	inputs = append(inputs, struct {
		name string
		data []byte
	}{"binary", bin})
	// a recursion-heavy input: alternating runs
	var alt []byte
	for i := 0; i < 3000; i++ {
		alt = append(alt, byte('a'+i%3), byte('a'+(i*7)%5))
	}
	inputs = append(inputs, struct {
		name string
		data []byte
	}{"alternating", alt})

	for _, in := range inputs {
		idx := suffixarray.New(in.data)
		fmt.Println(in.name, "len", len(idx.Bytes()), bytes.Equal(idx.Bytes(), in.data))
		for _, s := range []string{"a", "an", "ana", "ab", "abc", "acgt", "gattaca", "\x07\x07\x07", "x", "zz", ""} {
			lookup(in.name, idx, s, -1)
			check(in.name, in.data, idx, s, 0)
			check(in.name, in.data, idx, s, 3)
		}
		for _, expr := range []string{"an", "a[bn]a", "ab+", "(ab)+c", "g.t", "^a", "[0-9]", "", "\x07+"} {
			findAll(in.name, idx, expr, -1)
			findAll(in.name, idx, expr, 2)
			findAll(in.name, idx, expr, 0)
		}
		roundTrip(in.name, idx)
	}

	// Lookup offsets slice the caller's data; the index keeps its own
	// bytes, so changing data after New leaves Lookup's answers as
	// they were for the data New saw.
	data := []byte("the quick brown fox jumps over the lazy dog; the end")
	idx := suffixarray.New(data)
	offs := idx.Lookup([]byte("the"), -1)
	slices.Sort(offs)
	for _, o := range offs {
		fmt.Print(string(data[o:o+7]), "|")
	}
	fmt.Println()

	// an index written by Go read back
	raw, _ := hex.DecodeString(goIndex)
	var gi suffixarray.Index
	if err := gi.Read(bytes.NewReader(raw)); err != nil {
		fmt.Println("go index error", err)
	}
	fmt.Println(string(gi.Bytes()))
	lookup("go", &gi, "ss", -1)
	lookup("go", &gi, "issi", -1)
	findAll("go", &gi, "mis+i", -1)
	var out bytes.Buffer
	gi.Write(&out)
	fmt.Println(hex.EncodeToString(out.Bytes()) == goIndex)

	// errors: a truncated index, no data, a negative length
	var bad suffixarray.Index
	fmt.Println(bad.Read(bytes.NewReader(raw[:20])))
	fmt.Println(bad.Read(bytes.NewReader(nil)))
	neg := []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0} // length -1
	fmt.Println(bad.Read(bytes.NewReader(neg)))
}
`
