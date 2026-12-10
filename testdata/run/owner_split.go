// gocompat
package main

// A slice variable reassigned from a slice of itself (docs/design/0072-
// translator-corpus-gaps-4.md decision 8, M94 T8): x = x[:hi] of
// elements that own nothing is an in-place resize (agnivade/levenshtein's
// row, repro N2; samber/lo/it's buf = buf[:0] of a []T, T inferred
// copyable); a parameter narrowed by a function whose result borrows it
// stays a view (x/mod/sumdb/tlog's leafProof); an owned local assigned a
// view of itself is split into a hidden owner and a view (levenshtein's
// s1, s2 = trimLongestCommonSuffix(s1, s2), tlog's TreeHash).
import "fmt"

type Hash [4]byte

func row(n int) []int {
	var x []int
	if n > 4 {
		x = make([]int, n)
	} else {
		x = make([]int, 4)
		x = x[:n]
	}
	for i := range x {
		x[i] = i
	}
	return x
}

func distance[T uint16 | int](s1, s2 []rune) T {
	lenS1 := len(s1)
	var x []T
	if lenS1+1 > 32 {
		x = make([]T, lenS1+1)
	} else {
		x = make([]T, 32)
		x = x[:lenS1+1]
	}
	for i := 1; i < len(x); i++ {
		x[i] = T(i)
	}
	for i := 0; i < len(s2); i++ {
		prev := T(i + 1)
		for j := 0; j < lenS1; j++ {
			current := x[j]
			if s2[i] != s1[j] {
				current = min(x[j], prev, x[j+1]) + 1
			}
			x[j] = prev
			prev = current
		}
		x[lenS1] = prev
	}
	return x[lenS1]
}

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
	return distance[int](s1, s2)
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

type node struct{ v int }

// x = x[1:] of pointers (no exact copy): split
func rest() int {
	x := []*node{{1}, {2}, {3}}
	x = x[1:]
	return len(x)*10 + x[0].v
}

// tlog's treeProof: a parameter narrowed by calls (recursion included)
// and a shadowing := of a result borrowing it
type TreeProof []Hash

func subTreeHashLH(lo, hi int, hashes []Hash) (Hash, []Hash) {
	n := hi - lo
	h := hashes[0]
	for i := 1; i < n; i++ {
		h[0] ^= hashes[i][0]
	}
	return h, hashes[n:]
}

func treeProof(lo, hi, n int, hashes []Hash) (TreeProof, []Hash) {
	if n == hi {
		if lo == 0 {
			return TreeProof{}, hashes
		}
		th, hashes := subTreeHashLH(lo, hi, hashes)
		return TreeProof{th}, hashes
	}
	var p TreeProof
	var th Hash
	if k := (hi - lo) / 2; n <= lo+k {
		p, hashes = treeProof(lo, lo+k, n, hashes)
		th, hashes = subTreeHashLH(lo+k, hi, hashes)
	} else {
		th, hashes = subTreeHashLH(lo, lo+k, hashes)
		p, hashes = treeProof(lo+k, hi, n, hashes)
	}
	return append(p, th), hashes
}

func main() {
	proofHashes := []Hash{{1}, {2}, {4}, {8}, {16}, {32}}
	tp, tpRest := treeProof(0, 4, 2, proofHashes)
	fmt.Println(tp, tpRest)
	fmt.Println(rest())
	fmt.Println(row(2), row(6))
	fmt.Println(lev("kitten", "sitting"), lev("flaw", "lawn"), lev("abc", "abc"))
	fmt.Println(treeHash([]Hash{{1}, {2}, {4}, {8}}), treeHash2(5))
	fmt.Println(dropLast([]int{1, 2, 3, 2, 2}, func(x int) bool { return x == 2 }))
}
