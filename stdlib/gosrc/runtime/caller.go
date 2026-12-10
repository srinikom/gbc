package runtime

import "sync"

// Call sites (docs/design/0072-translator-corpus-gaps-4.md decision 11,
// M94 T17). GBC records no call frames: the translator rewrites
// runtime.Caller(0) to CallerSite with the site's function name (Go's
// path/pkg.Func form), file and line, which registers the site in a
// table; the pc it returns is the site's index plus one, and FuncForPC
// reads the table. Caller(skip) for skip > 0 reports no caller, which
// Go allows (ok == false); Callers and stack traces are not provided.

// callSite is one registered Caller(0) site.
type callSite struct {
	name string
	file string
	line int
}

// lockedSites is the table behind its mutex.
type lockedSites struct {
	mu sync.Mutex //gbc:guards s
	s  []callSite
}

var sites lockedSites

// Caller reports no caller: GBC records no call frames. A Caller(0)
// the translator sees is CallerSite instead.
func Caller(skip int) (pc uintptr, file string, line int, ok bool) {
	return 0, "", 0, false
}

// CallerSite is GBC's runtime.Caller(0) (not in Go): the translator
// passes the call site's function name, file and line (string
// constants, so the parameters are owned).
//
//gbc:param name=own file=own
func CallerSite(name string, file string, line int) (uintptr, string, int, bool) {
	sites.mu.Lock()
	defer sites.mu.Unlock()
	for i := range sites.s {
		c := &sites.s[i]
		if c.line == line && c.name == name && c.file == file {
			return uintptr(i + 1), file, line, true
		}
	}
	sites.s = append(sites.s, callSite{name: name, file: file, line: line})
	return uintptr(len(sites.s)), file, line, true
}

// Func is a function a pc returned by Caller(0) is in.
type Func struct {
	name  string
	file  string
	line  int
	entry uintptr
}

// FuncForPC returns the function of a pc returned by Caller(0), or nil.
func FuncForPC(pc uintptr) *Func {
	sites.mu.Lock()
	defer sites.mu.Unlock()
	if pc == 0 || pc > uintptr(len(sites.s)) {
		return nil
	}
	c := &sites.s[pc-1]
	return &Func{name: c.name, file: c.file, line: c.line, entry: pc}
}

// Name returns the function's name (Go's path/pkg.Func form); "" for a
// nil *Func.
func (f *Func) Name() string {
	if f == nil {
		return ""
	}
	return f.name
}

// FileLine returns the file and line of the Caller(0) site (GBC knows
// no other pc of the function).
func (f *Func) FileLine(pc uintptr) (file string, line int) {
	return f.file, f.line
}

// Entry returns the pc of the Caller(0) site (GBC: not the function's
// entry address).
func (f *Func) Entry() uintptr {
	return f.entry
}
