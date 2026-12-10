package main

// 0072 decision 8: an owned slice variable assigned a view of itself is
// split into a hidden owner (_s1) and a view declared at the split; a
// parameter narrowed by a call whose result borrows it stays a view; a
// []T reset with buf = buf[:0] is resized in place (T copyable).

import "fmt"

type Hash [4]byte

func trimSuffix(a, b []rune) ([]rune, []rune) {
	m := min(len(a), len(b))
	a2 := a[len(a)-m:]
	b2 := b[len(b)-m:]
	i := len(a2)
	for ; i > 0 && a2[i-1] == b2[i-1]; i-- {
	}
	return a[:len(a)-len(a2)+i], b[:len(b)-len(b2)+i]
}

func trimPrefix(a, b []rune) ([]rune, []rune) {
	var i int
	for m := min(len(a), len(b)); i < m && a[i] == b[i]; i++ {
	}
	return a[i:], b[i:]
}

func lev(a, b string) int {
	s1 := []rune(a)
	s2 := []rune(b)
	if len(s1) > len(s2) {
		s1, s2 = s2, s1
	}
	s1, s2 = trimSuffix(s1, s2)
	s1, s2 = trimPrefix(s1, s2)
	return len(s1) + len(s2)
}

func subTreeHash(n int, hashes []Hash) (Hash, []Hash) {
	h := hashes[0]
	for i := 1; i < n; i++ {
		h[0] ^= hashes[i][0]
	}
	return h, hashes[n:]
}

func treeHash(hashes []Hash) Hash {
	hash, hashes := subTreeHash(2, hashes)
	var th Hash
	for len(hashes) > 0 {
		th, hashes = subTreeHash(1, hashes)
		hash[1] ^= th[0]
	}
	return hash
}

func treeHash2(n int) Hash {
	hashes := make([]Hash, n)
	for i := range hashes {
		hashes[i][0] = byte(i)
	}
	hash, hashes := subTreeHash(2, hashes)
	if len(hashes) != n-2 {
		panic("bad")
	}
	return hash
}

func dropLast[T any](xs []T, pred func(T) bool) []T {
	var out []T
	var buf []T
	for _, item := range xs {
		if pred(item) {
			buf = append(buf, item)
			continue
		}
		if len(buf) > 0 {
			out = append(out, buf...)
			buf = buf[:0]
		}
		out = append(out, item)
	}
	return out
}

// a parameter only resized stays owned, and so does its result
// (regexp/syntax's cleanClass)
func clean(r []int) []int {
	w := 0
	for i := 0; i < len(r); i++ {
		if r[i] > 0 {
			r[w] = r[i]
			w++
		}
	}
	r = r[:w]
	return r
}

func main() {
	fmt.Println(lev("kitten", "sitting"), lev("flaw", "lawn"), lev("abc", "abc"))
	fmt.Println(treeHash([]Hash{{1}, {2}, {4}, {8}}), treeHash2(5))
	fmt.Println(clean([]int{1, -2, 3}))
	fmt.Println(dropLast([]int{1, 2, 3, 2, 2}, func(x int) bool { return x == 2 }))
}
