//go:build gbc

package main

import "fmt"

// Split from fail/method_values.go (M53 T6). Owning method values
// (&lg.Write) have no Go form, and the translator rejects a method value
// used as one; a method value of a call's result with a pointer receiver
// (newCounter().Get) is a Go type error.

type Counter struct{ N int }

func (c ref[Counter]) Get() int { return c.N }
func (c mut[Counter]) Drop()    {}

type Log struct{ Lines []string }

func (l mut[Log]) Write(s string) { l.Lines = append(l.Lines, s) }

func newCounter() Counter { return Counter{} }

func useAfterOwned() {
	lg := Log{}
	w := &lg.Write
	fmt.Println(lg.Lines) // ERROR move "use of moved value: lg"
	w("x")
}

func temporaryReceiver() {
	t := newCounter().Get // ERROR lifetime "temporary value dropped while borrowed"
	fmt.Println(t())
}

func ownedMoveOutOfRef(r mut[Log]) *func(string) {
	return &r.Write // ERROR move "cannot move out of *r, which is behind a reference"
}

func main() {}
