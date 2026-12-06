// Copyright 2016 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package user

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// GBC: Go's lookup_unix.go, listgroups_unix.go and lookup_stubs.go,
// restructured as the package comment says.

// colonLines returns the lines of a colon file as Go's readColonFile
// sees them: trimmed, without empty lines and comments.
func colonLines(data []byte) []string {
	var lines []string
	for _, l := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(l)
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// matchGroup returns the group of line when its field idx (0 name, 2
// gid) is value.
func matchGroup(line string, value string, idx int) (Group, bool) {
	// Check for presence of value with colons around it, as an
	// optimization.
	substr := value + ":"
	if idx > 0 {
		substr = ":" + substr
	}
	if !strings.Contains(line, substr) || strings.Count(line, ":") < 3 {
		return Group{}, false
	}
	// wheel:*:0:root
	parts := strings.SplitN(line, ":", 4)
	if len(parts) < 4 || parts[0] == "" || parts[idx] != value ||
		// If the file contains +foo and you search for "foo", glibc
		// returns an "invalid argument" error. Similarly, if you search
		// for a gid for a row where the group name starts with "+" or "-",
		// glibc fails to find the record.
		parts[0][0] == '+' || parts[0][0] == '-' {
		return Group{}, false
	}
	if _, err := strconv.Atoi(parts[2]); err != nil {
		return Group{}, false
	}
	return Group{Name: dup(parts[0]), Gid: dup(parts[2])}, true
}

// matchUser returns the user of line when its field idx (0 name, 2 uid)
// is value.
func matchUser(line string, value string, idx int) (User, bool) {
	substr := value + ":"
	if idx > 0 {
		substr = ":" + substr
	}
	if !strings.Contains(line, substr) || strings.Count(line, ":") < 6 {
		return User{}, false
	}
	// kevin:x:1005:1006::/home/kevin:/usr/bin/zsh
	parts := strings.SplitN(line, ":", 7)
	if len(parts) < 6 || parts[idx] != value || parts[0] == "" ||
		parts[0][0] == '+' || parts[0][0] == '-' {
		return User{}, false
	}
	if _, err := strconv.Atoi(parts[2]); err != nil {
		return User{}, false
	}
	if _, err := strconv.Atoi(parts[3]); err != nil {
		return User{}, false
	}
	u := User{
		Username: dup(parts[0]),
		Uid:      dup(parts[2]),
		Gid:      dup(parts[3]),
		Name:     dup(parts[4]),
		HomeDir:  dup(parts[5]),
	}
	// The pw_gecos field isn't quite standardized. Some docs
	// say: "It is expected to be a comma separated list of
	// personal data where the first item is the full name of the
	// user."
	u.Name, _, _ = strings.Cut(u.Name, ",")
	return u, true
}

func findGroup(data []byte, value string, idx int) (*Group, bool) {
	for _, line := range colonLines(data) {
		if g, ok := matchGroup(line, value, idx); ok {
			p := new(Group)
			*p = g
			return p, true
		}
	}
	return nil, false
}

func findUser(data []byte, value string, idx int) (*User, bool) {
	for _, line := range colonLines(data) {
		if u, ok := matchUser(line, value, idx); ok {
			p := new(User)
			*p = u
			return p, true
		}
	}
	return nil, false
}

func lookupGroup(groupname string) (*Group, error) {
	data, err := os.ReadFile(groupFile)
	if err != nil {
		return nil, err
	}
	if g, ok := findGroup(data, groupname, 0); ok {
		return g, nil
	}
	return nil, UnknownGroupError(groupname)
}

func lookupGroupId(id string) (*Group, error) {
	data, err := os.ReadFile(groupFile)
	if err != nil {
		return nil, err
	}
	if g, ok := findGroup(data, id, 2); ok {
		return g, nil
	}
	return nil, UnknownGroupIdError(id)
}

func lookupUser(username string) (*User, error) {
	data, err := os.ReadFile(userFile)
	if err != nil {
		return nil, err
	}
	if u, ok := findUser(data, username, 0); ok {
		return u, nil
	}
	return nil, UnknownUserError(username)
}

func lookupUserId(uid string) (*User, error) {
	data, err := os.ReadFile(userFile)
	if err != nil {
		return nil, err
	}
	// Go checks the uid after opening the file too (findUserId)
	i, e := strconv.Atoi(uid)
	if e != nil {
		return nil, errors.New("user: invalid userid " + uid)
	}
	if u, ok := findUser(data, uid, 2); ok {
		return u, nil
	}
	return nil, UnknownUserIdError(i)
}

// listGroups is Go's listGroupsFromReader over /etc/group.
func listGroups(u *User) ([]string, error) {
	if u.Username == "" {
		return nil, errors.New("user: list groups: empty username")
	}
	primaryGid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return nil, fmt.Errorf("user: list groups for %s: invalid gid %q", u.Username, u.Gid)
	}
	data, err := os.ReadFile(groupFile)
	if err != nil {
		return nil, err
	}

	userCommas := "," + u.Username + ","          // ,john,
	userFirst := userCommas[1:]                   // john,
	userLast := userCommas[:len(userCommas)-1]    // ,john
	userOnly := userCommas[1 : len(userCommas)-1] // john

	// Add primary Gid first.
	groups := []string{u.Gid}

	for _, b := range strings.Split(string(data), "\n") {
		// Look for username in the list of users. If user is found,
		// append the GID to the groups slice.

		// There's no spec for /etc/passwd or /etc/group, but we try to follow
		// the same rules as the glibc parser, which allows comments and blank
		// space at the beginning of a line.
		line := strings.TrimSpace(b)
		if len(line) == 0 || line[0] == '#' ||
			// If you search for a gid in a row where the group
			// name (the first field) starts with "+" or "-",
			// glibc fails to find the record, and so should we.
			line[0] == '+' || line[0] == '-' {
			continue
		}

		// Format of /etc/group is
		// 	groupname:password:GID:user_list
		// for example
		// 	wheel:x:10:john,paul,jack
		//	tcpdump:x:72:
		listIdx := strings.LastIndexByte(line, ':')
		if listIdx == -1 || listIdx == len(line)-1 {
			// No commas, or empty group list.
			continue
		}
		if strings.Count(line[:listIdx], ":") != 2 {
			// Incorrect number of colons.
			continue
		}
		list := line[listIdx+1:]
		// Check the list for user without splitting or copying.
		if !(list == userOnly || strings.HasPrefix(list, userFirst) || strings.HasSuffix(list, userLast) || strings.Contains(list, userCommas)) {
			continue
		}

		// groupname:password:GID
		parts := strings.Split(line[:listIdx], ":")
		if len(parts) != 3 || len(parts[0]) == 0 {
			continue
		}
		gid := parts[2]
		// Make sure it's numeric and not the same as primary GID.
		numGid, err := strconv.Atoi(gid)
		if err != nil || numGid == primaryGid {
			continue
		}

		groups = append(groups, gid)
	}

	return groups, nil
}

