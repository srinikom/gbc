//go:build gbc

package flag

import (
	"fmt"
	"os"
)

// flag.Usage and FlagSet.Usage (docs/design/0072-translator-corpus-
// gaps-4.md decision 7a): Go programs replace them with their own
// function. In GBC each is an owning closure behind its own lock, which
// is held for the call; a Go program assigns it a named function or a
// function literal that captures nothing (the human's 2026-12-06 rule
// for function values in globals), the translator writes
//
//	flag.Usage = usage       *flag.Usage.Lock() = usage
//	flag.Usage()             (*flag.Usage.Lock())()
//	fs.Usage == nil          (*fs.Usage.Lock()) == nil
//
// and the checker allows only these forms of flag.Usage outside the
// package. Parse calls flag.Usage after releasing the command line's
// lock, so Usage may call the package's functions; a Usage that calls
// flag.Usage again (or assigns it) would wait for its own lock: the
// checked lock panics.

// A FlagSet represents a set of defined flags. The zero value of a FlagSet
// has no name and has ContinueOnError error handling.
//
// Flag names must be unique within a FlagSet. An attempt to define a flag whose
// name is already in use will cause a panic.
type FlagSet struct {
	// Usage is the function called when an error occurs while parsing
	// flags; nil means the default usage message.
	Usage mutex[*func()]

	name          string
	parsed        bool
	formal        []flagDef // in definition order
	actual        []string  // names of the flags set, in order
	args          []string  // arguments after flags
	errorHandling ErrorHandling
	cmdline       bool // the command line's set: Parse calls flag.Usage
	usagePending  bool // a parse error of the command line asked for Usage
}

// Usage prints a usage message documenting all defined command-line
// flags; it is called when an error occurs while parsing flags.
var Usage = mutex(&func() {
	fmt.Fprintf(&*os.Stderr, "Usage of %s:\n", os.Args[0])
	PrintDefaults()
})

// usage calls the set's Usage function, or prints the default message.
func (f ref[FlagSet]) usage() {
	g := f.Usage.Lock()
	if *g == nil {
		f.defaultUsage()
	} else {
		(*g)()
	}
}

// callUsage calls Usage.
func callUsage() {
	g := Usage.Lock()
	(*g)()
}
