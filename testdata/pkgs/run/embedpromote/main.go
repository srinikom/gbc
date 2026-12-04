package main

// Exported fields and methods promoted through an unexported embedded
// field of another package's type, directly and through an interface
// (maintenance fix: GBC rejected them; Go accepts them).

import (
	"fmt"

	"example.com/embedpromote/lib"
)

func logTo(l mut[lib.Logger], s ref[string]) { l.Log(s) }

func main() {
	t := lib.NewT("t")
	t.Log(&"hello")
	logTo(mut(t), &"via interface")
	t.Count += 10
	b := lib.NewB("b", 3)
	b.Log(&"bench")
	fmt.Println(t.Name(), t.Logs(), t.Count, t.Sub)
	fmt.Println(b.Name(), b.Logs(), b.Count, b.N)
}

// The equivalent Go program (the golden is its go run output):
//
//	// lib
//	type common struct {
//		Count int
//		name  string
//		logs  []string
//	}
//	func (c *common) Log(s string)   { c.logs = append(c.logs, s); c.Count++ }
//	func (c *common) Name() string   { return c.name }
//	func (c *common) Logs() string   { return fmt.Sprint(c.logs) }
//	type T struct { common; Sub int }
//	type B struct { common; N int }
//	func NewT(name string) *T        { return &T{common: common{name: name}} }
//	func NewB(name string, n int) *B { return &B{common: common{name: name}, N: n} }
//	type Logger interface { Log(s string); Name() string }
//
//	// main
//	func logTo(l lib.Logger, s string) { l.Log(s) }
//	func main() {
//		t := lib.NewT("t")
//		t.Log("hello")
//		logTo(t, "via interface")
//		t.Count += 10
//		b := lib.NewB("b", 3)
//		b.Log("bench")
//		fmt.Println(t.Name(), t.Logs(), t.Count, t.Sub)
//		fmt.Println(b.Name(), b.Logs(), b.Count, b.N)
//	}
