// gocompat
// fmt calls a Go value-receiver String or Error method of a type that is
// not Copy (lowered to a ref receiver marked /*gbc:value*/; M42 T7, the
// coordinator's decision of 2026-12-05): printed directly, through a
// borrowed interface parameter, through fmt function values, embedded,
// in fields, slices and maps, wrapped by Errorf; a pointer-receiver
// String is still not called on a value.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type Plant struct {
	Name   string
	Origin []string
}

func (p Plant) String() string {
	return fmt.Sprintf("Plant %s from %s", p.Name, strings.Join(p.Origin, "/"))
}

type Fault struct {
	Code int
	Msg  string
}

func (f Fault) Error() string { return fmt.Sprintf("fault %d: %s", f.Code, f.Msg) }

// Ptr's String has a pointer receiver: Go does not call it for values.
type Ptr struct {
	Name string
}

func (p *Ptr) String() string { return "ptr " + p.Name }

type Outer struct {
	Plant
	N int
}

type Wrap struct {
	P Plant
	F Fault
}

func show(x any) {
	fmt.Println(x)
	fmt.Printf("%v|%s|%q|%+v\n", x, x, x, x)
}

type Stringer interface{ String() string }

func showStringer(s Stringer) {
	fmt.Println(s, s.String())
}

func main() {
	p := Plant{Name: "Coffee", Origin: []string{"Ethiopia", "Brazil"}}
	f := Fault{Code: 7, Msg: "bad"}
	// direct operands
	fmt.Println(p, f)
	fmt.Printf("%v %s %q %+v %d\n", p, p, p, p, len(p.Name))
	fmt.Print(p, "\n")
	s := fmt.Sprint(p, f)
	fmt.Println(s, len(fmt.Sprintf("%v", f)))
	fmt.Fprintln(os.Stdout, p)
	err := fmt.Errorf("wrapped: %v / %w", p, f)
	fmt.Println(err)
	var target Fault
	if errors.As(err, &target) {
		fmt.Println("as", target.Code, target)
	}
	// a borrowed interface parameter
	show(p)
	show(f)
	showStringer(p)
	// fmt function values
	pr := fmt.Println
	pr(p, f)
	pf := fmt.Printf
	pf("%v and %v\n", p, f)
	sp := fmt.Sprint
	fmt.Println(sp(p))
	// promoted through embedding, in fields, slices and maps
	//gbc:clone
	o := Outer{Plant: p, N: 1}
	fmt.Println(o)
	fmt.Printf("%v %+v\n", o, o)
	//gbc:clone
	w := Wrap{P: p, F: f}
	fmt.Println(w)
	//gbc:clone
	fmt.Println([]Plant{p, {Name: "Tea"}})
	fmt.Println(map[string]Plant{"a": p})
	// a pointer receiver: not called on values, called on boxes
	q := Ptr{Name: "q"}
	fmt.Println(q)
	fmt.Println(&q)
	bp := &Plant{Name: "Box"}
	fmt.Println(bp)
}
