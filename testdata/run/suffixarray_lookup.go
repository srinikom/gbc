// gocompat
package main

// index/suffixarray (M81 T1, docs/design/0080-html-template-expvar-suffixarray.md
// decision 1): a word index over a text. Lookup's offsets slice the
// caller's own data after New (GBC's index keeps a copy of the data, so
// the caller keeps data; Go's index shares it, and neither side writes it), FindAllIndex over literal and non-literal
// expressions, and an index kept in a struct and written and read back.

import (
	"bytes"
	"fmt"
	"index/suffixarray"
	"regexp"
	"slices"
)

type corpus struct {
	name string
	idx  *suffixarray.Index
}

func newCorpus(name string, text []byte) *corpus {
	return &corpus{name: name, idx: suffixarray.New(text)}
}

func (c *corpus) count(word string) int {
	return len(c.idx.Lookup([]byte(word), -1))
}

func main() {
	data := []byte("It was the best of times, it was the worst of times, it was the age of wisdom, it was the age of foolishness")
	idx := suffixarray.New(data)

	offs := idx.Lookup([]byte("it was"), -1)
	slices.Sort(offs)
	for _, o := range offs {
		end := bytes.IndexByte(data[o:], ',')
		if end < 0 {
			end = len(data) - o
		}
		fmt.Printf("%3d %q\n", o, data[o:o+end])
	}

	for _, m := range idx.FindAllIndex(regexp.MustCompile("of [a-z]+"), -1) {
		fmt.Println(m, string(data[m[0]:m[1]]))
	}
	fmt.Println(idx.FindAllIndex(regexp.MustCompile("times"), -1))
	fmt.Println(len(idx.Lookup([]byte("was"), 2)), idx.Lookup([]byte("never"), -1) == nil)

	// The caller still owns data and reads it alongside the index.
	fmt.Println(string(data[:12]), len(idx.Lookup([]byte("It was"), -1)), bytes.Equal(idx.Bytes(), data))

	c := newCorpus("dickens", []byte("age of wisdom, age of foolishness, epoch of belief"))
	fmt.Println(c.name, c.count("age"), c.count("of"), c.count("epoch of"))

	var buf bytes.Buffer
	if err := c.idx.Write(&buf); err != nil {
		panic(err)
	}
	n := buf.Len()
	var back suffixarray.Index
	if err := back.Read(&buf); err != nil {
		panic(err)
	}
	fmt.Println(n, string(back.Bytes()), len(back.Lookup([]byte("of"), -1)))
}
