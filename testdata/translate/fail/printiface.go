package main

import "fmt"

type shape interface{ area() int }

type solid interface{ volume() int }

type sq struct{ side int }

func (s sq) area() int { return s.side * s.side }

type tri struct{ base int }

func (t tri) volume() int { return t.base / 2 }

type pt struct{ x int }

func (p *pt) String() string { return "pt" }

type box struct{ s shape }

func main() {
	var a shape = sq{2}
	fmt.Println(a)         // stored by value only: printed with a _show helper
	fmt.Print(a, "\n")     // CANNOT "with fmt.Print is not supported"
	fmt.Printf("%+v\n", a) // CANNOT "verb other than %v"
	fmt.Println(box{a})    // CANNOT "inside a box is not supported"
	var c any = pt{1}
	fmt.Println(c) // CANNOT "pointer-receiver String method"
	var b solid = tri{3}
	var b2 solid = &tri{4}
	fmt.Println(b, b2) // CANNOT "stores both main.tri and *main.tri"
}
