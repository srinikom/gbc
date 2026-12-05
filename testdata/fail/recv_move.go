package main

// A consuming method (//gbc:recv own, M57) called through a borrowed
// pointer would move out of the borrow. Converted from
// testdata/gbcsyntax/fail/recv_move.go.

type Wrap struct{ S string }

//gbc:recv own
func (w Wrap) Consume() {}

func (w *Wrap) Look() {}

func valueRecv(w *Wrap) {
	w.Look()
	w.Consume() // ERROR move "cannot move out of w to call Wrap.Consume"
}

func main() {}
