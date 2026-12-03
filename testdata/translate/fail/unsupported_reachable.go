// //gbc:unsupported functions reached from main, an initializer, a
// function value and an interface conversion (M48 T16). The bodies of
// the unsupported functions and the unreachable caller unused are not
// errors.
package main

import (
	"fmt"
	"reflect"
)

type Node struct {
	v    int
	next *Node
}

//gbc:unsupported "compares pointers"
func same(a, b *Node) bool { return a == b }

//gbc:unsupported "uses reflect"
func kind(v any) string { return reflect.TypeOf(v).Kind().String() }

type Doc struct{ s string }

//gbc:unsupported "uses reflect"
func (d *Doc) Dump() string { return reflect.TypeOf(d).String() }

func (d *Doc) Text() string { return d.s }

type texter interface{ Text() string }

func check(a, b *Node) bool {
	return same(a, b) // CANNOT "call of same, which is //gbc:unsupported: \"compares pointers\" (main → load → check → same)"
}

func load(n *Node) bool { return check(n, n.next) }

var k = describe(1)

func describe(v any) string {
	return kind(v) // CANNOT "call of kind, which is //gbc:unsupported: \"uses reflect\" (var k → describe → kind)"
}

func unused() string { return kind(2) }

//gbc:unsupported "runs first" // CANNOT "//gbc:unsupported \"runs first\": init always runs, so it cannot be unsupported"
func init() {}

func main() {
	n := &Node{v: 1, next: &Node{v: 2}}
	fmt.Println(load(n), k)
	f := kind                   // CANNOT "kind is used as a function value, but it is //gbc:unsupported: \"uses reflect\" (main → kind)"
	var t texter = &Doc{s: "x"} // CANNOT "*Doc is converted to an interface, but its method Dump is //gbc:unsupported: \"uses reflect\" (main)"
	fmt.Println(t.Text(), f(3))
}
