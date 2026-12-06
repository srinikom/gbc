// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package user allows user account lookups by name or id.
//
// GBC (M84 T5, docs/design/0068-os-runtime-extras.md decision 2): Go
// 1.26.2's pure-Go implementation (the osusergo files user.go,
// lookup.go, lookup_unix.go, listgroups_unix.go, lookup_stubs.go),
// which parses /etc/passwd and /etc/group; Go's cgo implementation
// (libc's getpwnam_r and NSS: LDAP, systemd-homed users) is not
// provided, so such users are unknown, as in a Go binary built with
// CGO_ENABLED=0. Edits: the files are read whole with os.ReadFile and
// split into lines, instead of through a bufio.Reader (a line longer
// than the reader's 4 KiB buffer is not cut short when it already has
// enough colons, as Go's readColonFile does); the line matchers are
// functions returning the match instead of closures returning any;
// Current's cache is a mutex-guarded copy of the user's fields (or the
// error's text), not a sync.Once and a *User; fields taken from a
// split line or the cache are copied (dup).
package user

import (
	"strconv"
	"sync"
)

// User represents a user account.
type User struct {
	// Uid is the user ID.
	// On POSIX systems, this is a decimal number representing the uid.
	Uid string
	// Gid is the primary group ID.
	// On POSIX systems, this is a decimal number representing the gid.
	Gid string
	// Username is the login name.
	Username string
	// Name is the user's real or display name.
	// It might be blank.
	// On POSIX systems, this is the first (or only) entry in the GECOS field
	// list.
	Name string
	// HomeDir is the path to the user's home directory (if they have one).
	HomeDir string
}

// Group represents a grouping of users.
//
// On POSIX systems Gid contains a decimal number representing the group ID.
type Group struct {
	Gid  string // group ID
	Name string // group name
}

// UnknownUserIdError is returned by [LookupId] when a user cannot be found.
type UnknownUserIdError int

func (e UnknownUserIdError) Error() string {
	return "user: unknown userid " + strconv.Itoa(int(e))
}

// UnknownUserError is returned by [Lookup] when
// a user cannot be found.
type UnknownUserError string

func (e UnknownUserError) Error() string {
	return "user: unknown user " + string(e)
}

// UnknownGroupIdError is returned by [LookupGroupId] when
// a group cannot be found.
type UnknownGroupIdError string

func (e UnknownGroupIdError) Error() string {
	return "group: unknown groupid " + string(e)
}

// UnknownGroupError is returned by [LookupGroup] when
// a group cannot be found.
type UnknownGroupError string

func (e UnknownGroupError) Error() string {
	return "group: unknown group " + string(e)
}

const (
	userFile  = "/etc/passwd"
	groupFile = "/etc/group"
)

// currentUser is Current's result, computed once.
type currentUser struct {
	done bool
	u    User
	err  string // "" on success
}

// cacheMu guards cache (Go: a sync.Once; GBC's sync.OnceValue needs a
// function without effects, and current reads files and the
// environment).
var cacheMu sync.Mutex
var cache currentUser

// Current returns the current user.
//
// The first call will cache the current user information.
// Subsequent calls will return the cached value and will not reflect
// changes to the current user.
func Current() (*User, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if !cache.done {
		u, err := current()
		cache.done = true
		if err != nil {
			cache.err = err.Error()
		} else {
			cache.u = *u
		}
	}
	if cache.err != "" {
		return nil, currentError(dup(cache.err))
	}
	u := User{Uid: dup(cache.u.Uid), Gid: dup(cache.u.Gid), Username: dup(cache.u.Username), Name: dup(cache.u.Name), HomeDir: dup(cache.u.HomeDir)} // copy
	return &u, nil
}

// currentError is Current's cached error.
type currentError string

func (e currentError) Error() string { return string(e) }

// Lookup looks up a user by username. If the user cannot be found, the
// returned error is of type [UnknownUserError].
func Lookup(username string) (*User, error) {
	if u, err := Current(); err == nil && u.Username == username {
		return u, err
	}
	return lookupUser(username)
}

// LookupId looks up a user by userid. If the user cannot be found, the
// returned error is of type [UnknownUserIdError].
func LookupId(uid string) (*User, error) {
	if u, err := Current(); err == nil && u.Uid == uid {
		return u, err
	}
	return lookupUserId(uid)
}

// LookupGroup looks up a group by name. If the group cannot be found, the
// returned error is of type [UnknownGroupError].
func LookupGroup(name string) (*Group, error) {
	return lookupGroup(name)
}

// LookupGroupId looks up a group by groupid. If the group cannot be found, the
// returned error is of type [UnknownGroupIdError].
func LookupGroupId(gid string) (*Group, error) {
	return lookupGroupId(gid)
}

// GroupIds returns the list of group IDs that the user is a member of.
func (u *User) GroupIds() ([]string, error) {
	return listGroups(u)
}

// dup copies s (an element of a slice, or a field behind a lock, which
// GBC does not let a statement move out).
//
//gbc:param s=ref
func dup(s string) string { return string([]byte(s)) }
