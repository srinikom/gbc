// Error identity: ==, sentinel copies and errors.Is (docs/design/0014-stdlib.md).
package main

import (
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("not found")
var ErrBad = fmt.Errorf("bad %d", 7)

type MyErr struct{ code int }

func (e ref[MyErr]) Error() string { return fmt.Sprintf("code %d", e.code) }

type Wrap struct {
	msg string
	err error
}

func (w ref[Wrap]) Error() string { return clone(w.msg) }
func (w ref[Wrap]) Is(target ref[error]) bool { return w.err == target }

type Res struct{ err error }

func find(k int) (int, error) {
	if k < 0 {
		return 0, ErrNotFound
	}
	if k == 0 {
		return 0, errors.New("not found")
	}
	return k, nil
}

func main() {
	_, err := find(-1)
	fmt.Println(err == ErrNotFound, err != ErrNotFound, err, errors.Is(&err, &ErrNotFound))
	_, err2 := find(0)
	fmt.Println(err2 == ErrNotFound, errors.Is(&err2, &ErrNotFound), err2 == err2)
	_, err3 := find(1)
	fmt.Println(err3 == nil, err3 == ErrNotFound, errors.Is(&err3, &ErrNotFound))
	var e4 error = &MyErr{3}
	fmt.Println(e4 == ErrBad, e4 == e4, errors.Is(&e4, &e4), e4)
	var w error = &Wrap{msg: "wrapped", err: ErrBad}
	fmt.Println(errors.Is(&w, &ErrBad), errors.Is(&w, &ErrNotFound), w)
	r := Res{err: ErrBad}
	fmt.Println(r.err == ErrBad, r.err)
	a, b := errors.New("x"), errors.New("x")
	fmt.Println(a == b, a.Error() == b.Error())
	var n1, n2 error
	fmt.Println(n1 == n2, errors.Is(&n1, &n2), errors.Is(&n1, &ErrBad))
}
