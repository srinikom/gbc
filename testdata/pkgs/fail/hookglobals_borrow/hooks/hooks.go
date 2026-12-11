// Package hooks: a hook variable's lock (docs/design/0074-globals-
// written-after-start.md decision 4 (B)) is held for one statement, so
// its value cannot leave the lock (a getter of a non-Copy value) and no
// borrow of it can be kept past the statement.
package hooks

import "time"

type Clock interface{ Now() time.Time }

type realClock struct{}

func (c *realClock) Now() time.Time { return time.Unix(0, 0) }

var clock Clock = &realClock{}

func SetClock(c Clock) { clock = c }

func Get() Clock {
	return clock // ERROR move "cannot move out of clock, which is behind a lock guard"
}

var names = []string{"a"}

func SetNames(n []string) { names = n }

func First() string {
	p := &names[0] // ERROR borrow "cannot unlock names while a reference into the data it guards is still used"
	return *p
}
