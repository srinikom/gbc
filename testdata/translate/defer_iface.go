// Deferred interface method calls (M34 T1): GBC cannot defer a call
// through an interface, so "defer c.Close()" (a net.Conn, a response
// body) runs as a deferred literal when the receiver's variable is never
// changed afterwards: the literal calls the method on the value Go
// evaluated at the defer.
package main

import "fmt"

type closer interface {
	Close() error
	Name(prefix string) string
}

type res struct{ name string }

func (r *res) Close() error {
	fmt.Println("close", r.name)
	return nil
}

func (r *res) Name(prefix string) string { return prefix + r.name }

func open(name string) closer { return &res{name: name} }

type holder struct {
	c closer
}

func work(n string) int {
	c := open(n)
	defer c.Close()
	h := holder{c: open(n + "2")}
	defer h.c.Close()
	defer h.c.Name("x")
	fmt.Println("working", c.Name("-"), h.c.Name("+"))
	return 1
}

func main() {
	fmt.Println(work("a"))
}
