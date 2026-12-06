// gocompat
// Struct and array equality (docs/design/0063-translator-corpus-gaps-2.md
// decision 6): == and != compare arrays element by element and structs
// field by field, as Go does, when every element and field is
// comparable (booleans, numbers, strings, and arrays and structs of
// those). The shapes of golang.org/x/mod/sumdb/tlog (Hash, Tree, Tile)
// and module.Version.
package main

import (
	"fmt"
	"math"
)

type Hash [32]byte

type Tree struct {
	N    int64
	Hash Hash
}

type Tile struct {
	H, L int
	N    int64
	W    int
}

type Version struct {
	Path    string
	Version string
}

type Pair struct {
	A [2]Version
	F float64
	B bool
}

func (h Hash) IsZero() bool { return h == Hash{} }

func find(vs []Version, v Version) int {
	for i := range vs {
		if vs[i] == v {
			return i
		}
	}
	return -1
}

func same(a, b *Tree) bool { return *a == *b }

func kind(t Tile) string {
	switch t {
	case Tile{H: 8}:
		return "level 0"
	case Tile{H: 8, L: 1}:
		return "level 1"
	}
	return "other"
}

func main() {
	var a, b Hash
	fmt.Println(a == b, a != b, a.IsZero())
	b[3] = 7
	fmt.Println(a == b, a != b, b.IsZero())
	t1 := Tree{N: 2, Hash: a}
	t2 := Tree{N: 2, Hash: a}
	fmt.Println(t1 == t2, same(&t1, &t2))
	t2.Hash = b
	fmt.Println(t1 == t2, same(&t1, &t2))
	fmt.Println(Tile{H: 8} != Tile{H: 8, N: 1}, kind(Tile{H: 8, L: 1}), kind(Tile{}))
	vs := []Version{{"a", "v1"}, {"b", "v2"}}
	fmt.Println(find(vs, Version{"b", "v2"}), find(vs, Version{"b", "v3"}))
	p := Pair{A: [2]Version{{"a", "v1"}, {"b", "v2"}}, F: 1.5, B: true}
	q := p
	fmt.Println(p == q)
	q.A[1].Version = "v9"
	fmt.Println(p == q, p.A == q.A, p.A[0] == q.A[0])
	q = p
	q.F = math.NaN()
	p.F = math.NaN()
	fmt.Println(p == q, [1]float64{0} == [1]float64{math.Copysign(0, -1)})
	strs := [3]string{"x", "y", "z"}
	fmt.Println(strs == [3]string{"x", "y", "z"}, strs != [3]string{"x", "y"})
}
