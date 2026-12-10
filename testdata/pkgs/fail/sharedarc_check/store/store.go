// Package store declares types marked //gbc:shared arc that fail its
// check (0076 decision 8, M80 T3): the directive is accepted outside
// the standard library only for a type that passes it.
package store

import "strings"

// Counter changes an unguarded field in a method.
//
//gbc:shared arc // ERROR translate "//gbc:shared arc: method Add changes field n (store/store.go:17); a //gbc:shared arc type's methods share their receiver, so a field they change is guarded by a mutex (//gbc:guards), or is an atomic or a channel changed through its methods"
type Counter struct {
	n int
}

func NewCounter() *Counter { return &Counter{} }

func (c *Counter) Add() { c.n++ }

func (c *Counter) N() int { return c.n }

// Log changes a field through a method call, a mut receiver.
//
//gbc:shared arc // ERROR translate "//gbc:shared arc: method Write changes the value through its receiver (GBC would give it a mut receiver, which an arc handle cannot lend); guard what it changes with a mutex (//gbc:guards), or use an atomic or a channel"
type Log struct {
	b strings.Builder
}

func NewLog() *Log { return &Log{} }

func (l *Log) Write(s string) { l.b.WriteString(s) }

func (l *Log) String() string { return l.b.String() }

// Open exports a field.
//
//gbc:shared arc // ERROR translate "//gbc:shared arc: field Name is exported; the fields of a //gbc:shared arc type stay unexported, so only its methods reach them"
type Open struct {
	Name string
}

func NewOpen() *Open { return &Open{Name: "x"} }

// Value has a value receiver.
//
//gbc:shared arc // ERROR translate "//gbc:shared arc: method Get has a value receiver; the methods of a //gbc:shared arc type take a pointer receiver they only share"
type Value struct {
	n int
}

func NewValue() *Value { return &Value{} }

func (v Value) Get() int { return v.n }
