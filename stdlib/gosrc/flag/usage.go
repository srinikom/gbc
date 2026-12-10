//go:build !gbc

package flag

import (
	"fmt"
	"os"
)

// Go stand-in for usage_gbc.go, which GBC compiles instead: it only lets
// go vet check the package (and gives the translator the signatures).
// Its function values stand for GBC's functions behind a lock.

// A FlagSet represents a set of defined flags. The zero value of a FlagSet
// has no name and has ContinueOnError error handling.
//
// Flag names must be unique within a FlagSet. An attempt to define a flag whose
// name is already in use will cause a panic.
type FlagSet struct {
	// Usage is the function called when an error occurs while parsing
	// flags. The field is a function (not a method) that may be changed
	// to point to a custom error handler; nil means the default usage
	// message.
	Usage func()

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
var Usage = func() {
	fmt.Fprintf(os.Stderr, "Usage of %s:\n", os.Args[0])
	PrintDefaults()
}

// usage calls the set's Usage function, or prints the default message.
//
//gbc:recv ref
func (f *FlagSet) usage() {
	if f.Usage == nil {
		f.defaultUsage()
	} else {
		f.Usage()
	}
}

// callUsage calls Usage.
func callUsage() { Usage() }
