// gocompat

// Consuming receivers (M57, docs/design/0044-consuming-receivers.md
// decisions 1-2): //gbc:recv own makes a value receiver owned, so Build
// and Into take the builder and Report the counter; calls move them (Go
// copies them, and nothing uses them afterwards). Destructor order:
// recv_own_drop.go.
package main

import (
	"fmt"
	"strings"
)

type Builder struct {
	parts []string
	sep   string
}

func (b *Builder) Add(s string) { b.parts = append(b.parts, s) }

// Build consumes the builder.
//
//gbc:recv own
func (b Builder) Build() string { return strings.Join(b.parts, b.sep) }

// Into hands the parts over to the caller.
//
//gbc:recv own
func (b Builder) Into() []string { return b.parts }

type Counter struct {
	name string
	hits []int
}

// Report consumes the counter in a goroutine.
//
//gbc:recv own
func (c Counter) Report(done chan<- string) {
	done <- fmt.Sprint(c.name, "=", len(c.hits))
}

// Point is Copy: own changes nothing, the call copies it.
type Point struct{ X, Y int }

//gbc:recv own
func (p Point) Sum() int { return p.X + p.Y }

func build(words ...string) string {
	b := Builder{sep: "+"}
	for _, w := range words {
		b.Add(w)
	}
	return b.Build()
}

func main() {
	fmt.Println(build("a", "b", "c"))

	b := Builder{sep: "-"}
	b.Add("x")
	b.Add("y")
	parts := b.Into()
	parts = append(parts, "z")
	fmt.Println(parts, len(parts))

	boxed := &Builder{sep: ","}
	boxed.Add("p")
	boxed.Add("q")
	fmt.Println(boxed.Build()) // moves the builder out of its box

	done := make(chan string)
	c := Counter{name: "hits", hits: []int{1, 2, 3}}
	go c.Report(done)
	fmt.Println(<-done)

	p := Point{1, 2}
	fmt.Println(p.Sum(), p.Sum(), p)
}
