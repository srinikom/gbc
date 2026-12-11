// Handle identity (docs/design/0073-borrowing-struct-shapes.md decision
// 5) compares two //gbc:shared handles; a handle compared with a
// borrowed reference stays rejected: a method's receiver of a shared
// type is a ref[ctx], not a handle.
package main

import "fmt"

//gbc:shared
type ctx struct{ gen int }

type node struct{ cow *ctx }

func (c *ctx) owns(n *node) bool {
	return n.cow == c // ERROR type "mismatched types rc[cell[ctx]] and ctx"
}

func main() {
	c := &ctx{}
	n := &node{cow: c}
	fmt.Println(c.owns(n))
}
