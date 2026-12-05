// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package godebug makes the settings in the $GODEBUG environment variable
// available to other packages. These settings are often used for compatibility
// tweaks, when we need to change a default behavior but want to let users
// opt back in to the original. For example GODEBUG=http2server=0 disables
// HTTP/2 support in the net/http server.
//
// In typical usage, code should declare a Setting as a global
// and then call Value each time the current setting value is needed:
//
//	var http2server = godebug.New("http2server")
//
//	func ServeConn(c net.Conn) {
//		if http2server.Value() == "0" {
//			disallow HTTP/2
//			...
//		}
//		...
//	}
//
// GBC (M67, docs/design/0014-stdlib.md amendment of 2026-12-05): a
// reimplementation of Go's API, not Go's source. $GODEBUG is read once,
// when the program starts; a setting it does not name has the empty
// value, Go's value for a main module at the current Go version with
// no //go:debug lines (GBC applies no go.mod-dependent defaults).
// Changing $GODEBUG with os.Setenv later has no effect (Go re-reads
// it), a bisect pattern after # is ignored (the text before it is the
// value), and IncNonDefault counts nothing (GBC has no runtime/metrics);
// like Go's, Value panics for a name godebugs.All does not list, and
// IncNonDefault for an unlisted or opaque one.
package godebug

import "gbc/stdlib/gosrc/internal/godebugs"

// A Setting is a single setting in the $GODEBUG environment variable.
type Setting struct {
	name string
}

// New returns a new Setting for the $GODEBUG setting with the given name.
//
// GODEBUGs meant for use by end users must be listed in ../godebugs/table.go,
// which is used for generating and checking various documentation.
// If the name is not listed in that table, New will succeed but calling Value
// on the returned Setting will panic.
// To disable that panic for access to an undocumented setting,
// prefix the name with a #, as in godebug.New("#gofsystrace").
// The # is a signal to New but not part of the key used in $GODEBUG.
func New(name string) *Setting {
	return &Setting{name: name}
}

// Name returns the name of the setting.
func (s *Setting) Name() string {
	if s.name != "" && s.name[0] == '#' {
		return s.name[1:]
	}
	return s.name
}

// Undocumented reports whether this is an undocumented setting.
func (s *Setting) Undocumented() bool {
	return s.name != "" && s.name[0] == '#'
}

// String returns a printable form for the setting: name=value.
func (s *Setting) String() string {
	return s.Name() + "=" + s.Value()
}

// IncNonDefault increments the non-default behavior counter
// associated with the given setting. In GBC it counts nothing; it
// panics, as Go's does, for a setting godebugs.All does not list or
// marks opaque.
func (s *Setting) IncNonDefault() {
	listed, opaque := info(s.Name())
	if !listed || opaque {
		panic("godebug: unexpected IncNonDefault of " + s.name)
	}
}

// Value returns the value for the GODEBUG setting s: $GODEBUG's as the
// program started (GBC does not follow later changes to $GODEBUG).
func (s *Setting) Value() string {
	name := s.Name()
	if listed, _ := info(name); !listed && !s.Undocumented() {
		panic("godebug: Value of name not listed in godebugs.All: " + s.name)
	}
	return lookup(env, name)
}

// info reports whether godebugs.All lists the setting, and whether it
// is opaque (Go's godebugs.Lookup, which returns a pointer into All).
func info(name string) (listed, opaque bool) {
	lo, hi := 0, len(godebugs.All)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		mid := godebugs.All[m].Name
		if name == mid {
			return true, godebugs.All[m].Opaque
		}
		if name < mid {
			hi = m
		} else {
			lo = m + 1
		}
	}
	return false, false
}

// env is $GODEBUG, read once at start-up.
var env = getenv("GODEBUG")

// lookup returns the value $GODEBUG (s) gives setting name: the last
// name=value entry for it, up to a # (a bisect pattern), or "" without
// one. Entries are separated by commas; one without = is ignored. This
// is Go's parse, scanning backward so that later settings win.
func lookup(s, name string) string {
	end := len(s)
	eq := -1
	for i := end - 1; i >= -1; i-- {
		if i == -1 || s[i] == ',' {
			if eq >= 0 && s[i+1:eq] == name {
				arg := s[eq+1 : end]
				for j := 0; j < len(arg); j++ {
					if arg[j] == '#' {
						return arg[:j]
					}
				}
				return arg
			}
			eq = -1
			end = i
		} else if s[i] == '=' {
			eq = i
		}
	}
	return ""
}