// current is Go's lookup_stubs.go current (the pure-Go Current).
func current() (*User, error) {
	uid := currentUID()
	// $USER and /etc/passwd may disagree; prefer the latter if we can get it.
	// See issue 27524 for more information.
	u, err := lookupUserId(uid)
	if err == nil {
		return u, nil
	}

	homeDir, _ := os.UserHomeDir()
	v := &User{
		Uid:      uid,
		Gid:      currentGID(),
		Username: os.Getenv("USER"),
		Name:     "", // ignored
		HomeDir:  homeDir,
	}
	// cgo isn't available, but if we found the minimum information
	// without it, use it:
	if v.Uid != "" && v.Username != "" && v.HomeDir != "" {
		return v, nil
	}
	var missing string
	if v.Username == "" {
		missing = "$USER"
	}
	if v.HomeDir == "" {
		if missing != "" {
			missing += ", "
		}
		missing += "$HOME"
	}
	return v, fmt.Errorf("user: Current requires cgo or %s set in environment", missing)
}

func currentUID() string {
	if id := os.Getuid(); id >= 0 {
		return strconv.Itoa(id)
	}
	return ""
}

func currentGID() string {
	if id := os.Getgid(); id >= 0 {
		return strconv.Itoa(id)
	}
	return ""
}
