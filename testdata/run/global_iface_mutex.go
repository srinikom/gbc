// gocompat
package main

// Owned interface values inside a mutex-guarded package-level variable
// (docs/design/0074-globals-written-after-start.md decision 3 (B), the
// human 2026-12-09): samber/lo's internal/xtime with an explicit clockMu
// (repro r1). SetClock replaces the Clock with a FakeClock under the
// lock; Now and Sleep run from several goroutines. The replaced
// RealClock carries a Res with a destructor: GBC drops it once, under
// the lock, when SetClock overwrites it (go run never calls Drop, so
// the program prints only whether the count is 0 or 1; the leak check
// covers the drop itself).

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

type Clock interface {
	Now() time.Time
	Sleep(d time.Duration)
}

type RealClock struct{ res *Res }

func (c *RealClock) Now() time.Time        { return time.Now() }
func (c *RealClock) Sleep(d time.Duration) { time.Sleep(d) }

type FakeClock struct{ t time.Time }

func (c *FakeClock) Now() time.Time        { return c.t }
func (c *FakeClock) Sleep(d time.Duration) { c.t = c.t.Add(d) }

var clockMu sync.Mutex
var clock Clock = &RealClock{res: &Res{name: "real"}}

func SetClock(c Clock) {
	clockMu.Lock()
	defer clockMu.Unlock()
	clock = c
}

func Now() time.Time {
	clockMu.Lock()
	defer clockMu.Unlock()
	return clock.Now()
}

func Sleep(d time.Duration) {
	clockMu.Lock()
	defer clockMu.Unlock()
	clock.Sleep(d)
}

func main() {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	fmt.Println(Now().After(start))
	SetClock(&FakeClock{t: start})
	d := drops.Load()
	fmt.Println("replaced clock dropped at most once:", d == 0 || d == 1)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				Sleep(time.Second)
				_ = Now()
			}
		}()
	}
	wg.Wait()
	fmt.Println(Now().Sub(start))
	fmt.Println(Now().Year(), int(Now().Sub(start).Minutes()))
}
