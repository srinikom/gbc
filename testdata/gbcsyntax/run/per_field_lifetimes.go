//go:build gbc

package main

// Per-field lifetimes (docs/design/0049-per-field-lifetimes.md): a
// borrowing struct with two lifetimes keeps one loan set per lifetime,
// so a field read through one lifetime does not keep the other's buffer
// borrowed. Buffers print their destruction (normal return, early exit,
// panic).

import "fmt"


type Buf struct {
	name string
	data []byte
}

func (b mut[Buf]) Drop() {
	fmt.Println("drop", b.name)
}

func newBuf(name, s string) Buf { return Buf{name: name, data: []byte(s)} }

type Pair[a, b lifetime] struct {
	k view[byte, a]
	v view[byte, b]
	n int
}

func mk[a, b lifetime](k view[byte, a], v view[byte, b]) Pair[a, b] {
	return Pair[a, b]{k: k, v: v, n: len(v)}
}

func (p ref[Pair[a, b]]) K() view[byte, a] { return p.k }

func (p ref[Pair[a, b]]) V() view[byte, b] { return p.v }

// SetV stores data of lifetime b into the field of lifetime b.
func (p mut[Pair[a, b]]) SetV(v view[byte, b]) {
	p.v = v
	p.n = len(v)
}

// keyOf takes the pair by value: the result borrows what its key does.
func keyOf[a, b lifetime](p Pair[a, b]) view[byte, a] { return p.k }

// Swap exchanges the fields of a pair whose two lifetimes are the same.
func (p mut[Pair[a, a]]) Swap() { p.k, p.v = p.v, p.k }

// Outer nests a pair with its lifetimes exchanged.
type Outer[a, b lifetime] struct {
	p     Pair[b, a]
	extra view[byte, a]
}

func (o ref[Outer[a, b]]) Inner() view[byte, b] { return o.p.k }

// keyAfter returns early while the value buffer is destroyed: the key
// it returns borrows only keys.
func keyAfter(keys ref[Buf], early bool) view[byte] {
	vals := newBuf("vals-early", "v")
	p := mk(keys.data[:], vals.data[:])
	if early {
		return p.K()
	}
	fmt.Println(string(p.V()))
	return p.K()
}

func panicky(keys ref[Buf]) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	panicWith(keys)
}

// panicWith unwinds while the pair and both buffers are live.
func panicWith(keys ref[Buf]) {
	vals := newBuf("vals-panic", "boom")
	p := mk(keys.data[:], vals.data[:])
	k := p.K()
	if len(k) > 0 {
		panic(string(p.V()))
	}
}

func main() {
	keys := newBuf("keys", "name")
	var k view[byte]
	{
		vals := newBuf("vals", "gbc")
		p := mk(keys.data[:], vals.data[:])
		fmt.Println(string(p.K()), string(p.V()), p.n)
		k = p.K() // borrows keys only
	} // vals destroyed while k is still used
	fmt.Println("key:", string(k))

	// a store through mut[Pair[a, b]] changes only the value's set
	other := newBuf("other", "other")
	p := mk(keys.data[:], other.data[:])
	k2 := p.K()
	{
		short := newBuf("short", "short")
		p.SetV(short.data[:])
		fmt.Println(string(p.V()), p.n)
	}
	fmt.Println("key after SetV:", string(k2))

	// by value, and through a nested struct with exchanged lifetimes
	var k3 view[byte]
	{
		vals := newBuf("vals2", "x")
		k3 = keyOf(mk(keys.data[:], vals.data[:]))
	}
	fmt.Println("keyOf:", string(k3))
	var inner view[byte]
	{
		vals := newBuf("vals3", "y")
		o := Outer{p: mk(keys.data[:], vals.data[:]), extra: vals.data[:]}
		inner = o.Inner()
		fmt.Println(string(o.extra))
	}
	fmt.Println("inner:", string(inner))

	// one lifetime twice: the fields may be exchanged
	{
		x := newBuf("x", "left")
		y := newBuf("y", "right")
		q := mk(x.data[:], y.data[:])
		q.Swap()
		fmt.Println(string(q.K()), string(q.V()))
	}

	fmt.Println("early:", string(keyAfter(&keys, true)))
	fmt.Println("late:", string(keyAfter(&keys, false)))
	panicky(&keys)
	fmt.Println("exit")
}

