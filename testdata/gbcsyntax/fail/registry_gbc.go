//go:build gbc

package main

// Init-only registries (docs/design/0059-package-init-order.md decision
// 4): every route by which a registry could be read during package
// initialization (rule R), written after main starts (rule W), or used
// by a registration function other than by a registration statement
// (rule F).

import "fmt"

// ---- rule R: reads during initialization ----

//gbc:registry
var r1 []string

func reg1(s string) { r1 = append(r1, s) }

func peek1() int { return len(r1) } // ERROR mutability "registry r1 is read by peek1, which may run during package initialization"

var n1 = peek1() // read from a package-level initializer

//gbc:registry
var r2 = map[string]int{}

func reg2(k string, v int) { r2[k] = v }

func count2() int { return r2["a"] } // ERROR mutability "registry r2 is read by count2, which may run during package initialization (before every registration is done): an init function of package main calls count2; read it only after main starts"

type Sizer interface{ Size() int }

type S struct{}

//gbc:registry
var r3 []int

func reg3(v int) { r3 = append(r3, v) }

func (s ref[S]) Size() int { return len(r3) } // ERROR mutability "registry r3 is read by S.Size, which may run during package initialization"

//gbc:registry
var r4 []int

func reg4(v int) { r4 = append(r4, v) }

func size4() int { return len(r4) } // ERROR mutability "calls a function value, which may be size4"

func apply(f func() int) int { return f() }

//gbc:registry
var r5 []int

func reg5(v int) { r5 = append(r5, v) }

type E struct{}

func (e ref[E]) Error() string { return fmt.Sprint(len(r5)) } // ERROR mutability "registry r5 is read by E.Error, which may run during package initialization (before every registration is done): E.Error may be called by the runtime"

func init() {
	reg1("a")
	reg2("a", 1)
	fmt.Println(count2())
	reg3(1)
	var s Sizer = S{}
	fmt.Println(s.Size())
	reg4(1)
	fmt.Println(apply(size4))
	reg5(1)
}

// ---- rule W: writes after main starts ----

//gbc:registry
var w1 []string

func regW1(s string) { w1 = append(w1, s) }

//gbc:registry
var w2 []string

func regW2(s string) { w2 = append(w2, s) }

//gbc:registry
var w3 []string

func regW3(s string) { w3 = append(w3, s) }

func later(f func(string)) { f("x") }

//gbc:registry
var w4 []string

func regW4(s string) { w4 = append(w4, s) }

type T struct{}

func (t ref[T]) Setup() {
	regW4("t") // ERROR mutability "registration function regW4 writes registry w4, but it may run after main starts: main calls T.Setup, T.Setup calls regW4"
}

//gbc:registry
var w5 []string

func regW5(s string) { w5 = append(w5, s) }

func init() {
	go regW2("go") // ERROR mutability "registration function regW2 writes registry w2, but it may run after main starts: a goroutine started in an init function of package main runs regW2"
	later(regW3)   // ERROR mutability "registration function regW3 writes registry w3, but it may run after main starts: regW3 is used as a value"
	f := func() {
		regW5("lit") // ERROR mutability "registration function regW5 writes registry w5, but it may run after main starts: a function literal in init may be called after main starts, a function literal in init calls regW5"
	}
	f()
}

// ---- writes outside registration functions (rule F: registry_forms_gbc.go) ----

//gbc:registry
var f3 = map[string]int{}

type U struct{}

func (u ref[U]) Add(k string) {
	f3[k] = 1 // ERROR mutability "cannot insert into map f3: package-level variables are read-only after initialization; use an atomic, mutex[T] or rwmutex[T] for shared mutable state (f3 is a registry: only registration functions of its package"
}

func main() {
	regW1("main") // ERROR mutability "registration function regW1 writes registry w1, but it may run after main starts: main calls regW1"
	fmt.Println(n1, len(w1), len(w2), len(w3), len(w4), len(w5))
	T{}.Setup()
	U{}.Add("x")
	var e error = E{}
	fmt.Println(e)
}
