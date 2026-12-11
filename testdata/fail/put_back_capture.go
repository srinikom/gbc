package main

// A closure moving a captured variable is accepted only when the same
// statement assigns the variable again, using it once (M94 T21); a move
// that does not put a value back keeps its error.

import (
	"errors"
	"fmt"
)

type wrapped struct {
	a, b error
}

func (w *wrapped) Error() string { return fmt.Sprint(w.a, w.b) }

var errBad = errors.New("bad")

func kept() (err error) {
	var last error
	defer func() {
		last = err // ERROR move "cannot move captured variable err out of a borrowing closure"
		fmt.Println(last)
	}()
	return errBad
}

func twice() (err error) {
	defer func() {
		if err != nil {
			err = &wrapped{a: err, b: err} // ERROR move "cannot move captured variable err out of a borrowing closure"
		}
	}()
	return errBad
}

func other() (err error) {
	var e2 error
	defer func() {
		e2 = &wrapped{a: err} // ERROR move "cannot move captured variable err out of a borrowing closure"
		fmt.Println(e2)
	}()
	return errBad
}

func main() {
	fmt.Println(kept(), twice(), other())
}
