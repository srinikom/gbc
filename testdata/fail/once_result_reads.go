package main

// A read before Do may be returned from a method as a borrow of its
// receiver (0072 decision 1e) only as the method's result itself: a
// read bound or stored past its statement otherwise, sent on a channel
// or passed to go keeps 1c's message, a result also returning another
// value is not a borrow of the group, a read in a function the Do
// function calls is still rejected, and a variable holding the borrowed
// result must be declared with := and assigned only such results.

import (
	"errors"
	"fmt"
	"sync"
)

type Group struct {
	errOnce sync.Once
	err     error
	count   int
}

func (g *Group) report(err error) {
	g.errOnce.Do(func() {
		//gbc:take
		g.err = err
		g.count = size(g)
	})
}

// a function, not a method of g: not passed the group (M94 T24 passes
// it to methods on the receiver)
func size(g *Group) int {
	if g.err != nil { // ERROR translate "g.err is set once by g.errOnce.Do and read in size, which the function passed to Do calls"
		return 1
	}
	return 0
}

// the result: a borrow of g
func (g *Group) Wait() error { return g.err }

func (g *Group) Bound() error {
	e := g.err // ERROR translate "g.err is set once by g.errOnce.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement"
	return e
}

func (g *Group) Mixed(fallback bool) error {
	if fallback {
		return errors.New("fallback")
	}
	return g.err // ERROR translate "g.err is set once by g.errOnce.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement"
}

func (g *Group) Send(ch chan error) {
	ch <- g.err // ERROR translate "g.err is set once by g.errOnce.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement"
}

func show(err error) { fmt.Println(err) }

func (g *Group) Async() {
	go show(g.err) // ERROR translate "g.err is set once by g.errOnce.Do and read before it: it is its zero value until Do finishes, so it cannot be borrowed past this statement"
}

func main() {
	g := &Group{}
	g.report(errors.New("boom"))
	var held error // ERROR translate "held holds a result of g.Wait, a borrow of a field set once by Do in GBC (0072 decision 1e): declare it with := and assign it only such results"
	held = g.Wait()
	err := g.Wait()
	err = errors.New("other") // ERROR translate "err holds a result of g.Wait, a borrow of a field set once by Do in GBC (0072 decision 1e), and is also assigned another value"
	fmt.Println(held, err, g.Bound(), g.Mixed(true))
	g.Send(make(chan error, 1))
	g.Async()
}
