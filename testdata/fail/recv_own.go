package main

// Consuming receivers (M57, docs/design/0044-consuming-receivers.md
// decisions 1-2): a call of a //gbc:recv own method moves its receiver,
// which cannot come from behind a borrow. Interfaces: recv_own_iface.go.

import (
	"fmt"
	"strings"
)

type Builder struct{ parts []string }

func (b *Builder) Add(s string) { b.parts = append(b.parts, s) }

//gbc:recv own
func (b Builder) Build() string { return strings.Join(b.parts, ",") }

type Holder struct{ b Builder }

func useAfterBuild() {
	b := Builder{}
	b.Add("x")
	//gbc:move
	s := b.Build()
	b.Add("y") // ERROR move "use of moved value: b"
	fmt.Println(s)
}

func buildTwice() {
	b := Builder{}
	//gbc:move
	fmt.Println(b.Build())
	fmt.Println(b.Build()) // ERROR move "use of moved value: b"
}

func (h *Holder) Finish() string {
	return h.b.Build() // ERROR move "cannot move out of h.b"
}

func main() {}
