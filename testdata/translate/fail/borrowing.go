package main

// Struct types that store borrowed data but cannot become borrowing
// structs (M23, docs/design/0025-translator-lifetimes.md decision 5).
// Each case uses its own struct type. Unset fields and zero values:
// fail/zero_fields.go (0052 decisions 1, 2).

import "fmt"

type Config struct{ limit int }

// Mixed owning and borrowing stores into one field.
type Buf struct{ data []string } // strings: no maybe field (0052 decision 4b)

// A view compared with nil (a pointer field's comparison is a
// constant, 0043 decision 4; Go tells a nil slice from an empty one).
type Node struct{ cfg []int }

// Stored in a slice, a map, a box (other than a local x := &S{...}, a
// value since M68), an interface, an owning closure, a channel and a
// goroutine.
type InSlice struct{ s []int }
type InMap struct{ s []int }
type InBox struct{ s []int }
type InIface struct{ s []int }
type InClosure struct{ s []int }
type InChan struct{ s []int }
type InGo struct{ s []int }

// A field pointing to a type that itself borrows.
type Lexer struct{ src []byte }
type Parser struct {
	lx *Lexer // CANNOT "Parser.lx refers to Lexer, which borrows"
}

func show(x any) { fmt.Println(x) }

func boxLen(b *InBox) int { return len(b.s) }

func main() {
	src := []byte("hello world")
	nums, words := []int{1, 2, 3}, []string{"a", "b", "c"}

	own := newBuf()
	bor := Buf{data: words[2:]} // CANNOT "Buf.data both owns and borrows its slice (add //gbc:clone above field Buf.data (line 13) to own copies"
	fmt.Println(len(own.data), len(bor.data))

	n := Node{cfg: nums[1:]}
	if n.cfg == nil { // CANNOT "Node.cfg is compared with nil; GBC references are never nil"
		return
	}

	is := InSlice{s: nums[:]}
	xs := []InSlice{is} // CANNOT "InSlice borrows and cannot be stored in a slice"
	fmt.Println(len(xs))

	im := InMap{s: nums[:]}
	m := map[string]InMap{"a": im} // CANNOT "InMap borrows and cannot be stored in a map"
	fmt.Println(len(m))

	fmt.Println(boxLen(&InBox{s: nums[:]})) // CANNOT "InBox borrows and cannot be stored in a box"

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

	lx := Lexer{src: src[:]}
	ps := Parser{lx: &lx}
	fmt.Println(len(ps.lx.src))
}

// newBuf returns the owned Buf: not hoisted (0052 decision 4a).
func newBuf() Buf { return Buf{data: make([]string, 4)} }
