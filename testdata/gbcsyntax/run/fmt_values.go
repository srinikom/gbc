//go:build gbc

package main

// fmt function values (docs/design/0032-shared-closures.md decisions
// 4-6): p := fmt.Println is a plain func value with borrowed arguments,
// func(a ...ref[any]) (int, error). An argument that is not a reference
// is borrowed for the call (a variable or field as &x, a constant or a
// temporary materialized for the statement), and prints like a direct
// fmt operand: a struct prints as {1 2}, not as an interface's &{1 2}.

import (
	"bufio"
	"fmt"
	"os"
)

type pt struct{ x, y int }

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

// a pointer-receiver String: not called for a value, as in Go
func (r ref[Res]) String() string { return "Res(" + r.name + ")" }

type celsius float64

// a value-receiver String: called
func (c celsius) String() string { return fmt.Sprintf("%.1fC", float64(c)) }

func label() string { return "temp" }

func mk(name string) Res { return Res{name: name} }

// Printf passed as a parameter
func report(logf func(format ref[string], a ...ref[any]) (int, error), n int) {
	logf(&"report %d: %5.2f|%-4s|%x\n", n, 2.5, "ab", 255)
}

// Sprintf as a value, called many times
func table(sf func(format ref[string], a ...ref[any]) string) string {
	out := ""
	for i := range 3 {
		out += sf(&"[%d:%03d]", i, i*7)
	}
	return out
}

func main() {
	p := fmt.Println
	x := 5
	s := "hi"
	q := pt{1, 2}
	arr := [2]int{3, 4}
	sl := []string{"a", "b"}
	var e any = &pt{1, 2}
	// constants, variables, fields, temporaries, references, interfaces
	n, err := p("vals:", 3, x, s, q, q.y, &q, arr, sl, label(), e, nil, 1.5, true)
	p(n, err)
	var p2 = fmt.Println
	p2("var form", x+1, len(sl))
	// a value with a String method; a temporary Res is dropped after
	// the statement
	r := Res{name: "r"}
	p("res:", r, mk("t"), &r, celsius(21.5))
	p("after")
	// a composite literal and a called function literal: temporaries
	p(Res{name: "lit"}, func() int { return x * 2 }(), pt{x: 7})
	report(fmt.Printf, 1)
	pf := fmt.Printf
	report(pf, 2)
	p(table(fmt.Sprintf))
	sp := fmt.Sprint
	sln := fmt.Sprintln
	p(sp("a", 1, 2, "b", q), len(sln("a", 1)))
	ef := fmt.Errorf
	werr := ef(&"code %d", 42)
	p(werr)
	// Fprintf to a file through a value
	name := "fmt_values.txt"
	f, ferr := os.Create(&name)
	if ferr != nil {
		return
	}
	fpf := fmt.Fprintf
	for i := range 2 {
		fpf(&*f, &"line %d %v\n", i, q)
	}
	fln := fmt.Fprintln
	fln(&*f, "last", arr)
	f.Close()
	h, _ := os.Open(&name)
	sc := bufio.NewScanner(&h)
	for sc.Scan() {
		p("read:", sc.Text())
	}
	os.Remove(&name)
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"bufio"
//		"fmt"
//		"os"
//	)
//
//	type pt struct{ x, y int }
//
//	type Res struct{ name string }
//
//	func (r *Res) String() string { return "Res(" + r.name + ")" }
//
//	type celsius float64
//
//	func (c celsius) String() string { return fmt.Sprintf("%.1fC", float64(c)) }
//
//	func label() string { return "temp" }
//
//	func mk(name string) Res { return Res{name: name} }
//
//	func report(logf func(format string, a ...any) (int, error), n int) {
//		logf("report %d: %5.2f|%-4s|%x\n", n, 2.5, "ab", 255)
//	}
//
//	func table(sf func(format string, a ...any) string) string {
//		out := ""
//		for i := range 3 {
//			out += sf("[%d:%03d]", i, i*7)
//		}
//		return out
//	}
//
//	func main() {
//		p := fmt.Println
//		x := 5
//		s := "hi"
//		q := pt{1, 2}
//		arr := [2]int{3, 4}
//		sl := []string{"a", "b"}
//		var e any = &pt{1, 2}
//		n, err := p("vals:", 3, x, s, q, q.y, &q, arr, sl, label(), e, nil, 1.5, true)
//		p(n, err)
//		var p2 = fmt.Println
//		p2("var form", x+1, len(sl))
//		r := Res{name: "r"}
//		p("res:", r, mk("t"), &r, celsius(21.5))
//		fmt.Println("drop t")
//		p("after")
//		p(Res{name: "lit"}, func() int { return x * 2 }(), pt{x: 7})
//		fmt.Println("drop lit")
//		report(fmt.Printf, 1)
//		pf := fmt.Printf
//		report(pf, 2)
//		p(table(fmt.Sprintf))
//		sp := fmt.Sprint
//		sln := fmt.Sprintln
//		p(sp("a", 1, 2, "b", q), len(sln("a", 1)))
//		ef := fmt.Errorf
//		werr := ef("code %d", 42)
//		p(werr)
//		name := "fmt_values.txt"
//		f, ferr := os.Create(name)
//		if ferr != nil {
//			return
//		}
//		fpf := fmt.Fprintf
//		for i := range 2 {
//			fpf(f, "line %d %v\n", i, q)
//		}
//		fln := fmt.Fprintln
//		fln(f, "last", arr)
//		f.Close()
//		h, _ := os.Open(name)
//		sc := bufio.NewScanner(h)
//		for sc.Scan() {
//			p("read:", sc.Text())
//		}
//		os.Remove(name)
//		fmt.Println("drop r")
//	}
