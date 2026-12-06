package driver_test

import (
	"os"
	"testing"
)

// TestStdDifferentialUser: os/user (M84 T5,
// docs/design/0068-os-runtime-extras.md decision 2) against Go's
// pure-Go implementation (go build -tags osusergo) on this machine's
// /etc/passwd and /etc/group: the current user, root, their groups,
// unknown and invalid names and ids, and Current's fallback to $USER
// and $HOME (run with a uid absent from /etc/passwd is not possible, so
// the fallback is exercised only by the error-free path).
func TestStdDifferentialUser(t *testing.T) {
	if _, err := os.Stat("/etc/passwd"); err != nil {
		t.Skip("no /etc/passwd")
	}
	t.Setenv("GOFLAGS", "-tags=osusergo")
	goDiffRun(t, userProg)
}

const userProg = `package main

import (
	"errors"
	"fmt"
	"os/user"
	"strconv"
)

func show(u *user.User, err error) {
	if err != nil {
		var e1 user.UnknownUserError
		ok1 := errors.As(err, &e1)
		var e2 user.UnknownUserIdError
		ok2 := errors.As(err, &e2)
		fmt.Printf("error: %v (%v %v)\n", err, ok1, ok2)
		return
	}
	fmt.Printf("user %q uid=%s gid=%s name=%q home=%q\n", u.Username, u.Uid, u.Gid, u.Name, u.HomeDir)
	gids, err := u.GroupIds()
	fmt.Println("  groups", gids, err)
}

func showGroup(g *user.Group, err error) {
	if err != nil {
		var e1 user.UnknownGroupError
		ok1 := errors.As(err, &e1)
		var e2 user.UnknownGroupIdError
		ok2 := errors.As(err, &e2)
		fmt.Printf("error: %v (%v %v)\n", err, ok1, ok2)
		return
	}
	fmt.Printf("group %q gid=%s\n", g.Name, g.Gid)
}

func main() {
	show(user.Current())
	me, err := user.Current()
	if err != nil {
		return
	}
	show(user.Lookup(me.Username))
	show(user.LookupId(me.Uid))
	show(user.Lookup("root"))
	show(user.LookupId("0"))
	show(user.Lookup("no-such-user-gbc"))
	show(user.LookupId("987654"))
	show(user.LookupId("abc"))
	show(user.Lookup(""))
	showGroup(user.LookupGroupId(me.Gid))
	showGroup(user.LookupGroup("root"))
	showGroup(user.LookupGroupId("0"))
	showGroup(user.LookupGroup("no-such-group-gbc"))
	showGroup(user.LookupGroupId("987654"))
	showGroup(user.LookupGroupId("x"))
	gids, _ := me.GroupIds()
	for _, g := range gids {
		showGroup(user.LookupGroupId(g))
	}
	bad := &user.User{Username: "", Gid: "1"}
	fmt.Println(bad.GroupIds())
	bad = &user.User{Username: "x", Gid: "nope"}
	fmt.Println(bad.GroupIds())
	fmt.Println(user.UnknownUserIdError(5), user.UnknownUserError("u"), user.UnknownGroupIdError("7"), user.UnknownGroupError("g"), strconv.Itoa(1))
}
`
