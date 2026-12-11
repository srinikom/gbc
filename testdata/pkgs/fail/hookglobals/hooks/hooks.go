// Package hooks: variables of a library package written after
// initialization get a lock of their own, held for each statement that
// uses them (docs/design/0074-globals-written-after-start.md decision
// 4 (B)). An exported variable (other packages may write it), its
// address returned, a call through it that reaches it again (a deadlock
// where Go runs), and a function hook given a closure with captures,
// copied, or calling itself again are rejected (moves and borrows:
// ../hookglobals_borrow).
package hooks

import "time"

type Clock interface{ Now() time.Time }

type realClock struct{}

func (c *realClock) Now() time.Time { return time.Unix(0, 0) }

// a clock whose Now reads the package's clock again
type loopClock struct{}

func (c *loopClock) Now() time.Time { return Now() }

var Exported Clock = &realClock{}

func SetExported(c Clock) {
	Exported = c // ERROR translate "package-level variable Exported is modified after initialization"
}

var clock Clock = &realClock{}

func SetClock(c Clock) { clock = c }
func SetLoop()         { clock = &loopClock{} }

func Now() time.Time {
	return clock.Now() // ERROR translate "clock is locked here and this call may lock it again"
}

var count = time.Second

func SetCount(d time.Duration) { count = d }

func Ptr() *time.Duration {
	return &count // ERROR translate "the address of package-level variable count is taken"
}

// function hooks (google/uuid's timeNow): only named functions and
// literals that capture nothing (the coordinator's restriction of
// 2026-12-11 under the human's delegation)

var timeNow = time.Now

func SetCapturing(sec int64) {
	timeNow = func() time.Time { return time.Unix(sec, 0) } // ERROR translate "timeNow holds a function and is written after initialization, so it has a lock of its own and can hold only a named function or a function literal that captures nothing"
}

func Restore(orig func() time.Time) {
	timeNow = orig // ERROR translate "this value is neither"
}

func Get() func() time.Time {
	return timeNow // ERROR translate "timeNow holds a function and is written after initialization, so it has a lock of its own (docs/design/0074-globals-written-after-start.md decision 4; a function hook that holds a closure with captures is not supported yet): it can be assigned a named function or a function literal that captures nothing, called, or compared with nil"
}

var noInit func() int // ERROR translate "package-level variable noInit holds a function and is written after initialization, so it gets a lock of its own; its initializer must be a named function or a function literal that captures nothing"

func SetNoInit() { noInit = func() int { return 1 } }

var a, b = time.Now, time.Now // ERROR translate "package-level variable a holds a function and is written after initialization, so it gets a lock of its own (docs/design/0074-globals-written-after-start.md decision 4): declare it on its own"

func SetA() { a = time.Now }

var stamp = time.Now

func SetLooping() { stamp = func() time.Time { return Stamp() } }

func Stamp() time.Time {
	return stamp() // ERROR translate "stamp is locked for this call through it"
}
