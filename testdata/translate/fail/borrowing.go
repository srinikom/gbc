package main

// Struct types that store borrowed data but cannot become borrowing
// structs (M23, docs/design/0025-translator-lifetimes.md decision 5).
// Each case uses its own struct type.

import "fmt"

type Config struct{ limit int }

// Mixed owning and borrowing stores into one field.
type Buf struct{ data []byte }

// Compared with nil.
type Node struct{ cfg *Config }

// A literal leaves a borrowing field unset.
type Pair struct {
	a []int
	b []int
}

// A zero value.
type Cur struct{ src []byte }

// Stored in a slice, a map, a box, an interface, an owning closure, a
// channel and a goroutine.
type InSlice struct{ s []int }
type InMap struct{ s []int }
type InBox struct{ s []int }
type InIface struct{ s []int }
type InClosure struct{ s []int }
type InChan struct{ s []int }
type InGo struct{ s []int }

// A generic struct.
type Gen[T any] struct{ s []T } // CANNOT "generic struct Gen cannot borrow"

// A field pointing to a type that itself borrows.
type Lexer struct{ src []byte }
type Parser struct {
	lx *Lexer // CANNOT "Parser.lx refers to Lexer, which borrows"
}

func show(x any) { fmt.Println(x) }

func main() {
	src := []byte("hello world")
	nums := []int{1, 2, 3}
	cfg := Config{3}

	own := Buf{data: make([]byte, 4)}
	bor := Buf{data: src[2:]} // CANNOT "Buf.data both owns and borrows its slice (use -clone"
	fmt.Println(len(own.data), len(bor.data))

	n := Node{cfg: &cfg}
	if n.cfg == nil { // CANNOT "Node.cfg is compared with nil; GBC references are never nil"
		return
	}

	p := Pair{a: nums[:]} // CANNOT "Pair literal leaves b unset"
	fmt.Println(len(p.a))

	var c Cur // CANNOT "Cur has a zero value here"
	c.src = src[:]
	fmt.Println(len(c.src))

	is := InSlice{s: nums[:]}
	xs := []InSlice{is} // CANNOT "InSlice borrows and cannot be stored in a slice"
	fmt.Println(len(xs))

	im := InMap{s: nums[:]}
	m := map[string]InMap{"a": im} // CANNOT "InMap borrows and cannot be stored in a map"
	fmt.Println(len(m))

	ib := &InBox{s: nums[:]} // CANNOT "InBox borrows and cannot be stored in a box"
	fmt.Println(len(ib.s))

	ii := InIface{s: nums[:]}
	show(ii) // CANNOT "InIface borrows and cannot be stored in an interface"

	ic := InClosure{s: nums[:]}
	f := func() int { return len(ic.s) } // CANNOT "InClosure borrows and cannot be captured by an owning closure"
	fs := []func() int{f}
	fmt.Println(fs[0]())

	ch := make(chan InChan, 1) // CANNOT "InChan borrows and cannot be sent over a channel"
	ch <- InChan{s: nums[:]}
	fmt.Println(len((<-ch).s))

	ig := InGo{s: nums[:]}
	done := make(chan bool)
	go func() { fmt.Println(len(ig.s)); done <- true }() // CANNOT "InGo borrows and cannot be used by a goroutine"
	<-done

	g := Gen[int]{s: nums[:]}
	fmt.Println(len(g.s))

	lx := Lexer{src: src[:]}
	ps := Parser{lx: &lx}
	fmt.Println(len(ps.lx.src))
}
