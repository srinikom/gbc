//go:build gbc

package main

type Wrap struct{ S string }

func (w Wrap) Consume() {}

func (w ref[Wrap]) Look() {}

func valueRecv(w ref[Wrap]) {
	w.Look()
	w.Consume() // ERROR move "cannot move out of w to call Wrap.Consume"
}

func main() {}
