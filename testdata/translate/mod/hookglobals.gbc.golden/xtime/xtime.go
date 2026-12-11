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
func (r mut[Res]) Drop() { Drops.Add(1) }

type Clock interface {
	Now() time.Time
	Sleep(mut, d time.Duration)
}

type RealClock struct{}

func (c ref[RealClock]) Now() time.Time        { return time.Now() }
func (c ref[RealClock]) Sleep(d time.Duration) { time.Sleep(d) }

type FakeClock struct {
	T   time.Time
	Res *Res
}

func (c ref[FakeClock]) Now() time.Time { return c.T }

func (c mut[FakeClock]) Sleep(d time.Duration) {
	if d < 0 {
		panic("negative sleep")
	}
	c.T = c.T.Add(d)
}

var clock = mutex(Clock(&RealClock{}))

func SetClock(c Clock)      { _g := clock.Lock(); (*_g) = c; _g.Unlock() }
func Now() time.Time        { _g2 := clock.Lock(); return (*_g2).Now() }
func Sleep(d time.Duration) { _g3 := clock.Lock(); (*_g3).Sleep(d); _g3.Unlock() }
