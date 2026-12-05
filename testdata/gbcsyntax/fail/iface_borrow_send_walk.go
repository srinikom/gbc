//go:build gbc

package main

// Borrowed interfaces reaching a wg.Go goroutine through func values
// (docs/design/0051-borrowed-interface-send.md): the borrow checker walks
// the closures the goroutine calls. A method value bound through a
// borrowed interface captures the dynamic value (*r), whose type is the
// interface's; the walk checks the borrowed interface r instead (found in
// M44 planning: accepted before, and raced).

import "sync"

type cellGetter struct{ c cell[int] }

func (x ref[cellGetter]) Get() int {
	m := x.c.BorrowMut()
	*m++
	return *m
}

type getter interface{ Get() int }

func methodValue() {
	v := cellGetter{cell(0)}
	var r ref[getter] = &v
	f := r.Get
	var wg sync.WaitGroup
	wg.Go(func() { _ = f() }) // ERROR send "wg.Go: the goroutine cannot call f, which captures r (type ref[getter]): it holds a borrowed interface"
	_ = r.Get()
	wg.Wait()
}

func mutMethodValue() {
	v := cellGetter{cell(0)}
	var m mut[getter] = mut(v)
	f := m.Get
	var wg sync.WaitGroup
	wg.Go(func() { _ = f() }) // ERROR send "wg.Go: the goroutine cannot call f, which captures m (type mut[getter]): it holds a borrowed interface"
	wg.Wait()
}

func closure() {
	v := cellGetter{cell(0)}
	var r ref[getter] = &v
	f := func() int { return r.Get() }
	g := func() int { return f() + 1 }
	var wg sync.WaitGroup
	wg.Go(func() { _ = g() }) // ERROR send "wg.Go: the goroutine cannot call g, which captures r (type ref[getter]): it holds a borrowed interface"
	_ = r.Get()
	wg.Wait()
}

// a method value of the concrete value is checked as before
func concrete() {
	v := cellGetter{cell(0)}
	f := v.Get
	var wg sync.WaitGroup
	wg.Go(func() { _ = f() }) // ERROR send "wg.Go: the goroutine cannot call f, which captures v (type cellGetter): it contains a cell[int]"
	wg.Wait()
}

func main() {}
