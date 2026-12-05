package main

// A chain of wrapped errors is owned by the outermost one and destroyed
// with it, outermost first, innermost last (docs/design/0028-error-wrapping.md):
// on return, on reassignment and while unwinding a panic.

import "fmt"

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

func (r *Res) Error() string { return "res " + r.name }

// Outer owns the error it wraps; its fields are destroyed after Drop.
type Outer struct {
	name string
	err  error
}

//gbc:drop
func (o *Outer) Drop() { fmt.Println("drop", o.name) }

func (o *Outer) Error() string { return o.name + ": " + o.err.Error() }

// chain: Outer -> fmt.Errorf error -> Res
func chain(tag string) error {
	var err error = &Res{tag + ".inner"}
	err = fmt.Errorf("%s middle: %w", tag, err)
	return &Outer{tag + ".outer", err}
}

func onReturn() {
	err := chain("ret")
	fmt.Println(err)
	fmt.Println("return")
}

func onPanic() {
	defer func() {
		r := recover()
		fmt.Println("recovered:", r)
	}()
	err := chain("panic")
	fmt.Println(err)
	panic("boom")
}

// the chain's owner is unwound; the caller recovers afterwards
func unwound() {
	err := chain("unwind")
	fmt.Println(err)
	panic("boom2")
}

func callsUnwound() {
	defer func() {
		fmt.Println("recovered:", recover())
	}()
	unwound()
}

func main() {
	onReturn()
	err := chain("reassign")
	fmt.Println(err)
	err = nil
	fmt.Println("reassigned")
	onPanic()
	callsUnwound()
	fmt.Println("end")
}
