// Package xtime is samber/lo's internal/xtime reduced (repro r2): a
// clock other code replaces with SetClock, read without a lock.
package xtime

import (
	"sync/atomic"
	"time"
)

// Drops counts the dropped Res values.
var Drops atomic.Int64

// A Res is a resource a clock owns; dropping it is counted.
type Res struct{ Name string }

//gbc:drop
func (r *Res) Drop() { Drops.Add(1) }

type Clock interface {
	Now() time.Time
	Sleep(d time.Duration)
}

type RealClock struct{}

func (c *RealClock) Now() time.Time        { return time.Now() }
func (c *RealClock) Sleep(d time.Duration) { time.Sleep(d) }

type FakeClock struct {
	T   time.Time
	Res *Res
}

func (c *FakeClock) Now() time.Time { return c.T }

func (c *FakeClock) Sleep(d time.Duration) {
	if d < 0 {
		panic("negative sleep")
	}
	c.T = c.T.Add(d)
}

var clock Clock = &RealClock{}

func SetClock(c Clock)      { clock = c }
func Now() time.Time        { return clock.Now() }
func Sleep(d time.Duration) { clock.Sleep(d) }
