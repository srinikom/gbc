//go:build gbc

package main

// Lifetime annotations (docs/design/0008-lifetimes.md): precise result
// provenance, borrowing structs, multiple reference results, split.

import "fmt"

type Point struct{ X, Y int }

// pick only ever returns x: the caller may keep using y.
func pick[a lifetime](x ref[Point, a], y ref[Point]) ref[Point, a] {
	if y.X > x.X {
		fmt.Println("y is further right")
	}
	return x
}

func longest[a lifetime](x view[byte, a], y view[byte, a]) view[byte, a] {
	if len(x) >= len(y) {
		return x
	}
	return y
}

// An iterator over a borrowed slice: Next returns references into the
// slice, not into the iterator, so the iterator can advance while they
// are live.
type Iter[a lifetime] struct {
	s view[int, a]
	i int
}

func NewIter[a lifetime](s view[int, a]) Iter[a] { return Iter[a]{s: s} }

func (it mut[Iter[a]]) Next() (ref[int, a], bool) {
	if it.i >= len(it.s) {
		return nil0(it.s), false
	}
	r := &it.s[it.i]
	it.i++
	return r, true
}

// nil0 returns a reference to the first element (callers ignore it when
// ok is false); views are never empty here.
func nil0[a lifetime](s view[int, a]) ref[int, a] { return &s[0] }

func (it mut[Iter[a]]) Reset(s view[int, a]) {
	it.s = s
	it.i = 0
}

func (it ref[Iter[a]]) Rest() view[int, a] { return it.s[it.i:] }

// A tokenizer over borrowed source bytes.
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

// Nested borrowing structs share the outer lifetime.
type Entry[a lifetime] struct {
	key ref[string, a]
	val mut[int, a]
}

type Table[a lifetime] struct {
	first Entry[a]
	count int
}

func (t mut[Table[a]]) Bump() { *t.first.val += 10 }

// Several reference results.
func lookup(m ref[map[string]int], k ref[string]) (ref[string], ref[int], bool) {
	_, ok := (*m)[*k]
	return k, &m[*k], ok
}

// Elided lifetimes in function values, closures and interface methods.
type Getter interface {
	Get() ref[int]
}

type Cell struct{ v int }

func (c ref[Cell]) Get() ref[int] { return &c.v }

func firstOf(xs view[int]) ref[int] { return &xs[0] }

func reverse(v mutview[int]) {
	for len(v) > 1 {
		n := len(v)
		lo, hi := split(v, 1)
		rest, last := split(hi, n-2)
		lo[0], last[0] = last[0], lo[0]
		v = rest
	}
}

func main() {
	p1 := Point{1, 2}
	p2 := Point{3, 4}
	r := pick(&p1, &p2)
	p2.X = 0 // p2 is not borrowed by r
	fmt.Println(r.X, r.Y, p2.X)

	a := []byte("borrow")
	b := []byte("checker")
	fmt.Println(string(clone(longest(a[:], b[:]))))

	xs := []int{10, 20, 30}
	it := NewIter(xs[:])
	x1, _ := it.Next()
	x2, _ := it.Next()
	fmt.Println(*x1, *x2, it.Rest())
	ys := []int{7, 8}
	it.Reset(ys[:])
	for {
		v, ok := it.Next()
		if !ok {
			break
		}
		fmt.Print(*v, " ")
	}
	fmt.Println(*x1) // x1 still points into xs

	src := []byte("let  answer = 42")
	tz := Tokenizer{src: src[:]}
	var toks []string
	for {
		tok, ok := tz.Next()
		if !ok {
			break
		}
		toks = append(toks, string(clone(tok)))
	}
	fmt.Println(len(toks), toks)

	name := "hits"
	n := 1
	t := Table{first: Entry{key: &name, val: mut(n)}, count: 1}
	t.Bump()
	t.Bump()
	fmt.Println(*t.first.key, t.count)
	fmt.Println(n) // t is no longer used: n is readable again

	m := map[string]int{"a": 1, "b": 2}
	key := "b"
	k, v, ok := lookup(&m, &key)
	fmt.Println(*k, *v, ok)

	c := Cell{v: 9}
	var g ref[Getter] = &c
	fmt.Println(*g.Get())
	get := func(v view[int]) ref[int] { return &v[len(v)-1] }
	fv := firstOf
	fmt.Println(*get(xs[:]), *fv(xs[:]))

	zs := []int{1, 2, 3, 4, 5}
	reverse(mut(zs[:]))
	fmt.Println(zs)
	lo, hi := split(mut(zs[:]), 2)
	lo[0], hi[0] = hi[0], lo[0]
	fmt.Println(len(lo), len(hi), zs)
}
