// Invalid //gbc: directives (docs/design/0040-go-source-mode.md decisions
// 3-4, M48 T2): each is an error at its line; the valid ones are not.
// The file still builds with Go: directives are comments.
package main

import (
	"fmt"
	"sync"
)

//gbc:shared
type Config struct {
	Verbose bool
	Name    string
	//gbc:weak
	parent *Config
	other  Config2 //gbc:weak // CANNOT "//gbc:weak: the field is not a pointer"
	mu     sync.Mutex //gbc:guards Verbose Missing // CANNOT "//gbc:guards: the struct has no field Missing"
	mu2    sync.Mutex //gbc:guards mu2 // CANNOT "//gbc:guards: mu2 cannot guard itself"
	count  int //gbc:guards Name // CANNOT "//gbc:guards: the field is not a sync.Mutex or sync.RWMutex"
	//gbc:shared // CANNOT "//gbc:shared applies to a type or a statement, not a field"
	flag bool
}

//gbc:shared
//gbc:shared sync // CANNOT "conflicting //gbc:shared and //gbc:shared sync on one type"
type Config2 struct{ N int }

//gbc:shared fast // CANNOT "//gbc:shared: no argument, sync or arc expected"
type Config3 struct{ N int }

//gbc:borrows // CANNOT "//gbc:borrows: the type is not a struct"
type Names []string

type Store interface {
	//gbc:mut
	Put(k string)
	Get(k string) string //gbc:mut x // CANNOT "//gbc:mut: takes no arguments"
	//gbc:param k=ref
	Has(k string) bool
	Del(k string) //gbc:param x=ref // CANNOT "//gbc:param: Del has no parameter x"
	//gbc:result borrows(k) // CANNOT "//gbc:result: ref expected on an interface method (its result is a shared borrow of the receiver)"
	Find(k string) *string
	//gbc:result ref // CANNOT "//gbc:result: the method has no result"
	Clear()
}

//gbc:parm a=ref // CANNOT "unknown directive //gbc:parm (did you mean //gbc:param?)"
//gbc:frobnicate // CANNOT "unknown directive //gbc:frobnicate"
func A(a []int) int { return len(a) }

//gbc:param a=ref b=reff // CANNOT "//gbc:param: mode \"reff\": want own, ref, mut, view, mutview"
func B(a, b []int) int { return len(a) + len(b) }

//gbc:param c=ref // CANNOT "//gbc:param: C has no parameter c"
//gbc:param a // CANNOT "//gbc:param: name=MODE expected, not \"a\""
func C(a []int) int { return len(a) }

//gbc:param a=ref
//gbc:param a=mut // CANNOT "//gbc:param: parameter a pinned twice"
func D(a []int) int { return len(a) }

//gbc:recv ref // CANNOT "//gbc:recv: E is not a method"
//gbc:result borrows(x) // CANNOT "//gbc:result: E has no parameter or receiver x"
func E(a []int) int { return len(a) }

//gbc:result borrows(a, a) // CANNOT "//gbc:result: a listed twice"
func E2(a []int) []int { return a }

//gbc:result borrows() // CANNOT "//gbc:result: borrows(name) or borrows(name, name, ...) expected"
func E3(a []int) []int { return a }

//gbc:result ref // CANNOT "//gbc:result: borrows(name) or borrows(name, name, ...) expected (ref borrows(...) for a shared borrow)"
func E4(a []int) []int { return a }

//gbc:result mut borrows(a) // CANNOT "//gbc:result: borrows(name) or borrows(name, name, ...) expected"
func E5(a []int) []int { return a }

//gbc:recv own // CANNOT "//gbc:recv: own needs a value receiver (func (v T) Self), which Go copies; a pointer receiver shares the caller's value"
//gbc:result borrows(c)
func (c *Config) Self() *Config { return c }

//gbc:recv box // CANNOT "//gbc:recv: ref, mut or own expected"
func (c Config2) Get() int { return c.N }

//gbc:closer // CANNOT "//gbc:closer: applies to a Close method"
func (c *Config) Shutdown() {}

//gbc:closer
func (c *Config) Close() error { return nil }

//gbc:unsupported // CANNOT "//gbc:unsupported: one \"reason\" expected"
func F() {}

//gbc:clone // CANNOT "//gbc:clone applies to a statement or a field or a type, not a function"
func G() {}

//gbc:move // CANNOT "//gbc:move applies to a statement, not a function"
func H() {}

type Other struct{}

//gbc:drop // CANNOT "//gbc:drop: applies to a Drop method"
func (o *Other) Close() {}

func SharedSync() []int {
	//gbc:shared sync // CANNOT "//gbc:shared: no argument expected on a variable (sync applies to a type)"
	ys := []int{}
	return ys
}

func main() {
	a := []int{1, 2, 3}
	//gbc:clone
	b := a
	//gbc:clone
	//gbc:clone // CANNOT "duplicate //gbc:clone"
	c := a
	//gbc:clone
	//gbc:take // CANNOT "conflicting //gbc:clone and //gbc:take on one statement"
	d := a
	//gbc:move
	//gbc:clone // CANNOT "conflicting //gbc:move and //gbc:clone on one statement"
	f := d
	e := []int{
		//gbc:clone // CANNOT "directive //gbc:clone inside an expression"
		1,
	}
	//gbc:take // CANNOT "misplaced directive //gbc:take"

	fmt.Println(a, b, c, f, e, A(a), B(a, a), C(a), D(a), E(a))
}
