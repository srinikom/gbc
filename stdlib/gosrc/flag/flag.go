// Package flag: GBC standard library (docs/design/0037-utility-packages.md,
// M41 T8), written in Go and lowered by go run ./stdlib/lower; adapted
// from Go's flag package (Copyright 2009 The Go Authors; BSD license).
//
// Command-line flag parsing with Go's syntax, error messages and usage
// text. A flag's value is a shared handle, Ptr[T] (ptr_gbc.go), where Go
// returns a *T: the translator lowers *p to p.Get(). The flag kinds are
// Go's built-in ones (string, int, int64, uint, uint64, bool, float64,
// time.Duration); Var, Func, BoolFunc, TextVar, Visit, Lookup, the Flag
// type and CommandLine are not provided. flag.Usage and FlagSet.Usage
// are functions behind their own lock (usage_gbc.go; docs/design/0072-
// translator-corpus-gaps-4.md decision 7a).
package flag

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrHelp is the error returned if the -help or -h flag is invoked
// but no such flag is defined.
var ErrHelp = errors.New("flag: help requested")

// errParse is returned by Set if a flag's value fails to parse, such as with an invalid integer for Int.
// It then gets wrapped through failf to provide more information.
var errParse = errors.New("parse error")

// errRange is returned by Set if a flag's value is out of range.
// It then gets wrapped through failf to provide more information.
var errRange = errors.New("value out of range")

func numError(err error) error {
	var ne *strconv.NumError
	if errors.As(err, &ne) {
		if ne.Err == strconv.ErrSyntax {
			return errParse
		}
		if ne.Err == strconv.ErrRange {
			return errRange
		}
	}
	return err
}

// kinds of flag values
const (
	kString = iota
	kInt
	kInt64
	kUint
	kUint64
	kBool
	kFloat64
	kDuration
)

// flagDef is a defined flag: its name, usage, default text and the
// handle of its value (the one of its kind).
type flagDef struct {
	name     string
	usage    string
	defValue string
	kind     int
	s        []Ptr[string]
	i        []Ptr[int]
	i64      []Ptr[int64]
	u        []Ptr[uint]
	u64      []Ptr[uint64]
	b        []Ptr[bool]
	f        []Ptr[float64]
	d        []Ptr[time.Duration]
}

// set parses s and sets the flag's value.
func (fl *flagDef) set(s string) error {
	// as Go's Value types do, the parsed value is stored even when
	// parsing fails (0, or the range limit)
	switch fl.kind {
	case kString:
		fl.s[0].Set(s)
	case kInt:
		v, err := strconv.ParseInt(s, 0, strconv.IntSize)
		fl.i[0].Set(int(v))
		if err != nil {
			return numError(err)
		}
	case kInt64:
		v, err := strconv.ParseInt(s, 0, 64)
		fl.i64[0].Set(v)
		if err != nil {
			return numError(err)
		}
	case kUint:
		v, err := strconv.ParseUint(s, 0, strconv.IntSize)
		fl.u[0].Set(uint(v))
		if err != nil {
			return numError(err)
		}
	case kUint64:
		v, err := strconv.ParseUint(s, 0, 64)
		fl.u64[0].Set(v)
		if err != nil {
			return numError(err)
		}
	case kBool:
		v, err := strconv.ParseBool(s)
		fl.b[0].Set(v)
		if err != nil {
			return errParse
		}
	case kFloat64:
		v, err := strconv.ParseFloat(s, 64)
		fl.f[0].Set(v)
		if err != nil {
			return numError(err)
		}
	case kDuration:
		v, err := time.ParseDuration(s)
		fl.d[0].Set(v)
		if err != nil {
			return errParse
		}
	}
	return nil
}

// isZero reports whether the default text is the zero value's.
func (fl *flagDef) isZero() bool {
	switch fl.kind {
	case kString:
		return fl.defValue == ""
	case kBool:
		return fl.defValue == "false"
	case kDuration:
		return fl.defValue == "0s"
	}
	return fl.defValue == "0"
}

// ErrorHandling defines how FlagSet.Parse behaves if the parse fails.
type ErrorHandling int

