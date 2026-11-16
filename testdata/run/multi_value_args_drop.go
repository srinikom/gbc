package main

// f(g()) and cleanup (M22, docs/design/0024-go-compat-gaps.md): owned
// results move into the parameters; results the callee does not consume
// are destroyed at the end of the statement, also when the callee panics.

import (
	"fmt"
	"sync/atomic"
)

var drops atomic.Int64

type R struct{ name string }

func (r mut[R]) Drop() {
	drops.Add(1)
	fmt.Println("drop", r.name)
}

type Pair struct{ a, b R }

func mk2(x, y string) (R, R)              { return R{x}, R{y} }
func mkN(x string) (int, R)               { return 7, R{x} }
func consume(a R, b R)                    { fmt.Println("consume", a.name, b.name) }
func keepSecond(n int, r R) R             { fmt.Println("keep", n); return r }
func boom(a R, b R)                       { panic("boom " + a.name + b.name) }
func count(xs ...R) int                   { return len(xs) }
func countBoom(xs ...R) int               { panic(fmt.Sprint("count boom ", len(xs))) }
func halves(p ref[Pair]) (ref[R], ref[R]) { return &p.a, &p.b }
func names(a ref[R], b ref[R]) string     { return a.name + "+" + b.name }

func catch(what string, f *func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r, "drops:", drops.Load())
		}
	}()
	fmt.Println("--", what)
	f()
}

func deferred() {
	defer fmt.Println(mk2("d1", "d2"))
	defer consume(mk2("c1", "c2"))
	fmt.Println("body of deferred, drops:", drops.Load())
}

func main() {
	consume(mk2("a1", "a2")) // moved into the parameters, dropped by consume
	fmt.Println("after consume, drops:", drops.Load())

	fmt.Println(mk2("p1", "p2")) // printing only reads: dropped at the end of the statement
	fmt.Println("after print, drops:", drops.Load())

	k := keepSecond(mkN("k"))
	fmt.Println("kept", k.name, "drops:", drops.Load())

	fmt.Println("count", count(mk2("v1", "v2"))) // the ... array is the caller's temporary
	fmt.Println("after count, drops:", drops.Load())

	p := Pair{R{"h1"}, R{"h2"}}
	fmt.Println(names(halves(&p))) // reference results keep their loans
	fmt.Println("after halves, drops:", drops.Load())

	catch("callee panics", &func() { boom(mk2("b1", "b2")) })
	catch("variadic callee panics", &func() { fmt.Println(countBoom(mk2("w1", "w2"))) })

	deferred()
	fmt.Println("after deferred, drops:", drops.Load())
}
