// gocompat
// Functions written on one line whose bodies the translator rewrites:
// a //gbc:closer Close (the closed-flag guard goes after its {), a
// //gbc:drop Drop, an init function that becomes a global's
// initializer (a return goes before its }), a defer w.Flush() moved to
// the function's exit and a sync.Once body. Each inserted statement
// ran into the one-line body ("expected ';', found fmt").
package main

import (
	"bufio"
	"fmt"
	"os"
	"sync"
)

type Conn struct{ name string }

//gbc:closer
func (c *Conn) Close() error { fmt.Println("close", c.name); return nil }

type Res struct{ n int }

//gbc:drop
func (r *Res) Drop() { r.n = 0 }

var table map[string]int

func init() { table = map[string]int{"a": 1, "b": 2} }

var (
	once  sync.Once
	count int
)

func setup() { count = 3 }

func write(w *bufio.Writer, s string) { defer w.Flush(); fmt.Fprintln(w, s) }

func use(name string) {
	c := &Conn{name: name}
	if name == "early" {
		c.Close()
		return
	}
	fmt.Println("use", c.name)
	c.Close()
}

func main() {
	use("early")
	use("late")
	r := &Res{n: 1}
	fmt.Println("res", r.n)
	fmt.Println("table", table["a"], table["b"])
	once.Do(setup)
	once.Do(setup)
	fmt.Println("count", count)
	write(bufio.NewWriter(os.Stdout), "flushed")
}