// These constants cause FlagSet.Parse to behave as described if the parse fails.
const (
	ContinueOnError ErrorHandling = iota // Return a descriptive error.
	ExitOnError                          // Call os.Exit(2) or for -h/-help Exit(0).
	PanicOnError                         // Call panic with a descriptive error.
)

// FlagSet is declared in usage_gbc.go (usage.go for Go).

// NewFlagSet returns a new, empty flag set with the specified name and
// error handling property.
func NewFlagSet(name string, errorHandling ErrorHandling) *FlagSet {
	return &FlagSet{name: name, errorHandling: errorHandling}
}

// Init sets the name and error handling property for a flag set.
func (f *FlagSet) Init(name string, errorHandling ErrorHandling) {
	f.name = name
	f.errorHandling = errorHandling
}

// Name returns the name of the flag set.
func (f *FlagSet) Name() string { return f.name }

// ErrorHandling returns the error handling behavior of the flag set.
func (f *FlagSet) ErrorHandling() ErrorHandling { return f.errorHandling }

// lookup returns the index of the flag named name, or -1.
func (f *FlagSet) lookup(name string) int {
	for i := range f.formal {
		if f.formal[i].name == name {
			return i
		}
	}
	return -1
}

// define adds a flag.
func (f *FlagSet) define(fl flagDef) {
	if strings.HasPrefix(fl.name, "-") {
		panic(fmt.Sprintf("flag %q begins with -", fl.name))
	} else if strings.Contains(fl.name, "=") {
		panic(fmt.Sprintf("flag %q contains =", fl.name))
	}
	if f.lookup(fl.name) >= 0 {
		var msg string
		if f.name == "" {
			msg = fmt.Sprintf("flag redefined: %s", fl.name)
		} else {
			msg = fmt.Sprintf("%s flag redefined: %s", f.name, fl.name)
		}
		panic(msg)
	}
	f.formal = append(f.formal, fl)
}

// markActual records that the flag named name was set.
func (f *FlagSet) markActual(name string) {
	for _, n := range f.actual {
		if n == name {
			return
		}
	}
	f.actual = append(f.actual, name)
}

// Set sets the value of the named flag.
func (f *FlagSet) Set(name, value string) error {
	i := f.lookup(name)
	if i < 0 {
		return fmt.Errorf("no such flag -%v", name)
	}
	if err := f.formal[i].set(value); err != nil {
		return err
	}
	f.markActual(name)
	return nil
}

// StringVar defines a string flag with specified name, default value, and usage string.
// The argument p is the handle of a string variable in which to store the value of the flag.
//
//gbc:param p=own
func (f *FlagSet) StringVar(p Ptr[string], name string, value string, usage string) {
	p.Set(value)
	f.define(flagDef{name: name, usage: usage, defValue: value, kind: kString, s: []Ptr[string]{p}})
}

// String defines a string flag with specified name, default value, and usage string.
// The return value is the handle of a string variable that stores the value of the flag.
func (f *FlagSet) String(name string, value string, usage string) Ptr[string] {
	p := NewPtr(value)
	f.StringVar(p.Share(), name, value, usage)
	return p
}

// IntVar defines an int flag with specified name, default value, and usage string.
//
//gbc:param p=own
func (f *FlagSet) IntVar(p Ptr[int], name string, value int, usage string) {
	p.Set(value)
	f.define(flagDef{name: name, usage: usage, defValue: strconv.Itoa(value), kind: kInt, i: []Ptr[int]{p}})
}

// Int defines an int flag with specified name, default value, and usage string.
func (f *FlagSet) Int(name string, value int, usage string) Ptr[int] {
	p := NewPtr(value)
	f.IntVar(p.Share(), name, value, usage)
	return p
}

// Int64Var defines an int64 flag with specified name, default value, and usage string.
//
//gbc:param p=own
func (f *FlagSet) Int64Var(p Ptr[int64], name string, value int64, usage string) {
	p.Set(value)
	f.define(flagDef{name: name, usage: usage, defValue: strconv.FormatInt(value, 10), kind: kInt64, i64: []Ptr[int64]{p}})
}

