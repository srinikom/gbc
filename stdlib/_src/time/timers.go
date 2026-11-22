// Timers and tickers (docs/design/0035-time-timers-context.md decisions
// 4 and 5): entries of the runtime's timer heap (runtime/gbc_rt.h,
// gbc_timer) that send the current time on their channel without
// blocking, or start a goroutine running an AfterFunc closure. A *Timer
// or *Ticker owns its timer: destroying it stops a channel timer (an
// AfterFunc timer still fires, as in Go). The channels of After and Tick
// are collected with their last handle, which stops the timer (Go 1.23).
// Stop and Reset discard a value not yet received (Go 1.23), and len and
// cap of a timer channel are 0.

package time

// Externs (runtime/gbc_std.h); a timer handle is the runtime's pointer.
func monoStart() int64                      // the monotonic reading at the first use, minus 1
func timerNew(d, period int64) int64        // a channel timer; the owner's handle
func timerNewFunc(d int64, f *func()) int64 // an AfterFunc timer; the owner's handle
func timerChan(r int64) chan Time           // a new handle of a channel timer's channel
func timerStop(r int64) bool
func timerReset(r int64, d, period int64) bool
func timerRelease(r int64, stop bool) // destroys the owner's handle

// The Timer type represents a single event. When the Timer expires, the
// current time is sent on C, unless the Timer was created by AfterFunc.
type Timer struct {
	C <-chan Time
	r int64
}

// Drop stops a timer created by NewTimer (an AfterFunc timer still
// fires) and releases it.
func (t mut[Timer]) Drop() {
	if t.r != 0 {
		timerRelease(t.r, true)
		t.r = 0
	}
}

// NewTimer creates a new Timer that will send the current time on its
// channel after at least duration d.
func NewTimer(d Duration) *Timer {
	r := timerNew(int64(d), 0)
	return &Timer{C: timerChan(r), r: r}
}

// Stop prevents the Timer from firing. It returns true if the call
// stops the timer, false if the timer has already expired or been
// stopped. A value not yet received from C is discarded.
func (t ref[Timer]) Stop() bool {
	if t.r == 0 {
		panic("time: Stop called on uninitialized Timer")
	}
	return timerStop(t.r)
}

// Reset changes the timer to expire after duration d. It returns true if
// the timer had been active, false if the timer had expired or been
// stopped.
func (t ref[Timer]) Reset(d Duration) bool {
	if t.r == 0 {
		panic("time: Reset called on uninitialized Timer")
	}
	return timerReset(t.r, int64(d), 0)
}

// After waits for the duration to elapse and then sends the current time
// on the returned channel. The timer is collected with the channel's
// last handle.
func After(d Duration) <-chan Time {
	r := timerNew(int64(d), 0)
	c := timerChan(r)
	timerRelease(r, false)
	return c
}

// AfterFunc waits for the duration to elapse and then calls f in its own
// goroutine. It returns a Timer that can be used to cancel the call
// using its Stop method; its C is nil.
func AfterFunc(d Duration, f *func()) *Timer {
	return &Timer{r: timerNewFunc(int64(d), f)}
}

// A Ticker holds a channel that delivers ticks of a clock at intervals.
type Ticker struct {
	C <-chan Time
	r int64
}

// Drop stops the ticker and releases it.
func (t mut[Ticker]) Drop() {
	if t.r != 0 {
		timerRelease(t.r, true)
		t.r = 0
	}
}

// NewTicker returns a new Ticker containing a channel that will send the
// current time on the channel after each tick (slow receivers drop
// ticks). The duration d must be greater than zero.
func NewTicker(d Duration) *Ticker {
	if d <= 0 {
		panic("non-positive interval for NewTicker")
	}
	r := timerNew(int64(d), int64(d))
	return &Ticker{C: timerChan(r), r: r}
}

// Stop turns off a ticker. After Stop, no more ticks will be sent.
func (t ref[Ticker]) Stop() {
	if t.r == 0 {
		return
	}
	timerStop(t.r)
}

// Reset stops a ticker and resets its period to the specified duration.
func (t ref[Ticker]) Reset(d Duration) {
	if d <= 0 {
		panic("non-positive interval for Ticker.Reset")
	}
	if t.r == 0 {
		panic("time: Reset called on uninitialized Ticker")
	}
	timerReset(t.r, int64(d), int64(d))
}

// Tick is a convenience wrapper for NewTicker providing access to the
// ticking channel only. The ticker is collected with the channel's last
// handle. It returns nil if d <= 0.
func Tick(d Duration) <-chan Time {
	if d <= 0 {
		var none <-chan Time
		return none
	}
	r := timerNew(int64(d), int64(d))
	c := timerChan(r)
	timerRelease(r, false)
	return c
}
