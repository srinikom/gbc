//go:build ignore

package main

// Tokenizer and iterator over borrowed data (M10 borrowing structs).

import "fmt"

type Tokenizer[a lifetime] struct {
	src view[byte, a]
	pos int
}

func (t mut[Tokenizer[a]]) Next() (view[byte, a], bool) {
	for t.pos < len(t.src) && t.src[t.pos] == ' ' {
		t.pos++
	}
	start := t.pos
	for t.pos < len(t.src) && t.src[t.pos] != ' ' {
		t.pos++
	}
	return t.src[start:t.pos], t.pos > start
}

type Iter[a lifetime] struct {
	s view[int, a]
	i int
}

func (it mut[Iter[a]]) Next() (ref[int, a], bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false
	}
	r := &it.s[it.i]
	it.i++
	return r, true
}

func main() {
	words := []string{"alpha", "be", "gamma", "delta", "epsilon", "z", "eta", "theta"}
	var buf []byte
	seed := uint32(1)
	for len(buf) < 30000000 {
		seed = seed*1664525 + 1013904223
		wi := int(seed>>16) % len(words)
		for i := 0; i < len(words[wi]); i++ {
			buf = append(buf, words[wi][i])
		}
		buf = append(buf, ' ')
		if seed%7 == 0 {
			buf = append(buf, ' ')
		}
	}
	lens := make([]int, 16)
	count := 0
	hash := uint64(0)
	for round := 0; round < 3; round++ {
		t := Tokenizer{src: buf[:]}
		for {
			tok, ok := t.Next()
			if !ok {
				break
			}
			count++
			lens[len(tok)]++
			hash = hash*31 + uint64(tok[0]) + uint64(len(tok))
		}
	}
	total := 0
	it := Iter{s: lens[:]}
	for {
		v, ok := it.Next()
		if !ok {
			break
		}
		total += *v
	}
	fmt.Println(count, total, hash)
}