// Int64 defines an int64 flag with specified name, default value, and usage string.
func (f *FlagSet) Int64(name string, value int64, usage string) Ptr[int64] {
	p := NewPtr(value)
	f.Int64Var(p.Share(), name, value, usage)
	return p
}

// UintVar defines a uint flag with specified name, default value, and usage string.
//
//gbc:param p=own
func (f *FlagSet) UintVar(p Ptr[uint], name string, value uint, usage string) {
	p.Set(value)
	f.define(flagDef{name: name, usage: usage, defValue: strconv.FormatUint(uint64(value), 10), kind: kUint, u: []Ptr[uint]{p}})
}

// Uint defines a uint flag with specified name, default value, and usage string.
func (f *FlagSet) Uint(name string, value uint, usage string) Ptr[uint] {
	p := NewPtr(value)
	f.UintVar(p.Share(), name, value, usage)
	return p
}

// Uint64Var defines a uint64 flag with specified name, default value, and usage string.
//
//gbc:param p=own
func (f *FlagSet) Uint64Var(p Ptr[uint64], name string, value uint64, usage string) {
	p.Set(value)
	f.define(flagDef{name: name, usage: usage, defValue: strconv.FormatUint(value, 10), kind: kUint64, u64: []Ptr[uint64]{p}})
}

// Uint64 defines a uint64 flag with specified name, default value, and usage string.
func (f *FlagSet) Uint64(name string, value uint64, usage string) Ptr[uint64] {
	p := NewPtr(value)
	f.Uint64Var(p.Share(), name, value, usage)
	return p
}

// BoolVar defines a bool flag with specified name, default value, and usage string.
//
//gbc:param p=own
func (f *FlagSet) BoolVar(p Ptr[bool], name string, value bool, usage string) {
	p.Set(value)
	f.define(flagDef{name: name, usage: usage, defValue: strconv.FormatBool(value), kind: kBool, b: []Ptr[bool]{p}})
}

// Bool defines a bool flag with specified name, default value, and usage string.
func (f *FlagSet) Bool(name string, value bool, usage string) Ptr[bool] {
	p := NewPtr(value)
	f.BoolVar(p.Share(), name, value, usage)
	return p
}

// Float64Var defines a float64 flag with specified name, default value, and usage string.
//
//gbc:param p=own
func (f *FlagSet) Float64Var(p Ptr[float64], name string, value float64, usage string) {
	p.Set(value)
	f.define(flagDef{name: name, usage: usage, defValue: strconv.FormatFloat(value, 'g', -1, 64), kind: kFloat64, f: []Ptr[float64]{p}})
}

// Float64 defines a float64 flag with specified name, default value, and usage string.
func (f *FlagSet) Float64(name string, value float64, usage string) Ptr[float64] {
	p := NewPtr(value)
	f.Float64Var(p.Share(), name, value, usage)
	return p
}

// DurationVar defines a time.Duration flag with specified name, default value, and usage string.
//
//gbc:param p=own
func (f *FlagSet) DurationVar(p Ptr[time.Duration], name string, value time.Duration, usage string) {
	p.Set(value)
	f.define(flagDef{name: name, usage: usage, defValue: value.String(), kind: kDuration, d: []Ptr[time.Duration]{p}})
}

// Duration defines a time.Duration flag with specified name, default value, and usage string.
func (f *FlagSet) Duration(name string, value time.Duration, usage string) Ptr[time.Duration] {
	p := NewPtr(value)
	f.DurationVar(p.Share(), name, value, usage)
	return p
}

