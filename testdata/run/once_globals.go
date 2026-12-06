// gocompat
// Package-level variables written only by the function a sync.Once runs
// and read only after its Do (docs/design/0055-set-once-globals.md
// decision 2) become initializers: a crc32-like table built by a named
// function, a map and a slice built by a literal in a getter, norm's
// "the caller calls Do first" helper, reads from goroutines.
package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// crc32's shape: a table built under a Once by a named function
type table [256]uint32

var castagnoliOnce sync.Once
var castagnoliTable *table

func castagnoliInit() {
	castagnoliTable = new(table)
	for i := 0; i < 256; i++ {
		crc := uint32(i)
		for j := 0; j < 8; j++ {
			if crc&1 == 1 {
				crc = (crc >> 1) ^ 0x82f63b78
			} else {
				crc >>= 1
			}
		}
		castagnoliTable[i] = crc
	}
}

func update(crc uint32, tab *table, p []byte) uint32 {
	crc = ^crc
	for _, v := range p {
		crc = tab[byte(crc)^v] ^ (crc >> 8)
	}
	return ^crc
}

func Checksum(p []byte) uint32 {
	castagnoliOnce.Do(castagnoliInit)
	return update(0, castagnoliTable, p)
}

// html's shape: a literal given to Do in a getter writes two variables
var (
	entityOnce sync.Once
	entity     map[string]rune
	names      []string
)

func lookup(name string) (rune, bool, int) {
	entityOnce.Do(func() {
		entity = map[string]rune{}
		for i, n := range strings.Fields("amp lt gt quot") {
			entity[n] = rune("&<>\""[i])
			names = append(names, n)
		}
	})
	r, ok := entity[name]
	return r, ok, len(names)
}

// x/text/unicode/norm's shape: the caller calls Do, a helper reads
var recompOnce sync.Once
var recomp map[uint32]rune

func buildRecomp() {
	recomp = make(map[uint32]rune)
	for i := uint32(0); i < 4; i++ {
		recomp[i<<16|(i+1)] = rune('a' + i)
	}
}

// combine runs only after recompOnce.Do: compose calls it after Do
func combine(a, b rune) rune {
	return recomp[uint32(a)<<16|uint32(b)]
}

func pairs(rs []rune) []rune {
	var out []rune
	for i := 0; i+1 < len(rs); i += 2 {
		out = append(out, combine(rs[i], rs[i+1]))
	}
	return out
}

func compose(rs []rune) string {
	recompOnce.Do(buildRecomp)
	if len(rs) == 0 {
		return ""
	}
	return string(pairs(rs))
}

// a once function using effect-free library calls: sort with a literal,
// fmt.Sprintf of numbers, strings.Builder
var labelsOnce sync.Once
var labels []string

func buildLabels() {
	var b strings.Builder
	for i := 3; i > 0; i-- {
		b.WriteString(fmt.Sprintf("l%d ", i*i))
	}
	labels = strings.Fields(b.String())
	sort.Slice(labels, func(i, j int) bool { return labels[i] < labels[j] })
}

func label(i int) string {
	labelsOnce.Do(buildLabels)
	if i < 0 || i >= len(labels) {
		return "?"
	}
	return labels[i]
}

func main() {
	fmt.Println(label(0), label(2), label(5))
	fmt.Println(Checksum([]byte("hello")), Checksum([]byte("abc")))
	r, ok, n := lookup("lt")
	fmt.Println(string(r), ok, n)
	_, ok, _ = lookup("nbsp")
	fmt.Println(ok)
	fmt.Println(compose([]rune{0, 1, 2, 3}), compose([]rune{}) == "")
	// goroutines read the tables after their Do
	ch := make(chan uint32)
	for i := 0; i < 4; i++ {
		go func() {
			r, _, _ := lookup("amp")
			ch <- Checksum([]byte("gbc")) + uint32(r)
		}()
	}
	var sum uint32
	for i := 0; i < 4; i++ {
		sum += <-ch
	}
	fmt.Println(sum)
}
