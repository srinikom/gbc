// gocompat
// Package-level constants in dependency order, and conversions to a
// defined type in a constant (docs/design/0063-translator-corpus-gaps-2.md
// decision 1): a constant may name one declared later (the checker
// checks it first), and `NoError = ErrorCode(iota)` with implicit
// repetition (pborman/getopt's shape, which crashed the checker).
package main

import "fmt"

const Area = Width * Height // both declared below

const (
	Width  = Height + 2
	Height = Base * 3
)

const Base = 4

type ErrorCode int

const (
	NoError       = ErrorCode(iota)
	UnknownOption // an invalid option was encountered
	MissingParameter
	Invalid
)

type State uint8

const (
	InProgress = State(iota + First)
	Dash
	DashDash
)

const First = 10

// Mode's underlying type is another defined type declared later.
type Mode Level

const (
	Quiet = Mode(Level(Loud) - 2)
	Loud  = Level(7)
)

type Level int

type Grid [Rows][Cols]byte // array lengths declared later

const (
	Rows = Cols / 2
	Cols = 4
)

const Greeting = Prefix + ", " + Name

const (
	Prefix = "hello"
	Name   = "gbc"
)

func main() {
	fmt.Println(Area, Width, Height, Base)
	fmt.Println(NoError, UnknownOption, MissingParameter, Invalid)
	fmt.Println(InProgress, Dash, DashDash)
	fmt.Println(Quiet, Loud)
	var g Grid
	fmt.Println(len(g), len(g[0]))
	fmt.Println(Greeting)
}