// unquoteUsage extracts a back-quoted name from the usage
// string for a flag and returns it and the un-quoted usage.
// Given "a `name` to show" it returns ("name", "a name to show").
// If there are no back quotes, the name is an educated guess of the
// type of the flag's value, or the empty string if the flag is boolean.
func unquoteUsage(fl *flagDef) (name string, usage string) {
	usage = fl.usage
	for i := 0; i < len(usage); i++ {
		if usage[i] == '`' {
			for j := i + 1; j < len(usage); j++ {
				if usage[j] == '`' {
					name = usage[i+1 : j]
					usage = usage[:i] + name + usage[j+1:]
					return name, usage
				}
			}
			break // Only one back quote; use type name.
		}
	}
	switch fl.kind {
	case kBool:
		name = ""
	case kDuration:
		name = "duration"
	case kFloat64:
		name = "float"
	case kInt, kInt64:
		name = "int"
	case kString:
		name = "string"
	case kUint, kUint64:
		name = "uint"
	}
	return
}

// PrintDefaults prints, to standard error, the default values of all
// defined flags in the set, sorted by name. See the documentation for
// the global function PrintDefaults for more information.
func (f *FlagSet) PrintDefaults() {
	idx := make([]int, len(f.formal))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return f.formal[idx[a]].name < f.formal[idx[b]].name })
	for _, i := range idx {
		fl := &f.formal[i]
		var b strings.Builder
		b.WriteString("  -")
		b.WriteString(fl.name)
		name, usage := unquoteUsage(fl)
		if len(name) > 0 {
			b.WriteString(" ")
			b.WriteString(name)
		}
		// Boolean flags of one ASCII letter are so common we
		// treat them specially, putting their usage on the same line.
		if b.Len() <= 4 { // space, space, '-', 'x'.
			b.WriteString("\t")
		} else {
			// Four spaces before the tab triggers good alignment
			// for both 4- and 8-space tab stops.
			b.WriteString("\n    \t")
		}
		b.WriteString(strings.ReplaceAll(usage, "\n", "\n    \t"))
		if !fl.isZero() {
			if fl.kind == kString {
				b.WriteString(fmt.Sprintf(" (default %q)", fl.defValue))
			} else {
				b.WriteString(fmt.Sprintf(" (default %v)", fl.defValue))
			}
		}
		fmt.Fprint(os.Stderr, b.String(), "\n")
	}
}

// defaultUsage is the default function to print a usage message.
func (f *FlagSet) defaultUsage() {
	if f.name == "" {
		fmt.Fprintf(os.Stderr, "Usage:\n")
	} else {
		fmt.Fprintf(os.Stderr, "Usage of %s:\n", f.name)
	}
	f.PrintDefaults()
}

// NFlag returns the number of flags that have been set.
func (f *FlagSet) NFlag() int { return len(f.actual) }

// Arg returns the i'th argument. Arg(0) is the first remaining argument
// after flags have been processed. Arg returns an empty string if the
// requested element does not exist.
func (f *FlagSet) Arg(i int) string {
	if i < 0 || i >= len(f.args) {
		return ""
	}
	return f.args[i]
}

// NArg is the number of arguments remaining after flags have been processed.
func (f *FlagSet) NArg() int { return len(f.args) }

// Args returns the non-flag arguments.
func (f *FlagSet) Args() []string {
	out := make([]string, 0, len(f.args))
	for _, a := range f.args {
		out = append(out, a)
	}
	return out
}

// failf prints to standard error a formatted error and usage message and
// returns the error.
func (f *FlagSet) failf(msg string) error {
	fmt.Fprintln(os.Stderr, msg)
	f.usageOrPending()
	return errors.New(msg)
}

// usageOrPending calls the set's usage function, or, for the command
// line, records that Parse calls flag.Usage once it has released the
// command line's lock (Usage may call the package's functions).
func (f *FlagSet) usageOrPending() {
	if f.cmdline {
		f.usagePending = true
		return
	}
	f.usage()
}