// Equivalent Go program (go run prints the same):
//
//	package main
//
//	import "fmt"
//
//
//	type Buf struct {
//		name string
//		data []byte
//	}
//
//	func (b *Buf) Drop() {
//		fmt.Println("drop", b.name)
//	}
//
//	func newBuf(name, s string) Buf { return Buf{name: name, data: []byte(s)} }
//
//	type Pair struct {
//		k, v []byte
//		n    int
//	}
//
//	func mk(k, v []byte) Pair { return Pair{k: k, v: v, n: len(v)} }
//
//	func (p *Pair) K() []byte { return p.k }
//	func (p *Pair) V() []byte { return p.v }
//	func (p *Pair) SetV(v []byte) {
//		p.v = v
//		p.n = len(v)
//	}
//	func keyOf(p Pair) []byte { return p.k }
//	func (p *Pair) Swap()     { p.k, p.v = p.v, p.k }
//
//	type Outer struct {
//		p     Pair
//		extra []byte
//	}
//
//	func (o *Outer) Inner() []byte { return o.p.k }
//
//	func keyAfter(keys *Buf, early bool) []byte {
//		vals := newBuf("vals-early", "v")
//		defer vals.Drop()
//		p := mk(keys.data[:], vals.data[:])
//		if early {
//			return p.K()
//		}
//		fmt.Println(string(p.V()))
//		return p.K()
//	}
//
//	func panicky(keys *Buf) {
//		defer func() {
//			if r := recover(); r != nil {
//				fmt.Println("recovered:", r)
//			}
//		}()
//		panicWith(keys)
//	}
//
//	func panicWith(keys *Buf) {
//		vals := newBuf("vals-panic", "boom")
//		defer vals.Drop()
//		p := mk(keys.data[:], vals.data[:])
//		k := p.K()
//		if len(k) > 0 {
//			panic(string(p.V()))
//		}
//	}
//
//	func main() {
//		keys := newBuf("keys", "name")
//		defer keys.Drop()
//		var k []byte
//		func() {
//			vals := newBuf("vals", "gbc")
//			defer vals.Drop()
//			p := mk(keys.data[:], vals.data[:])
//			fmt.Println(string(p.K()), string(p.V()), p.n)
//			k = p.K()
//		}()
//		fmt.Println("key:", string(k))
//		other := newBuf("other", "other")
//		defer other.Drop()
//		p := mk(keys.data[:], other.data[:])
//		k2 := p.K()
//		func() {
//			short := newBuf("short", "short")
//			defer short.Drop()
//			p.SetV(short.data[:])
//			fmt.Println(string(p.V()), p.n)
//		}()
//		fmt.Println("key after SetV:", string(k2))
//		var k3 []byte
//		func() {
//			vals := newBuf("vals2", "x")
//			defer vals.Drop()
//			k3 = keyOf(mk(keys.data[:], vals.data[:]))
//		}()
//		fmt.Println("keyOf:", string(k3))
//		var inner []byte
//		func() {
//			vals := newBuf("vals3", "y")
//			defer vals.Drop()
//			o := Outer{p: mk(keys.data[:], vals.data[:]), extra: vals.data[:]}
//			inner = o.Inner()
//			fmt.Println(string(o.extra))
//		}()
//		fmt.Println("inner:", string(inner))
//		func() {
//			x := newBuf("x", "left")
//			defer x.Drop()
//			y := newBuf("y", "right")
//			defer y.Drop()
//			q := mk(x.data[:], y.data[:])
//			q.Swap()
//			fmt.Println(string(q.K()), string(q.V()))
//		}()
//		fmt.Println("early:", string(keyAfter(&keys, true)))
//		fmt.Println("late:", string(keyAfter(&keys, false)))
//		panicky(&keys)
//		fmt.Println("exit")
//	}
