//go:build gbc

package main

// Borrowed interfaces and goroutines, GBC-only forms
// (docs/design/0051-borrowed-interface-send.md). Any value may be lent
// as ref[I] / mut[I]; the borrow is neither Send nor Sync, so every path
// to another goroutine rejects it, also for a borrow made from a
// thread-safe value. Go-input paths: testdata/fail/iface_borrow_send*.go;
// closures and method values: iface_borrow_send_walk.go.

import (
	"fmt"
	"sync"
)

type cellGetter struct{ c cell[int] }

func (x ref[cellGetter]) Get() int {
	m := x.c.BorrowMut()
	*m++
	return *m
}

type num struct{ n int }

func (x ref[num]) Get() int { return x.n }

type getter interface{ Get() int }

type holder[a lifetime] struct{ g ref[getter, a] }

// the 2026-11-22 race: a cell lent as ref[I], used by a goroutine and
// its spawner (now lent freely, rejected where it crosses)
func cellRef() {
	v := cellGetter{cell(0)}
	var r ref[getter] = &v
	var wg sync.WaitGroup
	wg.Go(func() { _ = r.Get() }) // ERROR send "wg.Go: the goroutine cannot use r (type ref[getter]): it holds a borrowed interface (ref[getter]), which may refer to a value that is not safe to share between goroutines"
	_ = r.Get()
	wg.Wait()
}

// the mut[I] -> ref[I] hole found in M44 planning: a cell holder (Send,
// not Sync) lent as mut[I], converted to ref[I] without a check
func mutToRef() {
	v := cellGetter{cell(0)}
	var m mut[getter] = mut(v)
	var r ref[getter] = m
	var wg sync.WaitGroup
	wg.Go(func() { _ = r.Get() }) // ERROR send "wg.Go: the goroutine cannot use r (type ref[getter]): it holds a borrowed interface"
	_ = r.Get()
	wg.Wait()
}

// mut[I] moved into the goroutine
func mutCaptured() {
	v := cellGetter{cell(0)}
	var m mut[getter] = mut(v)
	var wg sync.WaitGroup
	wg.Go(func() { _ = m.Get() }) // ERROR send "wg.Go: the goroutine cannot use m (type mut[getter]): it holds a borrowed interface (mut[getter])"
	wg.Wait()
}

// a borrow made from a thread-safe value is rejected too (0051 decision 1)
func syncValue() {
	v := num{1}
	var r ref[getter] = &v
	var wg sync.WaitGroup
	wg.Go(func() { _ = r.Get() }) // ERROR send "wg.Go: the goroutine cannot use r (type ref[getter])"
	wg.Wait()
}

// a borrow of an owned interface value: capture the value itself instead
func ownedIface(e getter) {
	r := &e
	var wg sync.WaitGroup
	wg.Go(func() { _ = r.Get() }) // ERROR send "wg.Go: the goroutine cannot use r (type ref[getter])"
	wg.Go(func() { _ = e.Get() })  // ok: the owned interface is Send and Sync
	wg.Wait()
}

func param(r ref[getter]) {
	var wg sync.WaitGroup
	wg.Go(func() { _ = r.Get() }) // ERROR send "wg.Go: the goroutine cannot use r (type ref[getter])"
	wg.Wait()
}

// a borrowing struct holding a borrowed interface
func inStruct() {
	v := cellGetter{cell(0)}
	h := holder{&v}
	var wg sync.WaitGroup
	wg.Go(func() { _ = h.g.Get() }) // ERROR send "wg.Go: the goroutine cannot use h (type holder): it holds a borrowed interface (ref[getter, a])"
	wg.Wait()
}

func (h ref[holder]) Get() int { return h.g.Get() }

// an owned interface made from a value holding the borrow (owned
// interfaces may be sent and shared)
func boxed() {
	v := cellGetter{cell(0)}
	h := holder{&v}
	var o getter = h // ERROR send "as getter value in variable declaration"
	_ = o
}

// generic code: each instance is checked with its type arguments
func spawnRef[T any](x ref[T]) {
	var wg sync.WaitGroup
	wg.Go(func() { _ = x }) // ERROR send "wg.Go: the goroutine cannot use x (type ref[getter]): it holds a borrowed interface"
	wg.Wait()
}

func generic() {
	v := num{1}
	var r ref[getter] = &v
	spawnRef[getter](r)
}

func use(r ref[getter]) { fmt.Println(r.Get()) }

// go statements and channels: a borrow cannot leave the function
func goAndChannels() {
	v := cellGetter{cell(0)}
	var r ref[getter] = &v
	go use(r) // ERROR lifetime "go statement: argument r (type ref[getter]) holds a borrow"
	go func() { fmt.Println(r.Get()) }() // ERROR lifetime "owning closure cannot capture r (type ref[getter])"
	ch := make(chan ref[getter]) // ERROR unsupported "cannot be stored in a channel"
	_ = ch
}

// a mutex cannot hold a borrow at all
func inMutex() {
	v := cellGetter{cell(0)}
	var r ref[getter] = &v
	m := mutex(r) // ERROR unsupported "cannot be stored in a mutex"
	_ = m
}

func main() {}