// parseOne parses one flag. It reports whether a flag was seen.
func (f *FlagSet) parseOne() (bool, error) {
	if len(f.args) == 0 {
		return false, nil
	}
	s := f.args[0]
	if len(s) < 2 || s[0] != '-' {
		return false, nil
	}
	numMinuses := 1
	if s[1] == '-' {
		numMinuses++
		if len(s) == 2 { // "--" terminates the flags
			f.args = f.args[1:]
			return false, nil
		}
	}
	name := s[numMinuses:]
	if len(name) == 0 || name[0] == '-' || name[0] == '=' {
		return false, f.failf(fmt.Sprintf("bad flag syntax: %s", s))
	}

	// it's a flag. does it have an argument?
	f.args = f.args[1:]
	hasValue := false
	value := ""
	for i := 1; i < len(name); i++ { // equals cannot be first
		if name[i] == '=' {
			value = name[i+1:]
			hasValue = true
			name = name[0:i]
			break
		}
	}

	k := f.lookup(name)
	if k < 0 {
		if name == "help" || name == "h" { // special case for nice help message.
			f.usageOrPending()
			return false, ErrHelp
		}
		return false, f.failf(fmt.Sprintf("flag provided but not defined: -%s", name))
	}

	if f.formal[k].kind == kBool { // special case: doesn't need an arg
		if hasValue {
			if err := f.formal[k].set(value); err != nil {
				return false, f.failf(fmt.Sprintf("invalid boolean value %q for -%s: %v", value, name, err))
			}
		} else {
			if err := f.formal[k].set("true"); err != nil {
				return false, f.failf(fmt.Sprintf("invalid boolean flag %s: %v", name, err))
			}
		}
	} else {
		// It must have a value, which might be the next argument.
		if !hasValue && len(f.args) > 0 {
			// value is the next arg
			hasValue = true
			value = f.args[0]
			f.args = f.args[1:]
		}
		if !hasValue {
			return false, f.failf(fmt.Sprintf("flag needs an argument: -%s", name))
		}
		if err := f.formal[k].set(value); err != nil {
			return false, f.failf(fmt.Sprintf("invalid value %q for flag -%s: %v", value, name, err))
		}
	}
	f.markActual(name)
	return true, nil
}

// Parse parses flag definitions from the argument list, which should not
// include the command name. Must be called after all flags in the FlagSet
// are defined and before flags are accessed by the program.
// The return value will be ErrHelp if -help or -h were set but not defined.
func (f *FlagSet) Parse(arguments []string) error {
	err := f.parse(arguments)
	if err == nil {
		return nil
	}
	return f.handle(err)
}

// parse parses the arguments and returns the first error, without
// acting on the set's error handling.
func (f *FlagSet) parse(arguments []string) error {
	f.parsed = true
	f.args = nil
	for _, a := range arguments {
		f.args = append(f.args, a)
	}
	for {
		seen, err := f.parseOne()
		if seen {
			continue
		}
		return err
	}
}

// handle acts on a parse error as the set's error handling says.
func (f *FlagSet) handle(err error) error {
	switch f.errorHandling {
	case ExitOnError:
		if err == ErrHelp {
			os.Exit(0)
		}
		os.Exit(2)
	case PanicOnError:
		panic(err)
	}
	return err
}

// Parsed reports whether f.Parse has been called.
func (f *FlagSet) Parsed() bool { return f.parsed }

// The command-line flag set: a FlagSet behind a mutex (a package-level
// variable is shared by every goroutine).
type lockedSet struct {
	mu sync.Mutex //gbc:guards s
	s  FlagSet
}

var commandLine = newCommandLine()

func newCommandLine() lockedSet {
	//gbc:clone
	name := os.Args[0]
	return lockedSet{s: FlagSet{name: name, errorHandling: ExitOnError, cmdline: true}}
}

// String defines a string flag with specified name, default value, and usage string.
// The return value is the handle of a string variable that stores the value of the flag.
func String(name string, value string, usage string) Ptr[string] {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.String(name, value, usage)
}

// StringVar defines a string flag with specified name, default value, and usage string.
//
//gbc:param p=own
func StringVar(p Ptr[string], name string, value string, usage string) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.StringVar(p, name, value, usage)
}

// Int defines an int flag with specified name, default value, and usage string.
func Int(name string, value int, usage string) Ptr[int] {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Int(name, value, usage)
}

// IntVar defines an int flag with specified name, default value, and usage string.
//
//gbc:param p=own
func IntVar(p Ptr[int], name string, value int, usage string) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.IntVar(p, name, value, usage)
}

