// gocompat

// Go evaluates the calls of an expression left to right. A call whose
// result GBC must borrow (errors.Is's arguments, &T{...} for a pointer
// parameter) is hoisted into a temporary before its statement; the calls
// written before it are now hoisted first, so they still run first: nested
// calls in arguments, method calls with side effects, calls in composite
// literals and in the right-hand side of a multi-assignment, a receive,
// the left operand of && (its right operand keeps its short circuit), a
// return list and a deferred call's arguments.
package main

import (
	"errors"
	"fmt"
	"strings"
)

var errE = errors.New("e")

type T struct{ n int }

func (t *T) A() int   { t.n++; fmt.Println("A", t.n); return t.n }
func (t *T) B() error { t.n *= 10; fmt.Println("B", t.n); return errE }
func (t *T) S() string {
	t.n += 2
	fmt.Println("S", t.n)
	return strings.Repeat("s", t.n%5)
}

type P struct {
	X int
	S string
	E bool
}

func f(s string) int { fmt.Println("f", s); return len(s) }
func g(a, b int) int { return a + b }
func h(p *P) int     { return p.X }
func mk(s string) P  { fmt.Println("mk", s); return P{X: len(s), S: s} }

func pair(t *T) (int, int) { return t.A(), t.A() }

func main() {
	t := &T{}
	// nested call arguments
	fmt.Println(t.A(), errors.Is(t.B(), errE))
	fmt.Println(f("a"), g(f("bb"), f("ccc")), h(&P{X: f("dddd")}))
	// method calls with side effects
	fmt.Println(t.S(), t.A(), errors.Is(t.B(), errE), t.S())
	// calls inside composite literals
	p := P{X: t.A(), S: t.S(), E: errors.Is(t.B(), errE)}
	fmt.Println(p)
	ps := []P{mk("x"), {X: t.A(), E: errors.Is(t.B(), errE)}}
	fmt.Println(ps)
	m := map[string]bool{t.S(): errors.Is(t.B(), errE)}
	fmt.Println(len(m))
	// multi-assignment right-hand sides
	a, b, c := t.A(), errors.Is(t.B(), errE), t.A()
	fmt.Println(a, b, c)
	var x, y int
	x, y = h(&P{X: t.A()}), t.A()
	fmt.Println(x, y)
	x, y = pair(t)
	fmt.Println(x, y)
	// a receive before a hoisted argument
	ch := make(chan int, 1)
	ch <- 7
	fmt.Println(<-ch, errors.Is(t.B(), errE))
	// && keeps its short circuit
	fmt.Println(t.A() > 1000 && errors.Is(t.B(), errE), t.A())
	if t.A() > 0 && errors.Is(t.B(), errE) {
		fmt.Println("both", t.n)
	}
	// in a return value list
	fmt.Println(two(t))
	defer fmt.Println("deferred", t.A(), errors.Is(t.B(), errE))
	fmt.Println(h(&P{X: f("q")}) + t.A() + f("r"))
}

func two(t *T) (int, bool) {
	return t.A(), errors.Is(t.B(), errE)
}
