package main

// Package-level errors that are not sentinels (0043 decision 8): an
// initializer that is a call returning error keeps 0013's rule
// (sentinel_cycle.go: a re-export cycle).

import (
	"errors"
	"fmt"
)

func newErr(s string) error { return errors.New(s) }

var ErrCall = newErr("call") // ERROR send "package-level variable ErrCall of interface type error must be initialized from a concrete value"

var ErrA = errors.New("a")

var ErrB = ErrA // a re-export: accepted

func main() {
	fmt.Println(ErrCall, ErrA, ErrB)
}