// Int64 defines an int64 flag with specified name, default value, and usage string.
func Int64(name string, value int64, usage string) Ptr[int64] {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Int64(name, value, usage)
}

// Int64Var defines an int64 flag with specified name, default value, and usage string.
//
//gbc:param p=own
func Int64Var(p Ptr[int64], name string, value int64, usage string) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.Int64Var(p, name, value, usage)
}

// Uint defines a uint flag with specified name, default value, and usage string.
func Uint(name string, value uint, usage string) Ptr[uint] {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Uint(name, value, usage)
}

// UintVar defines a uint flag with specified name, default value, and usage string.
//
//gbc:param p=own
func UintVar(p Ptr[uint], name string, value uint, usage string) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.UintVar(p, name, value, usage)
}

// Uint64 defines a uint64 flag with specified name, default value, and usage string.
func Uint64(name string, value uint64, usage string) Ptr[uint64] {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Uint64(name, value, usage)
}

// Uint64Var defines a uint64 flag with specified name, default value, and usage string.
//
//gbc:param p=own
func Uint64Var(p Ptr[uint64], name string, value uint64, usage string) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.Uint64Var(p, name, value, usage)
}

// Bool defines a bool flag with specified name, default value, and usage string.
func Bool(name string, value bool, usage string) Ptr[bool] {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Bool(name, value, usage)
}

// BoolVar defines a bool flag with specified name, default value, and usage string.
//
//gbc:param p=own
func BoolVar(p Ptr[bool], name string, value bool, usage string) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.BoolVar(p, name, value, usage)
}

// Float64 defines a float64 flag with specified name, default value, and usage string.
func Float64(name string, value float64, usage string) Ptr[float64] {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Float64(name, value, usage)
}

// Float64Var defines a float64 flag with specified name, default value, and usage string.
//
//gbc:param p=own
func Float64Var(p Ptr[float64], name string, value float64, usage string) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.Float64Var(p, name, value, usage)
}

// Duration defines a time.Duration flag with specified name, default value, and usage string.
func Duration(name string, value time.Duration, usage string) Ptr[time.Duration] {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Duration(name, value, usage)
}

// DurationVar defines a time.Duration flag with specified name, default value, and usage string.
//
//gbc:param p=own
func DurationVar(p Ptr[time.Duration], name string, value time.Duration, usage string) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.DurationVar(p, name, value, usage)
}

// Parse parses the command-line flags from os.Args[1:]. Must be called
// after all flags are defined and before flags are accessed by the program.
// On an error it prints the error, calls Usage (after releasing the
// command line's lock, so Usage may call this package's functions) and
// exits with status 2 (0 for -h or -help).
func Parse() {
	err, usage := parseCommandLine()
	if usage {
		callUsage()
	}
	if err != nil {
		if err == ErrHelp {
			os.Exit(0)
		}
		os.Exit(2)
	}
}

// parseCommandLine parses os.Args[1:] under the command line's lock and
// reports whether Usage is to be called.
func parseCommandLine() (error, bool) {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	err := commandLine.s.parse(os.Args[1:])
	usage := commandLine.s.usagePending
	commandLine.s.usagePending = false
	return err, usage
}

// Parsed reports whether the command-line flags have been parsed.
func Parsed() bool {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.parsed
}

// Set sets the value of the named command-line flag.
func Set(name, value string) error {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Set(name, value)
}

// PrintDefaults prints, to standard error, a usage message showing the
// default settings of all defined command-line flags.
func PrintDefaults() {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	commandLine.s.PrintDefaults()
}

// NFlag returns the number of command-line flags that have been set.
func NFlag() int {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return len(commandLine.s.actual)
}

// Arg returns the i'th command-line argument. Arg(0) is the first remaining argument
// after flags have been processed.
func Arg(i int) string {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Arg(i)
}

// NArg is the number of arguments remaining after flags have been processed.
func NArg() int {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return len(commandLine.s.args)
}

// Args returns the non-flag command-line arguments.
func Args() []string {
	commandLine.mu.Lock()
	defer commandLine.mu.Unlock()
	return commandLine.s.Args()
}
